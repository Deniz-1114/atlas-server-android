package live

// Getting the stream out of a player that only exists in a browser.
//
// gledaitv's channel page carries no stream. It carries an <iframe> to
// https://cdn.gledaitv.live/embed.php?my=<player>, and that embed is a small
// script: it hides behind an ad-blocker check, then builds a player and asks a
// directory for a signed .m3u8. None of that is in the HTML, so scraping the
// page or the embed cannot find the stream however the URLs are rewritten - the
// URL only appears after the page's own JavaScript has run.
//
// The mechanisms that get it are, in order:
//
//	1. a headless Chrome on the player URL            (below: bgPlayerBrowser)
//	2. the directories the player calls                (playerEndpointsFromPage)
//	3. a real browser: /live/capture, pasted back      (capture.go)
//
// Nothing in this file downloads a browser or ships one: it drives the Chrome
// that Android already provides, because that is the real thing and a bundled
// engine would be both enormous and easier for the site to spot.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	bgBrowserTimeout  = 25 * time.Second
	bgBrowserSettle   = 6 * time.Second
	bgBrowserWindow   = "--window-size=1280,720"
	bgBrowserVMPrefix = "--remote-debugging-port="
)

var (
	// bgDirectManifestRE is what the network log is scanned for. A segment or a
	// variant playlist is not the stream; only a top-level manifest is.
	bgDirectManifestRE = regexp.MustCompile(`(?i)https?://[^{\s"']+?\.m3u8[^{\s"']*`)
	bgSegmentishRE     = regexp.MustCompile(`(?i)(\.ts$|\.ts\?|seg-?\d+-|chunk)`)
	// bgVariantManifestRE matches the per-bitrate playlists a master lists.
	bgVariantManifestRE = regexp.MustCompile(`(?i)^(v\d+|\d{3,4}p|chunklist)[^/]*\.m3u8$`)

	errNoBrowser = errors.New("no browser available to run the player")
)

// bgBrowserCandidates are the Chromium entry points to try, in order: the
// Android WebView shell first because it is present on every device that can run
// the app, then a desktop Chrome for a server or a dev box.
func bgBrowserCandidates() []string {
	if v := strings.TrimSpace(os.Getenv("ATLAS_LIVE_BROWSER")); v != "" {
		return []string{v}
	}
	if runtime.GOOS == "android" {
		return []string{
			"/system/bin/webview_shell",
			"/system/bin/chromium",
			"/data/data/com.android.chrome/app_chrome/Chrome",
		}
	}
	return []string{"google-chrome", "chromium", "chromium-browser", "google-chrome-stable"}
}

// bgBrowserPath returns the first usable browser, or "".
func bgBrowserPath() string {
	for _, c := range bgBrowserCandidates() {
		if strings.ContainsRune(c, filepath.Separator) {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// BrowserAvailable reports whether a player can be driven locally, so the UI can
// say "run the browser" instead of promising something it cannot do.
func BrowserAvailable() bool { return bgBrowserPath() != "" }

// bgPlayerBrowser opens a player page in headless Chrome, lets it settle, and
// returns the manifests its network log asked for, best first.
func bgPlayerBrowser(ctx context.Context, target string) ([]string, error) {
	bin := bgBrowserPath()
	if bin == "" {
		return nil, errNoBrowser
	}
	deadline := bgBrowserTimeout
	if d, ok := ctx.Deadline(); ok {
		if left := time.Until(d); left < deadline {
			deadline = left
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	dir, err := os.MkdirTemp("", "atlas-live-browser-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	// A port the browser publishes its DevTools endpoint on, so the network log
	// can be read instead of only the DOM.
	port, err := freeTCPPort()
	if err != nil {
		return nil, err
	}

	args := []string{
		"--headless=new",
		bgBrowserVMPrefix + itoa(port),
		"--no-sandbox",
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--mute-audio",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=Translate,MediaRouter",
		"--user-data-dir=" + filepath.Join(dir, "profile"),
		"--user-agent=" + bgTVUserAgent,
		bgBrowserWindow,
		target,
	}
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = dir
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	stopped := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = cmd.Wait()
			close(stopped)
		})
	}
	defer stop()

	// Collect from two sources at once: the DevTools network log (complete) and
	// the DOM after the page settles (works even when the log is unreachable).
	type result struct{ urls []string }
	logCh := make(chan result, 1)
	domCh := make(chan result, 1)
	go func() { logCh <- result{bgCollectNetworkLog(ctx, port, deadline)} }()
	go func() {
		time.Sleep(bgBrowserSettle)
		domCh <- result{bgCollectDOMManifests(ctx, port)}
	}()

	var found []string
	for i := 0; i < 2; i++ {
		select {
		case r := <-logCh:
			found = append(found, r.urls...)
		case r := <-domCh:
			found = append(found, r.urls...)
		case <-runCtx.Done():
			i = 2
		}
		if len(found) > 0 {
			break
		}
	}
	found = bgRankManifests(found)
	if len(found) == 0 {
		return nil, fmt.Errorf("the player produced no manifest in %s", target)
	}
	return found, nil
}

// bgCollectNetworkLog waits for the page to publish a DevTools target, then asks
// it what it fetched. The resource timings are the part that matters: a player
// that has already resolved its stream has it there even when the markup never
// mentions it.
func bgCollectNetworkLog(ctx context.Context, port int, deadline time.Duration) []string {
	end := time.Now().Add(deadline)
	for time.Now().Before(end) {
		if len(bgDevToolsTargets(ctx, port)) > 0 {
			if urls := bgPageResourceTimings(ctx, port); len(urls) > 0 {
				return urls
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(300 * time.Millisecond):
		}
	}
	return nil
}

// bgPageResourceTimings asks the running page which .m3u8 it fetched.
func bgPageResourceTimings(ctx context.Context, port int) []string {
	body, err := httpGetBody(ctx, fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
	if err != nil {
		return nil
	}
	var targets []struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if json.Unmarshal(body, &targets) != nil {
		return nil
	}
	var out []string
	for _, t := range targets {
		if t.WebSocketDebuggerURL == "" {
			continue
		}
		out = append(out, bgEvaluateOverWS(ctx, t.WebSocketDebuggerURL,
			`JSON.stringify(performance.getEntriesByType("resource").map(e=>e.name).filter(n=>n.indexOf(".m3u8")>=0))`)...)
	}
	return out
}

// bgCollectDOMManifests reads the settled page and any frame it rendered.
func bgCollectDOMManifests(ctx context.Context, port int) []string {
	body, err := httpGetBody(ctx, fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
	if err != nil {
		return nil
	}
	var targets []struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if json.Unmarshal(body, &targets) != nil {
		return nil
	}
	var out []string
	for _, t := range targets {
		if t.WebSocketDebuggerURL == "" {
			continue
		}
		out = append(out, bgEvaluateOverWS(ctx, t.WebSocketDebuggerURL,
			`document.documentElement.outerHTML`)...)
	}
	return out
}

// bgEvaluateOverWS runs one expression in the page and scans the result for
// manifests. It speaks just enough of the DevTools protocol to do that: one
// WebSocket client, one Runtime.evaluate, no library.
func bgEvaluateOverWS(ctx context.Context, wsURL, expression string) []string {
	conn, err := bgWSDial(ctx, wsURL)
	if err != nil {
		return nil
	}
	defer conn.Close()
	req := map[string]any{
		"id":     1,
		"method": "Runtime.evaluate",
		"params": map[string]any{"expression": expression, "returnByValue": true},
	}
	if err := conn.WriteJSON(req); err != nil {
		return nil
	}
	var resp struct {
		Result struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		} `json:"result"`
	}
	_ = conn.SetReadDeadline(time.Now().Add(bgBrowserSettle))
	if err := conn.ReadJSON(&resp); err != nil {
		return nil
	}
	return bgManifestsIn([]byte(resp.Result.Result.Value))
}

// bgDevToolsTargets returns the page targets Chrome published.
func bgDevToolsTargets(ctx context.Context, port int) []string {
	body, err := httpGetBody(ctx, fmt.Sprintf("http://127.0.0.1:%d/json", port))
	if err != nil {
		return nil
	}
	var targets []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if json.Unmarshal(body, &targets) != nil {
		return nil
	}
	var out []string
	for _, t := range targets {
		if t.Type == "page" && strings.HasPrefix(t.URL, "http") {
			out = append(out, t.URL)
		}
	}
	return out
}

// bgManifestsIn pulls the manifest URLs out of any text: a page, a resource
// list, a JSON body.
func bgManifestsIn(body []byte) []string {
	// Unescape first: a manifest assigned in JavaScript is written with \/
	// instead of /, so the pattern would not see it otherwise.
	text := strings.ReplaceAll(string(body), `\/`, "/")
	var out []string
	for _, raw := range bgDirectManifestRE.FindAll([]byte(text), -1) {
		u := strings.TrimRight(strings.TrimSpace(string(raw)), `"'),`)
		if u != "" {
			out = append(out, u)
		}
	}
	return bgRankManifests(out)
}

// isVariantManifest reports whether a manifest's file name is a per-quality
// playlist rather than the stream's entry point.
func isVariantManifest(base string) bool {
	return bgVariantManifestRE.MatchString(base)
}

// bgRankManifests dedupes and puts the likely stream first: a manifest that is
// not a variant or a segment, on https.
func bgRankManifests(in []string) []string {
	seen := make(map[string]bool, len(in))
	var primary, rest []string
	for _, raw := range in {
		u := strings.TrimSpace(strings.ReplaceAll(raw, `\/`, "/"))
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		lower := strings.ToLower(u)
		path := lower
		if i := strings.Index(path, "?"); i >= 0 {
			path = path[:i]
		}
		// A manifest is a manifest: only a fragment-shaped name (v3.m3u8) or a
		// segment is demoted. The directory a manifest lives in says nothing
		// about it - plenty of streams are served from .../hls/index.m3u8.
		base := path
		if i := strings.LastIndex(base, "/"); i >= 0 {
			base = base[i+1:]
		}
		if isVariantManifest(base) || bgSegmentishRE.MatchString(base) {
			rest = append(rest, u)
			continue
		}
		if strings.HasPrefix(lower, "https://") {
			primary = append(primary, u)
		} else {
			rest = append(rest, u)
		}
	}
	return append(primary, rest...)
}

// --- tiny helpers, no dependencies ---------------------------------------

func freeTCPPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func httpGetBody(ctx context.Context, url string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var b strings.Builder
	br := bufio.NewReaderSize(resp.Body, 64*1024)
	_, err = br.WriteTo(&b)
	return []byte(b.String()), err
}
