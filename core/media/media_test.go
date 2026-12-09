package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalMediaUploadListM3UAndDelete(t *testing.T) {
	tmp := t.TempDir()
	extra := t.TempDir()
	SetDataDir(tmp)
	SetExtraMediaDir(extra)
	t.Cleanup(func() { SetExtraMediaDir("") })

	// Put a read-only external video in extra dir + an ignored .txt file
	if err := os.WriteFile(filepath.Join(extra, "movie.mp4"), []byte("fake-mp4-bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(extra, "notes.txt"), []byte("ignore me"), 0644)

	// Reject unsupported extension and traversal names
	if _, err := SaveUploadedFile("../evil.sh", strings.NewReader("echo hi")); err == nil {
		t.Fatalf("expected unsupported extension error")
	}
	if _, err := SaveUploadedFile("empty.mp3", strings.NewReader("")); err == nil {
		t.Fatalf("expected empty file error")
	}

	// Upload valid audio file (even with directory prefix -> stripped to basename)
	uploaded, err := SaveUploadedFile(`C:\Music\01 - Sunrise.mp3`, strings.NewReader("ID3-sample-audio-data"))
	if err != nil {
		t.Fatalf("SaveUploadedFile failed: %v", err)
	}
	if uploaded.Name != "01 - Sunrise.mp3" || uploaded.Kind != "audio" || uploaded.Mime != "audio/mpeg" || !uploaded.Deletable {
		t.Fatalf("unexpected uploaded metadata: %+v", uploaded)
	}

	all := ListItems("")
	if len(all) != 2 {
		t.Fatalf("expected 2 media items, got %d: %+v", len(all), all)
	}
	audioOnly := ListItems("audio")
	if len(audioOnly) != 1 || audioOnly[0].ID != uploaded.ID {
		t.Fatalf("expected 1 audio item, got %+v", audioOnly)
	}
	videoOnly := ListItems("video")
	if len(videoOnly) != 1 || videoOnly[0].Deletable {
		t.Fatalf("expected 1 read-only external video item, got %+v", videoOnly)
	}

	// External item cannot be deleted
	if err := DeleteManagedItem(videoOnly[0].ID); err == nil {
		t.Fatalf("expected error deleting read-only external file")
	}

	// M3U playlist includes proper base URL & URL-escaped filename
	m3u := BuildMediaM3U("https://192.168.1.10:8085", "")
	if !strings.Contains(m3u, "#EXTM3U") ||
		!strings.Contains(m3u, "https://192.168.1.10:8085/media/file/"+uploaded.ID+"/01%20-%20Sunrise.mp3") ||
		!strings.Contains(m3u, `group-title="Music"`) ||
		!strings.Contains(m3u, `group-title="Videos · External"`) {
		t.Fatalf("unexpected M3U output:\n%s", m3u)
	}

	// Managed item can be deleted
	if err := DeleteManagedItem(uploaded.ID); err != nil {
		t.Fatalf("DeleteManagedItem failed: %v", err)
	}
	if len(ListItems("audio")) != 0 {
		t.Fatalf("expected audio item removed after delete")
	}
}

func TestInternetRadioCRUDAndM3U(t *testing.T) {
	tmp := t.TempDir()
	SetDataDir(tmp)

	initial := ListRadioStations()
	if len(initial) != len(BuiltinRadioStations) {
		t.Fatalf("expected %d built-in stations, got %d", len(BuiltinRadioStations), len(initial))
	}

	// Reject non-HTTP(S) URLs
	if _, err := AddCustomRadioStation("Bad", "file:///etc/passwd", "News", "TR", ""); err == nil {
		t.Fatalf("expected invalid scheme error")
	}

	custom, err := AddCustomRadioStation("My Jazz", "https://example.org/jazz.mp3", "Jazz", "BG", "")
	if err != nil {
		t.Fatalf("AddCustomRadioStation failed: %v", err)
	}
	if custom.Builtin || !custom.Enabled || custom.Country != "BG" {
		t.Fatalf("unexpected custom station: %+v", custom)
	}

	// Disable a built-in station
	off := false
	if _, err := UpdateRadioStation("trt_fm", &off, "", "", "", ""); err != nil {
		t.Fatalf("disable built-in failed: %v", err)
	}
	// Cannot delete a built-in station
	if err := DeleteCustomRadioStation("trt_fm"); err == nil {
		t.Fatalf("expected error deleting built-in station")
	}

	// Reload from disk and verify persistence
	ReloadRadioState()
	m3u := BuildRadioM3U()
	if strings.Contains(m3u, "radio_trt_fm") {
		t.Fatalf("disabled station trt_fm should be excluded from radio.m3u")
	}
	if !strings.Contains(m3u, "https://example.org/jazz.mp3") || !strings.Contains(m3u, `radio="true"`) {
		t.Fatalf("custom station missing from radio.m3u:\n%s", m3u)
	}

	if err := DeleteCustomRadioStation(custom.ID); err != nil {
		t.Fatalf("DeleteCustomRadioStation failed: %v", err)
	}
	if strings.Contains(BuildRadioM3U(), "example.org/jazz.mp3") {
		t.Fatalf("deleted custom station should not appear in radio.m3u")
	}
}

func TestBuiltinRadioStationCatalogIsValid(t *testing.T) {
	if len(BuiltinRadioStations) < 30 {
		t.Fatalf("expected a broad built-in radio catalog, got %d stations", len(BuiltinRadioStations))
	}
	seenIDs := make(map[string]bool, len(BuiltinRadioStations))
	seenURLs := make(map[string]bool, len(BuiltinRadioStations))
	trCount := 0
	for _, st := range BuiltinRadioStations {
		if st.ID == "" || st.Name == "" || st.Genre == "" || st.Country == "" {
			t.Fatalf("built-in station has empty required field: %+v", st)
		}
		if seenIDs[st.ID] {
			t.Fatalf("duplicate built-in station id %q", st.ID)
		}
		seenIDs[st.ID] = true
		if seenURLs[st.URL] {
			t.Fatalf("duplicate built-in stream URL %q (id %q)", st.URL, st.ID)
		}
		seenURLs[st.URL] = true
		if !isValidRadioURL(st.URL) {
			t.Fatalf("built-in station %q has an invalid stream URL %q", st.ID, st.URL)
		}
		if !strings.HasPrefix(st.URL, "https://") {
			t.Fatalf("built-in station %q must use HTTPS, got %q", st.ID, st.URL)
		}
		if !st.Builtin || !st.Enabled {
			t.Fatalf("built-in station %q should start builtin and enabled: %+v", st.ID, st)
		}
		if st.Country == "TR" {
			trCount++
		}
	}
	if trCount < 25 {
		t.Fatalf("expected at least 25 Turkish stations, got %d", trCount)
	}
	for _, wantID := range []string{
		"trt_fm", "trt_radyo1", "trt_radyo3", "trt_turku", "trt_nagme",
		"trt_radyo_haber", "trt_antalya", "trt_gap",
		"kral_fm", "kral_pop", "powerturk", "powerpop", "fenomen",
		"radyo_turkuvaz", "number_one_fm", "metro_fm", "kafa_radyo",
	} {
		if !seenIDs[wantID] {
			t.Fatalf("missing expected Turkish built-in station %q", wantID)
		}
	}
}
