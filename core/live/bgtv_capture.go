package live

// Streams a person captured in their own browser.
//
// There is one case no server-side trick can cover: a player that decides what
// to play from a check the server cannot pass (a bot/AdBlock gate, a per-session
// token minted in the page). The person's own browser passes that check by
// existing. So the app offers a page that runs the player in *their* browser and
// posts back the manifest it fetched, and the server keeps it per channel and
// uses it until it expires.
//
// This is a cache of one value per channel, not a catalogue: the URL is still
// signed and short-lived, which is why the stored entry carries its expiry and is
// discarded once it passes.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type capturedEntry struct {
	URL       string `json:"url"`
	PlayerURL string `json:"player_url"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

type captureStore struct {
	mu   sync.Mutex
	path string
	m    map[string]capturedEntry
}

var bgCaptureStore = &captureStore{m: make(map[string]capturedEntry)}

// SetCaptureStorePath points the capture cache at the app's data directory.
func SetCaptureStorePath(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	bgCaptureStore.mu.Lock()
	defer bgCaptureStore.mu.Unlock()
	bgCaptureStore.path = filepath.Join(dir, "live_captures.json")
	bgCaptureStore.m = loadCaptures(bgCaptureStore.path)
}

func loadCaptures(path string) map[string]capturedEntry {
	out := make(map[string]capturedEntry)
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveCaptures(path string, m map[string]capturedEntry) {
	if path == "" {
		return
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, raw, 0o644)
}

// captureKey identifies a channel on a site.
func captureKey(siteID, channelID string) string {
	return strings.TrimSpace(siteID) + ":" + strings.TrimSpace(channelID)
}

// StoreCapturedStream remembers a manifest a person captured for one channel.
// The expiry is read off the URL's own `e` parameter when it has one.
func StoreCapturedStream(siteID, channelID, playerURL, streamURL string, ttl time.Duration) capturedEntry {
	now := time.Now()
	expiresAt := now.Add(ttl)
	if expiry, ok := signedURLExpiry(streamURL); ok {
		// The URL's own signature is the truth: if it has already expired there
		// is nothing worth keeping, and pretending otherwise just caches a dead
		// link for the next playback.
		if !expiry.After(now) {
			return capturedEntry{}
		}
		expiresAt = expiry
	}
	if strings.TrimSpace(streamURL) == "" {
		return capturedEntry{}
	}
	entry := capturedEntry{
		URL:       strings.TrimSpace(streamURL),
		PlayerURL: strings.TrimSpace(playerURL),
		CreatedAt: now.Unix(),
		ExpiresAt: expiresAt.Unix(),
	}
	bgCaptureStore.mu.Lock()
	defer bgCaptureStore.mu.Unlock()
	bgCaptureStore.m[captureKey(siteID, channelID)] = entry
	saveCaptures(bgCaptureStore.path, bgCaptureStore.m)
	return entry
}

// CapturedStream returns a still-valid captured manifest for a channel.
func CapturedStream(siteID, channelID string) (capturedEntry, bool) {
	bgCaptureStore.mu.Lock()
	defer bgCaptureStore.mu.Unlock()
	entry, ok := bgCaptureStore.m[captureKey(siteID, channelID)]
	if !ok || entry.URL == "" {
		return capturedEntry{}, false
	}
	if time.Now().Unix() > entry.ExpiresAt {
		delete(bgCaptureStore.m, captureKey(siteID, channelID))
		saveCaptures(bgCaptureStore.path, bgCaptureStore.m)
		return capturedEntry{}, false
	}
	return entry, true
}

// lookups used by the scraper
func lookupCapturedStream(siteID, channelID string) string {
	if entry, ok := CapturedStream(siteID, channelID); ok {
		return entry.URL
	}
	return ""
}

// signedURLExpiry reads the `e` parameter a signed HLS URL carries.
func signedURLExpiry(raw string) (time.Time, bool) {
	const marker = "e="
	i := strings.Index(raw, "?"+marker)
	if i < 0 {
		i = strings.Index(raw, "&"+marker)
	}
	if i < 0 {
		return time.Time{}, false
	}
	rest := raw[i+len(marker)+1:]
	if j := strings.IndexAny(rest, "&#"); j >= 0 {
		rest = rest[:j]
	}
	var secs int64
	for _, r := range rest {
		if r < '0' || r > '9' {
			return time.Time{}, false
		}
		secs = secs*10 + int64(r-'0')
		if secs > 1<<40 {
			return time.Time{}, false
		}
	}
	if secs <= 0 {
		return time.Time{}, false
	}
	return time.Unix(secs, 0), true
}
