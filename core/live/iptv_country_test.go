package live

import (
	"strings"
	"testing"
)

func TestIptvCountryIDsAndURLs(t *testing.T) {
	// The id rule has to be exactly this, or a country enabled in the app would
	// resolve to nothing in the engine.
	if got := IptvCountryPresetID("BG"); got != "iptv_bg" {
		t.Fatalf("preset id: %s", got)
	}
	if got := IptvCountryPresetID(" cy "); got != "iptv_cy" {
		t.Fatalf("preset id should trim and lower: %s", got)
	}

	src := IptvCountrySource("iptv_bg")
	if src.ID != "iptv_bg" || src.Kind != "builtin" || !src.Enabled {
		t.Fatalf("unexpected source: %+v", src)
	}
	if src.URL != "https://raw.githubusercontent.com/iptv-org/iptv/master/streams/bg.m3u" {
		t.Fatalf("unexpected url: %s", src.URL)
	}
}

func TestIptvCountryRejectsUnknownIDs(t *testing.T) {
	// An id that is not a known country must not turn into a request: the
	// repository holds provider-split playlists (uk_pluto.m3u) and non-playlist
	// files, and guessing is how a source ends up pointing at the wrong thing.
	for _, id := range []string{"iptv_zz", "iptv_uk2", "iptv_", "iptv_b", "iptv_bgg", "iptv_bg.m3u", "bgtv_gledai", "", "iptv_BG_x"} {
		if IsIptvCountryPreset(id) {
			t.Fatalf("%q must not be a country preset", id)
		}
		if src := IptvCountrySource(id); src.ID != "" || src.URL != "" {
			t.Fatalf("%q produced a source: %+v", id, src)
		}
	}
	for _, id := range []string{"iptv_bg", "iptv_tr", "iptv_uk", "iptv_us", "IPtv_TR"} {
		if !IsIptvCountryPreset(id) {
			t.Fatalf("%q should be a country preset", id)
		}
	}
	// The removed BG playlists are gone, but the country ids cover them again.
	if !IsIptvCountryPreset("iptv_bg") || !IsIptvCountryPreset("iptv_cy") {
		t.Fatal("bg and cy should be selectable as iptv-org countries")
	}
}

func TestIptvCountryListIsWellFormed(t *testing.T) {
	for code := range iptvCountryCodes {
		if len(code) != 2 || code != strings.ToLower(code) {
			t.Fatalf("bad country code %q", code)
		}
	}
	// A handful that must always be there: the ones the app ships visibly.
	for _, code := range []string{"tr", "az", "bg", "cy", "de", "fr", "us", "ru", "gr", "ro", "rs", "ua"} {
		if !iptvCountryCodes[code] {
			t.Fatalf("missing country %q", code)
		}
	}
	if len(iptvCountryCodes) < 190 {
		t.Fatalf("expected the full iptv-org country set, got %d", len(iptvCountryCodes))
	}
}

func TestIptvCountryPresetsSurviveSanitize(t *testing.T) {
	cfg := sanitizeExtraConfig(ExtraSourcesConfig{
		EnabledBuiltins: []string{"iptv_tr", "iptv_bg", "iptv_zz", "bgtv_seirsanduk", "iptv_bg"},
	})
	joined := strings.Join(cfg.EnabledBuiltins, ",")
	if joined != "iptv_tr,iptv_bg,bgtv_seirsanduk" {
		t.Fatalf("unexpected enabled builtins: %q", joined)
	}
	// Countries are opt-in: none of them may come back from the defaults.
	for _, id := range DefaultExtraSourcesConfig().EnabledBuiltins {
		if IsIptvCountryPreset(id) {
			t.Fatalf("country preset %q enabled by default", id)
		}
	}
}
