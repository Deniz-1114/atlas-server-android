package live

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const bgTVUpstream = "https://www.seirsanduk.online"

var (
	bgTVAnchorRE = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']*/([a-z0-9-]+)-online/?)["'][^>]*>(.*?)</a>`)
	bgTVTagRE    = regexp.MustCompile(`(?is)<[^>]+>`)
	bgTVFileRE   = regexp.MustCompile(`(?is)(?:file|source)\s*[:=]\s*["']([^"']+)["']`)
	bgTVM3URE    = regexp.MustCompile(`(?i)(https?:\\?/\\?/[^"'\s<>]+?\.m3u8(?:\?[^"'\s<>]*)?)`)
)

// discoverBGTVM3U lists channel pages as placeholder stream URLs. The resolver
// recognizes these URLs and refreshes the expiring HLS URL when playback starts.
func discoverBGTVM3U(ctx context.Context, client *http.Client) (string, error) {
	body, err := fetchBGTV(ctx, client, bgTVUpstream)
	if err != nil {
		return "", err
	}
	content := parseBGTVChannelList(body, bgTVUpstream)
	if !strings.Contains(content, "#EXTINF") {
		return "", fmt.Errorf("BG TV upstream returned no channel entries")
	}
	return content, nil
}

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
		name := strings.Join(strings.Fields(html.UnescapeString(bgTVTagRE.ReplaceAllString(string(match[3]), " "))), " ")
		if name == "" {
			name = strings.ReplaceAll(slug, "-", " ")
		}
		page := strings.TrimRight(base, "/") + "/" + url.PathEscape(slug) + "-online"
		fmt.Fprintf(&out, "#EXTINF:-1 tvg-id=\"bgtv_%s\" tvg-name=\"%s\" group-title=\"Bulgaria\",%s\n%s\n", safeM3UAttr(slug), safeM3UAttr(name), strings.ReplaceAll(name, ",", " "), page)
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

func isBGTVPage(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "www.seirsanduk.online") && !strings.EqualFold(u.Hostname(), "seirsanduk.online") {
		return false
	}
	return strings.HasSuffix(strings.TrimRight(u.Path, "/"), "-online")
}

func refreshBGTVStream(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	if !isBGTVPage(pageURL) {
		return "", fmt.Errorf("not a supported BG TV channel page")
	}
	body, err := fetchBGTV(ctx, client, pageURL)
	if err != nil {
		return "", err
	}
	for _, m := range bgTVFileRE.FindAllSubmatch(body, -1) {
		candidate := strings.ReplaceAll(html.UnescapeString(string(m[1])), `\/`, "/")
		if u, err := url.Parse(candidate); err == nil && u.Scheme == "https" && strings.Contains(strings.ToLower(u.Path), ".m3u8") {
			return candidate, nil
		}
	}
	if m := bgTVM3URE.FindSubmatch(body); m != nil {
		candidate := strings.ReplaceAll(string(m[1]), `\/`, "/")
		if u, err := url.Parse(candidate); err == nil && u.Scheme == "https" {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("channel page contains no HTTPS HLS URL")
}

func fetchBGTV(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("BG TV upstream returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
}
