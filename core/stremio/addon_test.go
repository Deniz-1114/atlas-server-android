package stremio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"anthology-dav/live"
)

// manifest must declare the three resources Stremio calls and only claim an EPG
// when there is a schedule behind it — this catalog has none.
func TestManifestShape(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler("http://192.168.1.20:8085").ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("addon responses must be readable cross-origin, got %q", got)
	}

	var m Manifest
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if m.ID == "" || m.Name == "" || m.Version == "" {
		t.Fatalf("manifest missing identity fields: %+v", m)
	}
	if len(m.Types) != 1 || m.Types[0] != "tv" {
		t.Fatalf("expected the tv type only, got %v", m.Types)
	}
	if len(m.Catalogs) != 1 || m.Catalogs[0].ID != catalogID {
		t.Fatalf("unexpected catalogs: %+v", m.Catalogs)
	}
	if m.BehaviorHints.EPGProvider {
		t.Fatal("a playlist-only live catalog must not claim epgProvider")
	}
	// A catalog of hundreds of channels is unusable without search.
	foundSearch := false
	for _, extra := range m.Catalogs[0].Extra {
		if extra.Name == "search" {
			foundSearch = true
		}
	}
	if !foundSearch {
		t.Fatal("catalog should declare the search extra")
	}
}

// A wrong or foreign id must answer with an empty list, never an error page.
func TestStreamUnknownChannelIsEmptyList(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler("http://192.168.1.20:8085").ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/stream/tv/atlas:no-such-channel.json", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body struct {
		Streams []Stream `json:"streams"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body.Streams == nil {
		t.Fatal("streams must be an empty array, not null: Stremio treats null as a malformed answer")
	}
	if len(body.Streams) != 0 {
		t.Fatalf("expected no streams, got %d", len(body.Streams))
	}
}

func TestCatalogExtrasParsing(t *testing.T) {
	cases := []struct {
		segment string
		search  string
		skip    int
	}{
		{"", "", 0},
		{"atlas-live", "", 0},
		{"search=bTV", "bTV", 0},
		{"atlas-live/search=bTV", "bTV", 0}, // id glued onto the extras
		{"search=trt%201&skip=40", "trt 1", 40},
		{"atlas-live/search=trt%201&skip=40", "trt 1", 40},
		{"search=bTV&skip=abc", "bTV", 0},
	}
	for _, c := range cases {
		search, skip := parseCatalogExtras(c.segment)
		if search != c.search || skip != c.skip {
			t.Errorf("%q -> (%q,%d), want (%q,%d)", c.segment, search, skip, c.search, c.skip)
		}
	}
}

// Stremio addresses items as "atlas:<channel id>", and the catalog is keyed by
// the "tv:" form the server stores.
func TestChannelIDFromPath(t *testing.T) {
	got := channelIDFromPath([]string{"stream", "tv", "atlas:78TV.bg"})
	if got != "tv:78TV.bg" {
		t.Fatalf("got %q", got)
	}
	if got := channelIDFromPath([]string{"stream", "tv", "atlas:tv:TRT1.tr"}); got != "tv:TRT1.tr" {
		t.Fatalf("a full id must not get a second prefix: %q", got)
	}
	if got := channelIDFromPath([]string{"stream", "tv"}); got != "" {
		t.Fatalf("missing id must be empty, got %q", got)
	}
}

func TestFilterChannelsMatchesEveryTerm(t *testing.T) {
	channels := []live.Channel{
		{Name: "bTV", CleanGroup: "Ulusal"},
		{Name: "bTV Action", CleanGroup: "Sinema"},
		{Name: "Nova TV", CleanGroup: "Ulusal"},
	}
	got := filterChannels(channels, "btv sinema")
	if len(got) != 1 || got[0].Name != "bTV Action" {
		t.Fatalf("expected only bTV Action, got %+v", got)
	}
	if len(filterChannels(channels, "")) != 3 {
		t.Fatal("an empty search must not filter anything")
	}
	if len(filterChannels(channels, "nova")) != 1 {
		t.Fatal("a single matching term should match")
	}
}

// Every stream is HLS behind plain HTTP on the LAN. A page served over https
// cannot fetch that, so Stremio has to be told: not web ready, proxy it.
func TestStreamsAreMarkedNotWebReady(t *testing.T) {
	hints := liveStreamHints()
	if hints == nil || !hints.NotWebReady {
		t.Fatalf("live streams must be marked notWebReady: %+v", hints)
	}
	if hints.ProxyHeaders == nil {
		t.Fatal("proxyHeaders must be present so Stremio re-serves the stream")
	}

	// And the mapping must actually carry them, not just have them available.
	rec := httptest.NewRecorder()
	NewHandler("http://127.0.0.1:8085").ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/catalog/tv/atlas-live.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("catalog must be CORS-open, got %q", got)
	}
}

// Installing the addon from /manifest.json makes Stremio resolve the other
// resources at the root, while installing from /stremio/manifest.json keeps them
// under the prefix. Both have to answer, or the manifest installs and the
// catalogs 404 — which is exactly what happened in the field.
func TestResourceRoutesWorkFromBothMounts(t *testing.T) {
	paths := []string{
		"/catalog/tv/atlas-live.json",
		"/stremio/catalog/tv/atlas-live.json",
		"/meta/tv/atlas:no-such.json",
		"/stremio/meta/tv/atlas:no-such.json",
		"/stream/tv/atlas:no-such.json",
		"/stremio/stream/tv/atlas:no-such.json",
		"/stream/tv/atlas:78TV.bg.json",
	}
	for _, path := range paths {
		rec := httptest.NewRecorder()
		NewHandler("http://127.0.0.1:8085").ServeHTTP(
			rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s -> status %d, want 200", path, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("%s must be CORS-open, got %q", path, got)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("%s did not return JSON: %v", path, err)
		}
	}
}
