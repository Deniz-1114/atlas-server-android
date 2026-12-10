package live

import (
	"strings"
	"testing"
)

func TestBGChannelLogoLookup(t *testing.T) {
	cases := []struct{ keys []string; want bool }{
		{[]string{"BNT1.bg@SD"}, true},        // iptv-org id with quality marker
		{[]string{"BNT1.bg"}, true},           // Free-TV id
		{[]string{"bnt1"}, true},              // bare key, .bg suffix added
		{[]string{"", "Nova News"}, true},     // name fallback
		{[]string{"definitely-not-a-channel"}, false},
		{[]string{""}, false},
	}
	for _, tc := range cases {
		got := bgChannelLogo(tc.keys...)
		if tc.want && got == "" {
			t.Errorf("bgChannelLogo(%v) = empty, want a logo", tc.keys)
		}
		if !tc.want && got != "" {
			t.Errorf("bgChannelLogo(%v) = %q, want empty", tc.keys, got)
		}
		if got != "" && !strings.HasPrefix(got, "https://") {
			t.Errorf("logo for %v is not https: %q", tc.keys, got)
		}
	}
}

func TestEmbeddedBGLogosAreRasterOnly(t *testing.T) {
	for id, u := range bgChannelLogos {
		low := strings.ToLower(u)
		if strings.HasSuffix(low, ".svg") {
			t.Errorf("%s: SVG logos are skipped on purpose, got %q", id, u)
		}
		if !strings.HasPrefix(u, "https://") {
			t.Errorf("%s: logo must be https, got %q", id, u)
		}
	}
	// 85 iptv-org BG entries; 63 have a genuine raster logo, the rest stay on the
	// default tile (7 have no logo at all, 5 only publish SVG).
	if len(bgChannelLogos) < 55 {
		t.Errorf("expected the curated BG logo set (~63 entries), got %d", len(bgChannelLogos))
	}
}

func TestBGChannelLogoForOnlyFillsGaps(t *testing.T) {
	// A playlist-provided logo must win: callers only consult the table when the
	// channel is still on the generic tile.
	withLogo := Channel{ID: "tv:BNT1.bg", Key: "bnt1", Name: "BNT 1", Logo: "https://example.com/bnt1.png"}
	if got := bgChannelLogoFor(withLogo); got != "" {
		t.Errorf("bgChannelLogoFor() = %q, want empty (playlist logo already present)", got)
	}
	// A channel left on the generic tile gets the real logo.
	plain := Channel{ID: "tv:BNT1.bg@SD", Key: "bnt1", Name: "BNT 1", Logo: DefaultLogo}
	if got := bgChannelLogoFor(plain); got == "" {
		t.Error("expected a logo for a channel stuck on the default tile")
	}
}

func TestMergeExtraM3UFillsMissingBulgarianLogos(t *testing.T) {
	playlist := "#EXTM3U\n" +
		"#EXTINF:-1 tvg-id=\"BNT1.bg@SD\" group-title=\"Bulgaria\",BNT 1 (1080p)\nhttps://example.com/bnt1.m3u8\n" +
		"#EXTINF:-1 tvg-id=\"AgroTV.bg@SD\" group-title=\"Bulgaria\",Agro TV\nhttps://example.com/agro.m3u8\n" +
		"#EXTINF:-1 tvg-id=\"Unknown.bg@SD\" group-title=\"Bulgaria\",Unknown Channel\nhttps://example.com/u.m3u8\n" +
		"#EXTINF:-1 tvg-id=\"Logged.bg@SD\" tvg-logo=\"https://example.com/own.png\",Logged\nhttps://example.com/l.m3u8\n"

	merged, _, added, _ := MergeExtraM3U(nil, "iptv-org BG", playlist, true, false)
	if added != 4 {
		t.Fatalf("added = %d, want 4", added)
	}
	byID := map[string]Channel{}
	for _, ch := range merged {
		byID[ch.ID] = ch
	}

	// BNT1.bg is one of the imgur-hosted entries in the curated table.
	if ch := byID["tv:BNT1.bg@SD"]; ch.Logo == DefaultLogo || !strings.HasPrefix(ch.Logo, "https://") {
		t.Errorf("BNT 1 logo = %q, want the embedded table entry", ch.Logo)
	}
	if ch := byID["tv:AgroTV.bg@SD"]; ch.Logo == DefaultLogo {
		t.Errorf("Agro TV should have a logo, got the default tile")
	}
	if ch := byID["tv:Unknown.bg@SD"]; ch.Logo != DefaultLogo {
		t.Errorf("unknown channel logo = %q, want the default tile", ch.Logo)
	}
	// A playlist that publishes its own logo keeps it.
	if ch := byID["tv:Logged.bg@SD"]; ch.Logo != "https://example.com/own.png" {
		t.Errorf("playlist logo was overridden: %q", ch.Logo)
	}
}
