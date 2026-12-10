package live

import (
	"context"
	"strings"
	"testing"
)

func TestBuiltinPresetsIncludeWorkingBulgarianSources(t *testing.T) {
	byID := make(map[string]ExtraSource, len(builtinPresets))
	for _, p := range builtinPresets {
		byID[p.ID] = p
	}

	bg, ok := byID["iptv_org_bg"]
	if !ok {
		t.Fatal("iptv-org BG preset is missing")
	}
	if bg.Kind != "builtin" {
		t.Errorf("iptv_org_bg kind = %q, want builtin", bg.Kind)
	}
	if !strings.Contains(bg.URL, "iptv-org/iptv") || !strings.HasSuffix(bg.URL, "/bg.m3u") {
		t.Errorf("iptv_org_bg URL = %q, want the iptv-org bg.m3u playlist", bg.URL)
	}
	if bg.Enabled {
		t.Error("iptv_org_bg must stay opt-in (Enabled=false)")
	}

	if _, ok := byID["freetv_bg"]; !ok {
		t.Fatal("freetv_bg preset is missing")
	}

	// The scrape source must never come back as an enabled preset: it cannot
	// produce a playable stream (see bgtv.go).
	for _, p := range builtinPresets {
		if p.Kind == "scrape" {
			t.Errorf("unexpected scrape preset %q: scraped HTML pages are not playable streams", p.ID)
		}
	}
}

func TestRetiredBGScraperFailsLoudly(t *testing.T) {
	if !IsRetiredExtraSource(retiredBGScraperID) {
		t.Fatal("retired BG scraper id is not recognised")
	}
	if IsRetiredExtraSource("iptv_org_bg") {
		t.Fatal("active preset reported as retired")
	}

	_, _, err := fetchExtraSourceContent(context.Background(), ExtraSource{
		ID:      retiredBGScraperID,
		Name:    "BG Live TV · Seirsanduk",
		Kind:    "scrape",
		URL:     "https://www.seirsanduk.online",
		Enabled: true,
	}, "", false)
	if err == nil {
		t.Fatal("expected a descriptive error for the retired BG scraper")
	}
	if !strings.Contains(err.Error(), "iptv-org BG") {
		t.Errorf("retired-source error should point at the replacement source, got: %v", err)
	}
}

func TestBulgarianChannelAliasesMatchEPGIDs(t *testing.T) {
	cases := map[string]string{
		"BNT1.bg":          "bnt1",
		"bnt-1-hd":         "bnt1",
		"BNT 1 HD":         "bnt1",
		"BNTWorld.bg":      "bntworld",
		"bTV Action":       "btvaction",
		"NOVA TV HD":       "nova",
		"City.bg":          "citytv",
		"TV1.bg":           "tv1",
		"EuronewsBulgaria": "euronewsbulgaria",
	}
	for raw, want := range cases {
		if got := normalizeExtraKey(raw); got != want {
			t.Errorf("normalizeExtraKey(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMergeExtraM3UAddsBulgarianBackupsToMatchingChannel(t *testing.T) {
	base := []Channel{{ID: "tv:BNT1.bg", Name: "BNT 1", Key: "bnt1", StreamURL: "https://shift03.isp.bg/BNT1_HD/index.m3u8"}}
	extra := "#EXTM3U\n#EXTINF:-1 tvg-id=\"BNT1.bg\" group-title=\"Bulgaria\",BNT 1 (1080p)\nhttps://example.com/bnt1-backup.m3u8\n"

	merged, backups, added, entries := MergeExtraM3U(base, "iptv-org BG", extra, true, true)
	if entries != 1 {
		t.Fatalf("entries = %d, want 1", entries)
	}
	if added != 0 || backups != 1 {
		t.Fatalf("added/backups = %d/%d, want 0/1 (existing channel must receive a mirror)", added, backups)
	}
	if len(merged) != 1 || len(merged[0].NamedSources) != 1 {
		t.Fatalf("merged = %+v, want a single channel with one extra source", merged)
	}
	if got := merged[0].NamedSources[0].Name; got != "iptv-org BG" {
		t.Errorf("backup label = %q, want source name", got)
	}
}
