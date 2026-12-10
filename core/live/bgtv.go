package live

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bulgarian live TV from seirsanduk.online.
//
// The site exposes two different URLs per channel and they are not interchangeable:
//
//	https://www.seirsanduk.online/<slug>-online   the public channel page (links only)
//	https://www.seirsanduk.online/?id=<slug>      the player page, which embeds a
//	                                              jwplayer `file:"https://….m3u8?e=…&hash=…"`
//
// Only the second one carries a stream, and its URL is a *signed, expiring* CDN link
// (the `e` parameter is an expiry timestamp and `hash` is the signature); it stops
// working after roughly two hours. Scraping the -online page therefore never yields a
// playable URL, which is why an earlier version of this file produced dead channels.
//
// We keep the channel's -online page as the channel's "stream URL" in the catalog (so
// the entry survives a restart) and resolve it to a fresh signed CDN URL when playback
// starts, caching the signed URL until shortly before it expires. The approach mirrors
// hjelev/bgtv-stremio, which solves the same problem for Stremio.

const (
	bgTVUpstream  = "https://www.seirsanduk.online"
	bgTVReferer   = bgTVUpstream + "/"
	bgTVUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	// The channel list changes rarely and the site throttles aggressive crawlers.
	bgTVListTTL      = 3 * time.Hour
	bgTVListStaleTTL = 24 * time.Hour
	// Re-scrape this long before the signed URL expires, and keep serving the last
	// good URL for a while when the site is unreachable.
	bgTVStreamRenewMargin = 10 * time.Minute
	bgTVStreamDefaultTTL  = 30 * time.Minute
	bgTVStreamStaleTTL    = 4 * time.Hour
	// Don't hit the same channel page more often than this (the site answers 503).
	bgTVScrapeCooldown = 3 * time.Second
	bgTVFetchTimeout   = 10 * time.Second
)

var (
	bgTVAnchorRE = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']*/([a-z0-9-]+)-online/?)[\"'][^>]*>(.*?)</a>`)
	bgTVImgRE    = regexp.MustCompile(`(?is)<img\b[^>]*src=["']([^"']+)["']`)
	bgTVTagRE    = regexp.MustCompile(`(?is)<[^>]+>`)
	bgTVFileRE   = regexp.MustCompile(`(?is)file\s*:\s*["']([^"']+\.m3u8[^"']*)["']`)
	bgTVM3URE    = regexp.MustCompile(`(?i)["'](https?:\\?/\\?/[^"'\s<>]+\.m3u8[^"'\s<>]*)["']`)

	errNotBGTVPage = errors.New("not a supported seirsanduk channel page")
)

const bgTVScraperID = "bgtv_seirsanduk"

// bgTVHeaders are the headers the upstream expects: the site checks the UA and the
// CDN mirrors check the Referer.
func bgTVHeaders() map[string]string {
	return map[string]string{
		"User-Agent": bgTVUserAgent,
		"Referer":    bgTVReferer,
		"Accept":     "*/*",
	}
}

// discoverBGTVM3U lists every channel as an entry whose URL is the channel page.
// The resolver recognises those URLs and swaps in a freshly signed CDN URL.
func discoverBGTVM3U(ctx context.Context, client *http.Client) (string, error) {
	if cached, ok := bgTVListSnapshot(false); ok {
		return cached, nil
	}
	body, err := fetchBGTV(ctx, client, bgTVUpstream+"/")
	if err != nil {
		if stale, ok := bgTVListSnapshot(true); ok {
			log.Printf("[LIVE] seirsanduk channel list unavailable (%v); using cached list", err)
			return stale, nil
		}
		return "", err
	}
	content := parseBGTVChannelList(body, bgTVUpstream)
	if !strings.Contains(content, "#EXTINF") {
		if stale, ok := bgTVListSnapshot(true); ok {
			log.Printf("[LIVE] seirsanduk returned no channel entries; using cached list")
			return stale, nil
		}
		return "", fmt.Errorf("seirsanduk returned no channel entries")
	}
	bgTVListStore(content)
	return content, nil
}

// parseBGTVChannelList turns the site's channel grid into an M3U playlist. Every entry
// keeps tvg-id "bgtv_<slug>" so overrides/EPG stay stable across refreshes, and
// tvg-name is the human name so the same channel can be merged as a backup mirror of
// an entry that another Bulgarian playlist already provides.
func parseBGTVChannelList(body []byte, base string) string {
	var out strings.Builder
	out.WriteString("#EXTM3U\n")
	seen := make(map[string]bool)
	for _, match := range bgTVAnchorRE.FindAllSubmatch(body, -1) {
		slug := strings.TrimSpace(string(match[2]))
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		rawInner := string(match[3])
		name := strings.Join(strings.Fields(html.UnescapeString(bgTVTagRE.ReplaceAllString(rawInner, " "))), " ")
		if name == "" {
			name = strings.ReplaceAll(slug, "-", " ")
		}
		logo := ""
		if m := bgTVImgRE.FindSubmatch([]byte(rawInner)); m != nil {
			logo = strings.TrimSpace(html.UnescapeString(string(m[1])))
			if strings.HasPrefix(logo, "/") {
				logo = strings.TrimRight(base, "/") + logo
			}
		}
		page := bgTVChannelPage(base, slug)
		attrs := fmt.Sprintf("tvg-id=\"bgtv_%s\" tvg-name=\"%s\" group-title=\"Bulgaria\"",
			safeM3UAttr(slug), safeM3UAttr(name))
		if logo != "" {
			attrs += fmt.Sprintf(" tvg-logo=\"%s\"", safeM3UAttr(logo))
		}
		fmt.Fprintf(&out, "#EXTINF:-1 %s,%s\n%s\n", attrs, strings.ReplaceAll(name, ",", " "), page)
	}
	return out.String()
}

func safeM3UAttr(s string) string {
	s = strings.ReplaceAll(s, "\\", "")
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func bgTVChannelPage(base, slug string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(slug, "/") + "-online"
}

// seirsandukChannelID extracts the channel slug from either the -online channel page
// or the ?id= player page.
func seirsandukChannelID(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !isBGTVHost(u.Hostname()) {
		return "", false
	}
	if id := strings.TrimSpace(u.Query().Get("id")); id != "" {
		return id, true
	}
	path := strings.TrimRight(u.Path, "/")
	name := path[strings.LastIndex(path, "/")+1:]
	if name != "" && strings.HasSuffix(name, "-online") {
		return strings.TrimSuffix(name, "-online"), true
	}
	return "", false
}

func isBGTVHost(host string) bool {
	return strings.EqualFold(host, "www.seirsanduk.online") || strings.EqualFold(host, "seirsanduk.online")
}

func isBGTVPage(raw string) bool {
	_, ok := seirsandukChannelID(raw)
	return ok
}

// refreshBGTVStream resolves a channel page to a currently valid signed HLS URL.
func refreshBGTVStream(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	slug, ok := seirsandukChannelID(pageURL)
	if !ok {
		return "", errNotBGTVPage
	}

	now := time.Now()
	if entry, ok := bgTVStreamGet(slug); ok {
		if now.Before(entry.renewsAt) {
			return entry.url, nil
		}
		if now.Sub(entry.attemptedAt) < bgTVScrapeCooldown && entry.url != "" && now.Before(entry.expiresAt) {
			return entry.url, nil
		}
	}

	streamURL, err := scrapeBGTVStream(ctx, client, slug)
	if err != nil {
		if entry, ok := bgTVStreamGet(slug); ok && entry.url != "" && now.Sub(entry.fetchedAt) < bgTVStreamStaleTTL {
			log.Printf("[LIVE] seirsanduk %s: %v; reusing last good stream URL", slug, err)
			bgTVStreamTouch(slug, now)
			return entry.url, nil
		}
		return "", err
	}

	expiresAt := bgTVExpiryOf(streamURL, now)
	bgTVStreamPut(slug, bgTVStreamEntry{
		url:         streamURL,
		expiresAt:   expiresAt,
		renewsAt:    expiresAt.Add(-bgTVStreamRenewMargin),
		fetchedAt:   now,
		attemptedAt: now,
	})
	return streamURL, nil
}

// scrapeBGTVStream reads the player page and pulls the jwplayer file: URL out of it.
func scrapeBGTVStream(ctx context.Context, client *http.Client, slug string) (string, error) {
	target := bgTVUpstream + "/?id=" + url.QueryEscape(slug)
	body, err := fetchBGTV(ctx, client, target)
	if err != nil {
		return "", err
	}
	// Prefer the explicit player assignment, then any quoted .m3u8 in the page.
	candidates := make([]string, 0, 4)
	for _, m := range bgTVFileRE.FindAllSubmatch(body, -1) {
		candidates = append(candidates, string(m[1]))
	}
	for _, m := range bgTVM3URE.FindAllSubmatch(body, -1) {
		candidates = append(candidates, string(m[1]))
	}
	var first string
	for _, raw := range candidates {
		candidate, ok := normaliseBGTVStreamURL(raw)
		if !ok {
			continue
		}
		if strings.HasPrefix(candidate, "https://") {
			return candidate, nil
		}
		if first == "" {
			first = candidate
		}
	}
	if first != "" {
		return first, nil
	}
	return "", fmt.Errorf("seirsanduk channel %q page contains no HLS URL", slug)
}

func normaliseBGTVStreamURL(raw string) (string, bool) {
	candidate := strings.ReplaceAll(html.UnescapeString(strings.TrimSpace(raw)), `\/`, "/")
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" {
		return "", false
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return "", false
	}
	return candidate, true
}

// bgTVExpiryOf reads the signed URL's expiry (the `e` parameter is a Unix timestamp);
// URLs without one are assumed to live for bgTVStreamDefaultTTL.
func bgTVExpiryOf(raw string, now time.Time) time.Time {
	u, err := url.Parse(raw)
	if err != nil {
		return now.Add(bgTVStreamDefaultTTL)
	}
	if e := strings.TrimSpace(u.Query().Get("e")); e != "" {
		if secs, err := strconv.ParseInt(e, 10, 64); err == nil && secs > 0 {
			if expiry := time.Unix(secs, 0); expiry.After(now) {
				return expiry
			}
		}
	}
	return now.Add(bgTVStreamDefaultTTL)
}

func fetchBGTV(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: bgTVFetchTimeout}
	}
	reqCtx, cancel := context.WithTimeout(ctx, bgTVFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range bgTVHeaders() {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusServiceUnavailable {
		return nil, fmt.Errorf("seirsanduk is throttling requests (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("seirsanduk returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
}

// --- channel list cache -----------------------------------------------------

type bgTVListState struct {
	mu        sync.Mutex
	content   string
	fetchedAt time.Time
}

var bgTVListStateCache = &bgTVListState{}

func bgTVListSnapshot(allowStale bool) (string, bool) {
	bgTVListStateCache.mu.Lock()
	defer bgTVListStateCache.mu.Unlock()
	if bgTVListStateCache.content == "" {
		return "", false
	}
	age := time.Since(bgTVListStateCache.fetchedAt)
	if age < bgTVListTTL {
		return bgTVListStateCache.content, true
	}
	if allowStale && age < bgTVListStaleTTL {
		return bgTVListStateCache.content, true
	}
	return "", false
}

func bgTVListStore(content string) {
	bgTVListStateCache.mu.Lock()
	bgTVListStateCache.content = content
	bgTVListStateCache.fetchedAt = time.Now()
	bgTVListStateCache.mu.Unlock()
}

// --- signed stream URL cache ------------------------------------------------

type bgTVStreamEntry struct {
	url         string
	expiresAt   time.Time
	renewsAt    time.Time
	fetchedAt   time.Time
	attemptedAt time.Time
}

type bgTVStreamState struct {
	mu sync.Mutex
	m  map[string]bgTVStreamEntry
}

var bgTVStreamCache = &bgTVStreamState{m: make(map[string]bgTVStreamEntry)}

func bgTVStreamGet(slug string) (bgTVStreamEntry, bool) {
	bgTVStreamCache.mu.Lock()
	defer bgTVStreamCache.mu.Unlock()
	entry, ok := bgTVStreamCache.m[slug]
	return entry, ok
}

func bgTVStreamPut(slug string, entry bgTVStreamEntry) {
	bgTVStreamCache.mu.Lock()
	defer bgTVStreamCache.mu.Unlock()
	if bgTVStreamCache.m == nil {
		bgTVStreamCache.m = make(map[string]bgTVStreamEntry)
	}
	bgTVStreamCache.m[slug] = entry
}

// bgTVStreamTouch records an attempt so a failing channel is not hammered.
func bgTVStreamTouch(slug string, now time.Time) {
	bgTVStreamCache.mu.Lock()
	defer bgTVStreamCache.mu.Unlock()
	if entry, ok := bgTVStreamCache.m[slug]; ok {
		entry.attemptedAt = now
		bgTVStreamCache.m[slug] = entry
	}
}
