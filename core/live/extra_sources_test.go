package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCleanDisplayNameAndNormalizeExtraKey(t *testing.T) {
	if got := cleanDisplayName("ATV (1080p) [Not 24/7] Ⓖ"); got != "ATV" {
		t.Fatalf("cleanDisplayName mismatch: got %q", got)
	}
	if got := normalizeExtraKey("KanalD.tr@SD"); got != "kanald" {
		t.Fatalf("expected kanald, got %q", got)
	}
	if got := normalizeExtraKey("CBCSport.az@HD"); got != "cbcsport" {
		t.Fatalf("expected cbcsport, got %q", got)
	}
	if got := normalizeExtraKey("360.tr@SD"); got != "tv360" {
		t.Fatalf("expected tv360 alias, got %q", got)
	}
	if got := normalizeExtraKey("TRT Spor 2 Ⓖ"); got != "trtsporyildiz" {
		t.Fatalf("expected trtsporyildiz alias, got %q", got)
	}
	if got := normalizeExtraKey("24TV.tr@SD"); got != "kanal24" {
		t.Fatalf("expected kanal24 alias, got %q", got)
	}
}

func TestMergeExtraM3UBackupsAndNewChannels(t *testing.T) {
	base := []Channel{
		{
			ID:        "tv:ATV.tr",
			Key:       "atv",
			Name:      "ATV HD",
			Group:     "ULUSAL KANALLAR",
			StreamURL: "https://example.com/atv/primary.m3u8",
		},
		{
			ID:        "tv:KanalD.tr",
			Key:       "kanald",
			Name:      "Kanal D HD",
			Group:     "ULUSAL KANALLAR",
			StreamURL: "https://example.com/kanald/primary.m3u8",
		},
	}

	extra := `#EXTM3U
#EXTINF:-1 tvg-id="ATV.tr@SD",ATV (1080p)
https://example.com/atv/primary.m3u8
#EXTINF:-1 tvg-id="ATV.tr@HD",ATV (1080p) [Not 24/7]
https://example.com/atv/backup1080.m3u8
#EXTINF:-1 tvg-id="ATVAlanya.tr@SD",ATV Alanya (720p)
https://example.com/atvalanya/live.m3u8
#EXTINF:-1 tvg-id="KanalD.tr@SD",Kanal D (1080p)
https://demiroren.daioncdn.net/kanald/kanald.m3u8?app=kanald_web&ce=3
#EXTINF:-1 tvg-id="KanalDDrama.tr@SD",Kanal D Drama (1080p)
https://example.com/kanalddrama/live.m3u8
#EXTINF:-1 tvg-id="TRT3.tr@SD",TRT 3 (1080p)
https://proxy.example.workers.dev/?url=https%3A%2F%2Fvavoo.to%2Fvavoo-iptv%2Fplay%2F123
`

	// 1. Backups-only mode (no new channels added)
	bakOnly, bakAdded, chAdded, _ := MergeExtraM3U(base, "iptv-org TR", extra, false, true)
	if len(bakOnly) != 2 {
		t.Fatalf("expected 2 channels in backups-only mode, got %d", len(bakOnly))
	}
	if bakAdded != 2 || chAdded != 0 {
		t.Fatalf("expected bakAdded=2 chAdded=0, got bak=%d ch=%d", bakAdded, chAdded)
	}
	if len(bakOnly[0].NamedSources) != 1 || bakOnly[0].NamedSources[0].URL != "https://example.com/atv/backup1080.m3u8" {
		t.Fatalf("unexpected ATV backups (ATV Alanya must not match ATV): %+v", bakOnly[0].NamedSources)
	}
	if len(bakOnly[1].NamedSources) != 1 || bakOnly[1].NamedSources[0].Name != "iptv-org TR" {
		t.Fatalf("unexpected Kanal D backups (Kanal D Drama must not match Kanal D): %+v", bakOnly[1].NamedSources)
	}

	// 2. Backups + new channels mode with built-in vavoo proxy filtered out
	withNew, bakAdded2, chAdded2, _ := MergeExtraM3U(base, "iptv-org TR", extra, true, true)
	if bakAdded2 != 2 || chAdded2 != 2 || len(withNew) != 4 {
		t.Fatalf("expected bak=2 ch=2 total=4 (vavoo filtered), got bak=%d ch=%d total=%d", bakAdded2, chAdded2, len(withNew))
	}
	if withNew[2].Name != "ATV Alanya" {
		t.Fatalf("expected cleaned channel name 'ATV Alanya', got %q", withNew[2].Name)
	}
	if withNew[2].CleanGroup != "Ekstra · iptv-org TR" {
		t.Fatalf("expected default extra group label, got %q", withNew[2].CleanGroup)
	}

	// 3. Re-merging the same playlist must not duplicate backups or channels
	again, bakAdded3, chAdded3, _ := MergeExtraM3U(withNew, "iptv-org TR", extra, true, true)
	if bakAdded3 != 0 || chAdded3 != 0 || len(again) != len(withNew) {
		t.Fatalf("expected idempotent merge, got bak=%d ch=%d total=%d", bakAdded3, chAdded3, len(again))
	}
}

func TestExtraSourcesRemoteCacheAndLocalFile(t *testing.T) {
	tmpDir := t.TempDir()
	SetDataDir(tmpDir)
	defer func() {
		_ = SetExtraSourcesConfig(DefaultExtraSourcesConfig())
	}()

	var failRemote atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failRemote.Load() {
			http.Error(w, "upstream down", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:-1 tvg-id=\"TRT1.tr\",TRT 1\nhttps://example.com/trt1/remote-mirror.m3u8\n"))
	}))
	defer ts.Close()

	localFile := filepath.Join(tmpDir, "m3u", "local_extra.m3u")
	if err := os.WriteFile(localFile, []byte("#EXTM3U\n#EXTINF:-1 tvg-id=\"MyLocal.tr\",My Local TV\nhttps://example.com/local/live.m3u8\n"), 0644); err != nil {
		t.Fatalf("write local m3u failed: %v", err)
	}

	cfg := ExtraSourcesConfig{
		IncludeNewChannels: true,
		EnabledBuiltins:    []string{},
		CustomSources: []ExtraSource{
			{ID: "remote_test", Name: "Remote Test", Kind: "url", URL: ts.URL + "/list.m3u", Enabled: true},
			{ID: "local_test", Name: "Local Test", Kind: "file", FileName: "../../etc/local_extra.m3u", Enabled: true},
		},
	}
	if err := SetExtraSourcesConfig(cfg); err != nil {
		t.Fatalf("SetExtraSourcesConfig failed: %v", err)
	}

	// Path traversal must be stripped down to basename.
	saved := GetExtraSourcesConfig()
	if saved.CustomSources[1].FileName != "local_extra.m3u" {
		t.Fatalf("expected basename 'local_extra.m3u', got %q", saved.CustomSources[1].FileName)
	}

	base := []Channel{
		{ID: "tv:TRT1.tr", Key: "trt1", Name: "TRT 1 HD", StreamURL: "https://tv-trt1.medya.trt.com.tr/master.m3u8"},
	}
	merged, stats := mergeConfiguredExtraSources(context.Background(), base, true)
	if stats.ExtraBackups != 1 || stats.ExtraChannels != 1 || len(merged) != 2 {
		t.Fatalf("unexpected merge stats: %+v (len=%d)", stats, len(merged))
	}

	// Remote returns 500 -> should transparently fall back to disk cache.
	failRemote.Store(true)
	mergedCached, statsCached := mergeConfiguredExtraSources(context.Background(), base, true)
	if statsCached.ExtraBackups != 1 || len(mergedCached) != 2 {
		t.Fatalf("expected cached fallback to preserve backup, got %+v", statsCached)
	}
}

func TestVerifiedLiveBackupsMultiMirror(t *testing.T) {
	kanald := lookupVerifiedBackups("tv:KanalD.tr", "Kanal D HD")
	if len(kanald) == 0 {
		t.Fatalf("expected official backup URL for Kanal D")
	}
	cbcsport := lookupVerifiedBackups("tv:CBCSport.tr", "CBC Sport HD")
	if len(cbcsport) < 2 {
		t.Fatalf("expected multiple official backup URLs for CBC Sport, got %d", len(cbcsport))
	}
}

func TestBGOfficialPresetIsEmbeddedAndWellFormed(t *testing.T) {
	// The preset must exist and be enabled by default.
	var preset *ExtraSource
	for i := range builtinPresets {
		if builtinPresets[i].ID == BGOfficialSourceID {
			preset = &builtinPresets[i]
			break
		}
	}
	if preset == nil {
		t.Fatalf("built-in preset %q is missing", BGOfficialSourceID)
	}
	if !preset.Enabled {
		t.Fatalf("built-in preset %q should default to enabled", BGOfficialSourceID)
	}
	if len(DefaultExtraSourcesConfig().EnabledBuiltins) == 0 {
		t.Fatalf("default config should enable at least the curated presets")
	}
	found := false
	for _, id := range DefaultExtraSourcesConfig().EnabledBuiltins {
		if id == BGOfficialSourceID {
			found = true
		}
	}
	if !found {
		t.Fatalf("default config should enable %q", BGOfficialSourceID)
	}

	// The embedded copy must be usable with no network access.
	content, ok := embeddedSourceContent(BGOfficialSourceID)
	if !ok {
		t.Fatalf("embedded Bulgarian playlist is missing or has no entries")
	}
	entries := parseExtraM3UEntries(content)
	if len(entries) < 15 {
		t.Fatalf("expected at least 15 curated Bulgarian channels, got %d", len(entries))
	}

	seenURL := make(map[string]bool, len(entries))
	seenName := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.name == "" {
			t.Fatalf("curated entry has no name: %+v", e)
		}
		if seenName[e.name] {
			t.Fatalf("duplicate curated channel name %q", e.name)
		}
		seenName[e.name] = true
		if len(e.urls) == 0 {
			t.Fatalf("curated channel %q has no stream URL", e.name)
		}
		for _, u := range e.urls {
			if !strings.HasPrefix(u, "https://") {
				t.Fatalf("curated channel %q must use HTTPS, got %q", e.name, u)
			}
			if seenURL[u] {
				t.Fatalf("duplicate curated stream URL %q", u)
			}
			seenURL[u] = true
		}
	}

	// National public broadcaster coverage.
	wantNames := []string{"BNT 1", "BNT 2", "BNT 3", "BNT 4", "City TV", "TV 1"}
	for _, want := range wantNames {
		if !seenName[want] {
			t.Fatalf("curated playlist is missing expected channel %q", want)
		}
	}

	// Pay-TV and IPTV-reseller feeds must never be part of the curated list.
	forbidden := []string{"diemasport", "maxsport", "btvcinema", "btvcomedy", "213.91.179.28", "vidlink", "vavoo"}
	lowContent := strings.ToLower(content)
	for _, bad := range forbidden {
		if strings.Contains(lowContent, bad) {
			t.Fatalf("curated playlist must not contain %q (pay-TV / reseller source)", bad)
		}
	}
}

func TestBGOfficialPresetMergesAsNewChannels(t *testing.T) {
	content, ok := embeddedSourceContent(BGOfficialSourceID)
	if !ok {
		t.Fatalf("embedded Bulgarian playlist is missing")
	}

	merged, backups, added, total := MergeExtraM3U(nil, "Bulgaria · Official FTA", content, true, true)
	if total == 0 || added == 0 {
		t.Fatalf("expected curated channels to be added, got total=%d added=%d", total, added)
	}
	if len(merged) != added {
		t.Fatalf("expected %d merged channels, got %d", added, len(merged))
	}

	for _, ch := range merged {
		if ch.Lang != "bg" {
			t.Fatalf("channel %q should carry lang=bg, got %q", ch.Name, ch.Lang)
		}
		if !strings.HasPrefix(ch.Group, "Bulgaristan ·") {
			t.Fatalf("channel %q should keep its localised Bulgarian group, got %q", ch.Name, ch.Group)
		}
		if ch.CleanGroup == "" || strings.Contains(ch.CleanGroup, "Ekstra") {
			t.Fatalf("channel %q lost its real group (%q -> %q)", ch.Name, ch.Group, ch.CleanGroup)
		}
		if !strings.HasPrefix(ch.ID, "tv:") {
			t.Fatalf("channel %q has an unexpected id %q", ch.Name, ch.ID)
		}
		if ch.StreamURL == "" {
			t.Fatalf("channel %q has no primary stream URL", ch.Name)
		}
	}

	// Re-merging the same playlist must not duplicate channels.
	again, moreBackups, moreAdded, _ := MergeExtraM3U(merged, "Bulgaria · Official FTA", content, true, true)
	if moreAdded != 0 {
		t.Fatalf("re-merge added %d duplicate channels", moreAdded)
	}
	if len(again) != len(merged) {
		t.Fatalf("re-merge changed channel count: %d -> %d", len(merged), len(again))
	}
	_ = backups
	_ = moreBackups
}
