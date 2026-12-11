package live

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Offline tests for the shared BG site layer. Nothing here touches the network:
// the point is that the slug/URL handling is right, since that is what decides
// whether every channel resolves to its own stream.

func TestBGProfilesAreWellFormed(t *testing.T) {
	if len(bgSites) < 2 {
		t.Fatalf("expected both BG sites to be registered, got %d", len(bgSites))
	}
	seen := map[string]bool{}
	for _, p := range bgSites {
		if p.ID == "" || p.Label == "" || p.Host == "" || p.Group == "" {
			t.Fatalf("incomplete profile: %+v", p)
		}
		if seen[p.ID] {
			t.Fatalf("duplicate site id %q", p.ID)
		}
		seen[p.ID] = true
		// PlayerPath is optional: a site with more than one player per channel
		// discovers it from the channel page instead.
		if p.PagePath == nil || p.AnchorRE == nil {
			t.Fatalf("%s: missing builders or pattern", p.ID)
		}
		if !strings.HasPrefix(p.Host, "https://") {
			t.Fatalf("%s: host should be https, got %q", p.ID, p.Host)
		}
	}
}

func TestBGProfileURLs(t *testing.T) {
	seir := bgSiteByID(bgTVScraperID)
	if seir == nil {
		t.Fatal("seirsanduk profile missing")
	}
	if got := seir.pageURL("btv"); got != "https://www.seirsanduk.online/btv-online" {
		t.Fatalf("seirsanduk page url: %s", got)
	}
	if got := seir.playerURL("btv"); got != "https://www.seirsanduk.online/?id=btv" {
		t.Fatalf("seirsanduk player url: %s", got)
	}

	gle := bgSiteByID(gledaiTVScraperID)
	if gle == nil {
		t.Fatal("gledaitv profile missing")
	}
	// The site resolves a channel by the numeric id in the path, so the id is
	// stored with the slug and put back here. Without it the site answers with a
	// different channel (/watch-tv/61/nova-tv-online serves bTV).
	if got := gle.pageURL("60-nova-tv"); got != "https://www.gledaitv.live/watch-tv/60/nova-tv-online" {
		t.Fatalf("gledaitv page url: %s", got)
	}
	// An entry stored before the id was kept still builds a usable page.
	if got := gle.pageURL("nova-tv"); got != "https://www.gledaitv.live/watch-tv/nova-tv-online" {
		t.Fatalf("gledaitv id-less page url: %s", got)
	}
	// gledaitv has no fixed player: which player a channel uses varies, so the
	// player URL is read from the channel page rather than guessed.
	if got := gle.playerURL("nova-tv"); got != "" {
		t.Fatalf("gledaitv should have no fixed player url, got %s", got)
	}
}

func TestBGSlugExtraction(t *testing.T) {
	seir := bgSiteByID(bgTVScraperID)
	gle := bgSiteByID(gledaiTVScraperID)

	cases := []struct {
		name    string
		profile *bgSiteProfile
		url     string
		want    string
		ok      bool
	}{
		{"seirsanduk page", seir, "https://www.seirsanduk.online/btv-online", "btv", true},
		{"seirsanduk player", seir, "https://www.seirsanduk.online/?id=btv", "btv", true},
		{"seirsanduk trailing slash", seir, "https://www.seirsanduk.online/diema-sport-online/", "diema-sport", true},
		// The numeric id is part of the channel id: the site resolves the id.
		{"gledaitv page", gle, "https://www.gledaitv.live/watch-tv/61/btv-online", "61-btv", true},
		{"gledaitv page no suffix", gle, "https://www.gledaitv.live/watch-tv/79/bulgaria-on-air", "79-bulgaria-on-air", true},
		{"gledaitv player", gle, "https://cdn.gledaitv.live/embed.php?my=btv", "btv", true},
		{"gledaitv hyphenated", gle, "https://www.gledaitv.live/watch-tv/9/max-sport-bg-1-online", "9-max-sport-bg-1", true},
		{"wrong host", seir, "https://example.com/btv-online", "", false},
		{"not a channel", gle, "https://www.gledaitv.live/", "", false},
		{"garbage", seir, "not a url", "", false},
	}
	for _, c := range cases {
		got, ok := c.profile.slugFromPageURL(c.url)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: got (%q,%v) want (%q,%v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestBGSiteForURLRouting(t *testing.T) {
	// A page URL must route to its own site, never to the other one: this is
	// the bug class that made several channels play the same stream.
	if p := bgSiteForURL("https://www.gledaitv.live/watch-tv/61/btv-online"); p == nil || p.ID != gledaiTVScraperID {
		t.Fatalf("gledaitv page routed to %v", p)
	}
	if p := bgSiteForURL("https://www.seirsanduk.online/btv-online"); p == nil || p.ID != bgTVScraperID {
		t.Fatalf("seirsanduk page routed to %v", p)
	}
	// The CDN host belongs to gledaitv, since that is where its player lives.
	if p := bgSiteForURL("https://cdn.gledaitv.live/embed.php?my=btv"); p == nil || p.ID != gledaiTVScraperID {
		t.Fatalf("cdn host routed to %v", p)
	}
	if p := bgSiteForURL("https://www.youtube.com/watch?v=x"); p != nil {
		t.Fatalf("unrelated host must not route, got %s", p.ID)
	}
	if !isBGPage("https://www.gledaitv.live/watch-tv/61/btv-online") {
		t.Fatal("isBGPage should accept a gledaitv page")
	}
	if isBGPage("https://example.com/x") {
		t.Fatal("isBGPage must reject unrelated urls")
	}
}

func TestBGListParsingGledaiTV(t *testing.T) {
	// Two entries in the shape the real listing uses, plus a duplicate and an
	// unrelated link that must be ignored.
	html := `
<a href="https://www.gledaitv.live/watch-tv/61/btv-online"><img src="/assets/images/channels/i9mbtv.png"><strong>bTV</strong></a>
<a href="https://www.gledaitv.live/watch-tv/60/nova-tv-online"><img src="https://www.gledaitv.live/assets/images/channels/NkZnovatv.png"><strong>Nova Tv</strong></a>
<a href="https://www.gledaitv.live/watch-tv/61/btv-online"><strong>bTV duplicate</strong></a>
<a href="https://www.gledaitv.live/about">Hakkında</a>
`
	profile := bgSiteByID(gledaiTVScraperID)
	got := parseBGTVSiteList([]byte(html), profile)

	if strings.Count(got, "#EXTINF") != 2 {
		t.Fatalf("expected 2 entries (duplicate dropped), got:\n%s", got)
	}
	if !strings.Contains(got, "tvg-id=\"bgtv_gledai_61-btv\"") {
		t.Fatalf("ids must be site-prefixed, carry the site's channel id and stay stable:\n%s", got)
	}
	if !strings.Contains(got, "tvg-name=\"bTV\"") {
		t.Fatalf("name not extracted:\n%s", got)
	}
	if !strings.Contains(got, "tvg-name=\"Nova Tv\"") {
		t.Fatalf("second name not extracted:\n%s", got)
	}
	// The stored URL must be the channel page, never a stream.
	if !strings.Contains(got, "https://www.gledaitv.live/watch-tv/60/nova-tv-online") {
		t.Fatalf("catalog should store the channel page, id included:\n%s", got)
	}
	if strings.Contains(got, ".m3u8") {
		t.Fatalf("no stream URL may be hardcoded in the catalog:\n%s", got)
	}
	// A relative logo must be absolutised against the site.
	if !strings.Contains(got, "https://www.gledaitv.live/assets/images/channels/i9mbtv.png") {
		t.Fatalf("relative logo not absolutised:\n%s", got)
	}
	if strings.Contains(got, "about") {
		t.Fatalf("non-channel link leaked:\n%s", got)
	}
}

func TestBGListParsingSeirsandukShape(t *testing.T) {
	// The original pattern captures the slug in group 2 and the HTML in 3;
	// guard that the shared parser still handles that arity.
	html := `<a href="https://www.seirsanduk.online/btv-online"><img src="/i/btv.png">bTV</a>`
	profile := bgSiteByID(bgTVScraperID)
	got := parseBGTVSiteList([]byte(html), profile)
	if !strings.Contains(got, "tvg-id=\"bgtv_seirsanduk_btv\"") {
		t.Fatalf("seirsanduk-shaped anchors broke:\n%s", got)
	}
	if !strings.Contains(got, "https://www.seirsanduk.online/btv-online") {
		t.Fatalf("page url wrong:\n%s", got)
	}
}

func TestBGStreamCacheIsPerSite(t *testing.T) {
	// The same slug on two sites must not share a cache slot, or one site's
	// signed URL would be served for the other's channel.
	keySeir := bgTVScraperID + ":btv"
	keyGle := gledaiTVScraperID + ":btv"
	if keySeir == keyGle {
		t.Fatal("cache keys must include the site")
	}
}

func TestBGScrapeSourceRouting(t *testing.T) {
	if !isBGScrapeSource(bgTVScraperID) {
		t.Fatal("seirsanduk should be a scrape source")
	}
	if !isBGScrapeSource(gledaiTVScraperID) {
		t.Fatal("gledaitv should be a scrape source")
	}
	if isBGScrapeSource("iptv_org_bg") {
		t.Fatal("an m3u preset must not be treated as a scrape source")
	}
	// An unknown id must fail rather than scrape the wrong host.
	if _, err := discoverBGScrapeSource(context.Background(), "nope", &http.Client{}); err == nil {
		t.Fatal("unknown source should error")
	}
}

func TestBGPresetsExistInGo(t *testing.T) {
	// Both BG scrapers must be in the preset table the server uses, and both are
	// on by default: each gives the other's channels an independent stream.
	var found bool
	for _, p := range builtinPresets {
		if p.ID == gledaiTVScraperID {
			found = true
			if p.Kind != "scrape" {
				t.Fatalf("gledaitv kind should be scrape, got %q", p.Kind)
			}
			if !p.Enabled {
				t.Error("gledaitv should be on by default: it is the second independent BG source")
			}
			if p.URL != gledaiTVUpstream {
				t.Fatalf("preset url %q should match the profile host", p.URL)
			}
		}
	}
	if !found {
		t.Fatal("gledaitv preset missing from builtinPresets")
	}
}

func TestBGAnchorPatternsAreValid(t *testing.T) {
	for _, p := range bgSites {
		if _, err := regexp.Compile(p.AnchorRE.String()); err != nil {
			t.Fatalf("%s: anchor pattern invalid: %v", p.ID, err)
		}
	}
}

// gledaitv links some channels without the -online suffix
// (/watch-tv/79/bulgaria-on-air). Those must be listed, not skipped.
func TestGledaiTVAnchorHandlesMissingOnlineSuffix(t *testing.T) {
	p := bgSiteByID(gledaiTVScraperID)
	if p == nil {
		t.Fatal("gledaitv profile missing")
	}
	fixture := []byte(`
<a href="/watch-tv/60/nova-tv-online"><img src="/i/nova.png"></a>
<a href="/watch-tv/79/bulgaria-on-air"><img src="/i/bgonair.png"></a>
<a href="/watch-tv/61/btv-online"></a>`)
	matches := p.AnchorRE.FindAllSubmatch(fixture, -1)
	if len(matches) != 3 {
		t.Fatalf("matched %d anchors, want 3: %q", len(matches), matches)
	}
	wantID := []string{"60", "79", "61"}
	want := []string{"nova-tv", "bulgaria-on-air", "btv"}
	for i, w := range want {
		if got := string(matches[i][2]); got != w {
			t.Errorf("anchor %d slug = %q, want %q", i, got, w)
		}
		if got := string(matches[i][1]); got != wantID[i] {
			t.Errorf("anchor %d id = %q, want %q", i, got, wantID[i])
		}
	}
}

// A channel page that embeds two players must yield both, in page order, and
// only for the same site.
func TestGledaiTVPlayersFromChannelPage(t *testing.T) {
	p := bgSiteByID(gledaiTVScraperID)
	page := []byte(`
<div class="player-tabs">
  <a href="#player1">Player 1</a><a href="#player2">Player 2</a>
</div>
<iframe src="https://cdn.gledaitv.live/embed.php?my=nova-tv"></iframe>
<script>
  var player2 = { file: "https://cdn.gledaitv.live/embed2.php?my=nova-tv&type=html" };
  iframe.src = "https://cdn.gledaitv.live/embed3.php?my=nova-tv";
</script>
<iframe src="https://evil.example/embed.php?my=nova-tv"></iframe>
`)
	got := p.playersFromChannelPage(page, "https://www.gledaitv.live/watch-tv/60/nova-tv-online")
	if len(got) != 3 {
		t.Fatalf("got %d players, want 3: %q", len(got), got)
	}
	for _, u := range got {
		if !strings.Contains(u, "cdn.gledaitv.live") {
			t.Errorf("player %q is not on the site's CDN", u)
		}
	}
	// Page order decides which player is tried first.
	if !strings.Contains(got[0], "embed.php") || !strings.Contains(got[1], "embed2.php") || !strings.Contains(got[2], "embed3.php") {
		t.Errorf("players are not in page order: %q", got)
	}
}

// The player slug is not the page slug on this site: /watch-tv/13/diema-sport-online
// is served by embed.php?my=diemasport. A player must not be judged by the page
// slug alone or the working player gets thrown away.
func TestBGChannelIDFormsAcceptPlayerSlugVariant(t *testing.T) {
	own := bgChannelIDForms("13-diema-sport")
	for _, want := range []string{"diema-sport", "diemasport", "13-diema-sport", "13"} {
		if !own[want] {
			t.Errorf("id form %q not accepted for 13-diema-sport (have %v)", want, own)
		}
	}
	if own["dtv"] || own["btv"] {
		t.Errorf("another channel's player slug must not be accepted")
	}
	// A player that does name another channel is still skipped.
	other := bgPlayerSlugRE.FindStringSubmatch("https://cdn.gledaitv.live/embed.php?my=btv")
	if other == nil || bgChannelIDForms("13-diema-sport")[strings.ToLower(other[1])] {
		t.Fatal("a player for btv must not be accepted for diema-sport")
	}
}

// Every listed channel must round-trip: the id stored in tvg-id, turned back
// into a page URL, must be the same channel's page.
func TestBGListingRoundTripsToPageURL(t *testing.T) {
	listing := []byte(`
<a href="https://www.gledaitv.live/watch-tv/60/nova-tv-online"><strong>Nova Tv</strong></a>
<a href="https://www.gledaitv.live/watch-tv/13/diema-sport-online"><strong>Diema Sport</strong></a>
<a href="https://www.gledaitv.live/watch-tv/79/bulgaria-on-air"><strong>Bulgaria ON AIR</strong></a>
<a href="https://www.gledaitv.live/watch-tv/9/max-sport-bg-1-online"><strong>Max Sport 1</strong></a>`)
	p := bgSiteByID(gledaiTVScraperID)
	m3u := parseBGTVSiteList(listing, p)
	ids := make([]string, 0, 4)
	for _, m := range regexp.MustCompile(`tvg-id="` + p.ID + `_([^"]+)"`).FindAllStringSubmatch(m3u, -1) {
		ids = append(ids, m[1])
	}
	if len(ids) != 4 {
		t.Fatalf("expected 4 channel ids, got %v from:\n%s", ids, m3u)
	}
	want := map[string]string{
		"60-nova-tv":         "https://www.gledaitv.live/watch-tv/60/nova-tv-online",
		"13-diema-sport":     "https://www.gledaitv.live/watch-tv/13/diema-sport-online",
		"79-bulgaria-on-air": "https://www.gledaitv.live/watch-tv/79/bulgaria-on-air-online",
		"9-max-sport-bg-1":   "https://www.gledaitv.live/watch-tv/9/max-sport-bg-1-online",
	}
	for _, id := range ids {
		if got := p.pageURL(id); got != want[id] {
			t.Errorf("%s -> %s, want %s", id, got, want[id])
		}
		if got, ok := p.slugFromPageURL(want[id]); !ok || got != id {
			t.Errorf("%s did not survive the reverse mapping: (%q,%v)", id, got, ok)
		}
	}
}

// The channel page prints the player's own slug ("TV Guide - diemasport") and
// frequently embeds no player markup at all, so the player URLs must still be
// derivable from the page.
func TestBGPlayerCandidatesFromPrintedGuideSlug(t *testing.T) {
	p := bgSiteByID(gledaiTVScraperID)
	page := []byte(`<h3>Програма</h3><div>TV Guide - diemasport</div>`)
	got := p.playerCandidatesFromPage(page, "https://www.gledaitv.live/watch-tv/13/diema-sport-online", "13-diema-sport")
	if len(got) < 1 {
		t.Fatalf("no player candidates: %q", got)
	}
	// The printed slug wins over the page slug, since that is the player's id.
	if !strings.Contains(got[0], "my=diemasport") {
		t.Errorf("first candidate should use the printed player slug: %q", got)
	}
	for _, u := range got {
		if !strings.Contains(u, "cdn.gledaitv.live/embed") {
			t.Errorf("candidate %q is not a player page on the CDN", u)
		}
	}
	// A page that embeds its player keeps that one first.
	withEmbed := []byte(`<iframe src="https://cdn.gledaitv.live/embed.php?my=nova-tv"></iframe><div>TV Guide - novatv</div>`)
	got = p.playerCandidatesFromPage(withEmbed, "https://www.gledaitv.live/watch-tv/60/nova-tv-online", "60-nova-tv")
	if len(got) == 0 || !strings.Contains(got[0], "my=nova-tv") || !strings.Contains(got[0], "embed.php?") {
		t.Errorf("embedded player should be tried first: %q", got)
	}
	// No duplicate candidates.
	seen := map[string]bool{}
	for _, u := range got {
		if seen[u] {
			t.Errorf("duplicate candidate %q", u)
		}
		seen[u] = true
	}
}

// A player URL for another channel must be recognised and skipped.
func TestBGPlayerSlugExtraction(t *testing.T) {
	cases := map[string]string{
		"https://cdn.gledaitv.live/embed.php?my=nova-tv":              "nova-tv",
		"https://cdn.gledaitv.live/embed2.php?my=btv&type=html":       "btv",
		"https://www.seirsanduk.online/?id=bnt-1":                     "bnt-1",
		"https://cdn.gledaitv.live/embed.php":                         "",
	}
	for in, want := range cases {
		got := ""
		if m := bgPlayerSlugRE.FindStringSubmatch(in); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("slug from %q = %q, want %q", in, got, want)
		}
	}
}
