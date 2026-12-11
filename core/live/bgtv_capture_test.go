package live

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A captured manifest is per channel, expires, and never outlives the URL's own
// signature.
func TestCapturedStreamLifecycle(t *testing.T) {
	SetCaptureStorePath(t.TempDir())
	const channel = "tv:bgtv_gledai_60-nova-tv"
	site, id, ok := SplitScrapedChannelID(channel)
	if !ok || site != gledaiTVScraperID || id != "60-nova-tv" {
		t.Fatalf("SplitScrapedChannelID = (%q,%q,%v)", site, id, ok)
	}
	if got := lookupCapturedStream(site, id); got != "" {
		t.Fatalf("nothing captured yet, got %q", got)
	}

	// A signed URL's own `e` wins over the default ttl.
	expiry := time.Now().Add(30 * time.Minute).Unix()
	stream := "https://cdn11.glebul.com/live/novatv/index.m3u8?e=" + itoa64(expiry) + "&hash=x"
	entry := StoreCapturedStream(site, id, "https://cdn.gledaitv.live/embed.php?my=novatv", stream, 2*time.Hour)
	if entry.ExpiresAt != expiry {
		t.Errorf("expiry = %d, want the URL's %d", entry.ExpiresAt, expiry)
	}
	if got := lookupCapturedStream(site, id); got != stream {
		t.Errorf("captured stream = %q", got)
	}
	// Another channel is not affected.
	if got := lookupCapturedStream(site, "13-diema-sport"); got != "" {
		t.Errorf("a capture leaked to another channel: %q", got)
	}

	// A URL whose own signature has expired is not stored. It also must not
	// replace the good entry that is still valid.
	if entry := StoreCapturedStream(site, id, "", "https://x.y/z.m3u8?e=1", 2*time.Hour); entry.URL != "" {
		t.Errorf("an already-expired URL was stored: %+v", entry)
	}
	if got := lookupCapturedStream(site, id); got != stream {
		t.Errorf("the still-valid capture was lost: %q", got)
	}
	// A fresh channel with only an expired URL has nothing to serve.
	if entry := StoreCapturedStream(gledaiTVScraperID, "99-dead", "", "https://x.y/z.m3u8?e=1", 2*time.Hour); entry.URL != "" {
		t.Errorf("an already-expired URL was stored for a fresh channel: %+v", entry)
	}
	if got := lookupCapturedStream(gledaiTVScraperID, "99-dead"); got != "" {
		t.Errorf("expired capture served: %q", got)
	}
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}

// The endpoint mining must stay on the site's own hosts and produce the
// directories a thin player calls.
func TestBGPlayerEndpointsStayOnSite(t *testing.T) {
	p := bgSiteByID(gledaiTVScraperID)
	page := []byte(`<iframe src="https://cdn.gledaitv.live/embed.php?my=novatv"></iframe>
<script>fetch("https://cdn.gledaitv.live/stream/novatv"); track("https://evil.example/x")</script>`)
	got := p.playerEndpointsFromPage(page, "https://cdn.gledaitv.live/embed.php?my=novatv")
	if len(got) == 0 {
		t.Fatal("no endpoints")
	}
	for _, u := range got {
		if strings.Contains(u, "evil.example") {
			t.Errorf("off-site URL mined: %q", u)
		}
	}
	joined := strings.Join(got, "\n")
	// Directories belong next to the player page on the CDN, not on the site.
	for _, want := range []string{"https://cdn.gledaitv.live/stream/", "https://cdn.gledaitv.live/config/"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing player directory %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "www.gledaitv.live/stream/") {
		t.Errorf("guessed a player directory on the site host:\n%s", joined)
	}
}

// Manifest ranking prefers a top-level https manifest over variants and segments.
func TestBGRankManifestsPrefersTopLevel(t *testing.T) {
	in := []string{
		"https://cdn.example/live/hls/index.m3u8",
		"https://cdn.example/live/v3.m3u8",
		"https://cdn.example/live/seg-12.ts",
	}
	got := bgRankManifests(in)
	if len(got) != 3 {
		t.Fatalf("got %d, want 3 deduped", len(got))
	}
	// Both top-level manifests are https except the last, so the only ordering
	// claim that matters is: no variant before a real manifest.
	// A manifest served from a .../hls/ directory is still the stream; only a
	// per-quality playlist or a segment is demoted.
	if want := "https://cdn.example/live/hls/index.m3u8"; got[0] != want {
		t.Errorf("first = %q, want the top-level manifest %q", got[0], want)
	}
	for i, u := range got {
		if strings.Contains(u, "v3.m3u8") || strings.HasSuffix(u, ".ts") {
			if i < len(got)-2 {
				t.Errorf("a variant/segment outranked a manifest at %d: %v", i, got)
			}
		}
	}
	// The raw scan finds a manifest in a JS assignment too.
	if got := bgManifestsIn([]byte(`x.file="https:\/\/cdn.example\/live\/a\/index.m3u8"`)); len(got) == 0 {
		t.Error("escaped-slash manifest not found")
	}
}

// The CDN in front of these players answers a plain request with an ad-block or
// bot wall. That is a different failure from "the page has no stream", and the
// diagnose output must say so instead of blaming the channel.
func TestBGLooksGated(t *testing.T) {
	gated := [][]byte{
		[]byte(`<h2>Адблокер за реклами!</h2><p>Изглежда, че сте активирали AdBlocker.</p>`),
		[]byte(`<title>Just a moment...</title><div>Performing security verification</div>`),
		[]byte(`<form><p>Please enable JavaScript and cookies to continue</p></form>`),
	}
	for _, body := range gated {
		if !looksGated(body) {
			t.Errorf("gate page not recognised: %.60s", body)
		}
	}
	// A real player page must not be called a gate.
	player := []byte(`<script>jwplayer("p").setup({file:"https://cdn11.glebul.com/live/nova/index.m3u8?e=1&hash=x"});</script>`)
	if looksGated(player) {
		t.Error("a real player page was reported as gated")
	}
	if looksGated(nil) {
		t.Error("an empty body is not a gate")
	}
}

// A captured manifest must be used before any scraping, so a channel that needs a
// browser capture stops hitting the gate on every playback.
func TestBGCapturedStreamWinsOverScraping(t *testing.T) {
	SetCaptureStorePath(t.TempDir())
	const slug = "60-nova-tv"
	stream := "https://cdn11.glebul.com/live/nova/index.m3u8?e=4102444800&hash=x"
	StoreCapturedStream(gledaiTVScraperID, slug, "https://cdn.gledaitv.live/embed.php?my=nova", stream, time.Hour)

	// A client that would fail the network entirely: if the scraper were used,
	// this would return an error instead of the captured URL.
	got, err := refreshBGTVStreamForced(context.Background(), nil, "https://www.gledaitv.live/watch-tv/60/nova-tv-online")
	if err != nil {
		t.Fatalf("captured stream not used: %v", err)
	}
	if got != stream {
		t.Errorf("got %q, want the captured %q", got, stream)
	}
}

// The capture page must be pointed at an actual player, not at "<id>-<slug>":
// the site embeds embed.php?my=nova-tv for /watch-tv/60/nova-tv-online.
func TestBGPlayerURLForChannelUsesSlugOnly(t *testing.T) {
	got := PlayerURLForChannel("tv:bgtv_gledai_60-nova-tv")
	if !strings.HasSuffix(got, "embed.php?my=nova-tv") {
		t.Fatalf("player url = %q, want ...embed.php?my=nova-tv", got)
	}
	if strings.Contains(got, "my=60-nova-tv") {
		t.Fatalf("the numeric id leaked into the player key: %q", got)
	}
	// A non-scraped channel has no player page.
	if got := PlayerURLForChannel("tv:TRT1.tr"); got != "" {
		t.Errorf("unexpected player url for a plain channel: %q", got)
	}
}
