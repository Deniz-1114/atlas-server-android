package live

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"anthology-dav/providers"
)

const liveStreamCacheTTL = 45 * time.Second

var verifiedLiveBackups = map[string]string{
	"trtspor":       "https://tv-trtspor1.medya.trt.com.tr/master.m3u8",
	"trtsporyildiz": "https://tv-trtspor2.medya.trt.com.tr/master.m3u8",
	"trt1":          "https://tv-trt1.medya.trt.com.tr/master.m3u8",
	"aspor":         "https://trkvz-live.ercdn.net/asportv/asportv.m3u8",
	"fbtv":          "http://1hskrdto.rocketcdn.com/fenerbahcetv.smil/playlist.m3u8",
	"tv85":          "https://tv8.daioncdn.net/tv8bucuk/tv8bucuk.m3u8?app=tv8bucuk_web&ce=3",
}

// LiveSourceInfo is returned by DiscoverChannelSources for the Web UI.
type LiveSourceInfo struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Quality string `json:"quality"`
	Format  string `json:"format"`
	Alive   bool   `json:"alive"`
}

type cachedLiveResult struct {
	res       *providers.StreamResult
	expiresAt time.Time
}

// Manager coordinates Live TV catalog loading and multi-source stream resolution.
type Manager struct {
	mu          sync.RWMutex
	cache       map[string]cachedLiveResult
	probeClient *http.Client
}

// NewManager creates a new Live TV Manager.
func NewManager() *Manager {
	return &Manager{
		cache: make(map[string]cachedLiveResult),
		probeClient: &http.Client{
			Timeout: 3200 * time.Millisecond,
			Transport: &http.Transport{
				TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
}

func defaultLiveHeaders() map[string]string {
	return map[string]string{
		"User-Agent": DefaultUserAgent,
		"Accept":     "*/*",
	}
}

func makeLiveEntry(name, title, rawURL string, headers map[string]string) *providers.StreamSource {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return nil
	}
	if headers == nil {
		headers = defaultLiveHeaders()
	}
	isMP4 := strings.Contains(strings.ToLower(u), ".mp4")
	format := "hls"
	isHLS := true
	if isMP4 {
		format = "mp4"
		isHLS = false
	}
	return &providers.StreamSource{
		Name:    name,
		Title:   title,
		URL:     u,
		Quality: "1080p",
		Format:  format,
		IsHLS:   isHLS,
		Headers: headers,
	}
}

func (m *Manager) probeLiveStream(ctx context.Context, src *providers.StreamSource) bool {
	alive, _ := m.probeLiveCandidate(ctx, src, false)
	return alive
}

func (m *Manager) probeLiveCandidate(ctx context.Context, src *providers.StreamSource, checkSync bool) (bool, bool) {
	if src == nil || strings.TrimSpace(src.URL) == "" {
		return false, false
	}
	pctx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(pctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	for k, v := range src.Headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}

	resp, err := m.probeClient.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return false, false
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil && len(raw) == 0 {
		return false, false
	}
	if len(raw) == 0 {
		return false, false
	}
	head := strings.TrimSpace(strings.TrimPrefix(string(raw), "\xef\xbb\xbf"))
	lowerHead := strings.ToLower(head)
	if strings.Contains(lowerHead, "<html") || strings.Contains(lowerHead, "<!doctype") {
		return false, false
	}
	isHLSManifest := strings.Contains(head, "#EXTM3U")
	if strings.Contains(strings.ToLower(src.URL), ".m3u8") || strings.Contains(strings.ToLower(src.URL), "/sunshine/") {
		if !isHLSManifest {
			return false, false
		}
	}

	if checkSync && isHLSManifest {
		finalManifestURL := src.URL
		if resp.Request != nil && resp.Request.URL != nil {
			finalManifestURL = resp.Request.URL.String()
		}
		if skew, bad := m.checkHLSAVSync(pctx, finalManifestURL, head, src.Headers); bad {
			log.Printf("[LIVE-SYNC] Demoting %q (%s): A/V PTS skew %.2fs > 1.5s", src.Name, src.Title, skew)
			return true, true
		}
	}

	return true, false
}

func firstNonCommentLine(playlist string) string {
	for _, line := range strings.Split(playlist, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return t
	}
	return ""
}

func resolveRelativeURL(baseStr, refStr string) string {
	b, err := url.Parse(baseStr)
	if err != nil {
		return refStr
	}
	r, err := url.Parse(refStr)
	if err != nil {
		return refStr
	}
	return b.ResolveReference(r).String()
}

func (m *Manager) fetchLimited(ctx context.Context, targetURL string, headers map[string]string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := m.probeClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	finalURL := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil && len(data) == 0 {
		return nil, "", err
	}
	return data, finalURL, nil
}

func (m *Manager) checkHLSAVSync(ctx context.Context, manifestURL, manifestBody string, headers map[string]string) (float64, bool) {
	plURL := manifestURL
	plBody := manifestBody

	// If master playlist, follow first variant playlist
	if strings.Contains(plBody, "#EXT-X-STREAM-INF") {
		varRef := firstNonCommentLine(plBody)
		if varRef == "" {
			return 0, false
		}
		varURL := resolveRelativeURL(plURL, varRef)
		raw, finalVarURL, err := m.fetchLimited(ctx, varURL, headers, 64*1024)
		if err != nil {
			return 0, false
		}
		plURL = finalVarURL
		plBody = string(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	}

	segRef := firstNonCommentLine(plBody)
	if segRef == "" {
		return 0, false
	}
	segURL := resolveRelativeURL(plURL, segRef)
	segBytes, _, err := m.fetchLimited(ctx, segURL, headers, 384*1024)
	if err != nil || len(segBytes) < 188*8 {
		return 0, false
	}
	return checkMPEGTSAVSync(segBytes)
}

func parseTSPacketPTS(b []byte) float64 {
	v := (uint64((b[0]>>1)&0x07) << 30) |
		(uint64(b[1]) << 22) |
		(uint64((b[2]>>1)&0x7F) << 15) |
		(uint64(b[3]) << 7) |
		uint64((b[4]>>1)&0x7F)
	return float64(v) / 90000.0
}

// checkMPEGTSAVSync scans 188-byte MPEG-TS packets and detects large Audio vs Video PTS skew (>1.5s).
func checkMPEGTSAVSync(data []byte) (float64, bool) {
	start := bytes.IndexByte(data, 0x47)
	if start < 0 {
		return 0, false
	}
	hasVideo := false
	hasAudio := false
	var firstVideoPTS, firstAudioPTS float64

	for off := start; off+188 <= len(data); off += 188 {
		if data[off] != 0x47 {
			// Resync if needed
			next := bytes.IndexByte(data[off:], 0x47)
			if next < 0 {
				break
			}
			off += next - 188
			continue
		}
		pusi := (data[off+1] >> 6) & 1
		if pusi == 0 {
			continue
		}
		afc := (data[off+3] >> 4) & 3
		pos := off + 4
		if afc == 2 || afc == 3 {
			if pos >= off+188 {
				continue
			}
			pos += 1 + int(data[pos])
		}
		if pos+14 > off+188 {
			continue
		}
		if data[pos] != 0x00 || data[pos+1] != 0x00 || data[pos+2] != 0x01 {
			continue
		}
		sid := data[pos+3]
		ptsFlag := (data[pos+7] >> 6) & 2
		if ptsFlag == 0 {
			continue
		}
		pts := parseTSPacketPTS(data[pos+9 : pos+14])
		if sid >= 0xE0 && sid <= 0xEF && !hasVideo {
			firstVideoPTS = pts
			hasVideo = true
		} else if sid >= 0xC0 && sid <= 0xDF && !hasAudio {
			firstAudioPTS = pts
			hasAudio = true
		}
		if hasVideo && hasAudio {
			break
		}
	}

	if !hasVideo || !hasAudio {
		return 0, false
	}
	diff := math.Abs(firstVideoPTS - firstAudioPTS)
	const wrapSec = 8589934592.0 / 90000.0
	if diff > wrapSec/2 {
		diff = math.Abs(diff - wrapSec)
	}
	return diff, diff > 1.5
}

func (m *Manager) collectCandidates(ctx context.Context, targetID string) (*Channel, []providers.StreamSource) {
	ch := FindChannel(ctx, targetID)
	chName := targetID
	if ch != nil {
		chName = ch.Name
	}

	var official []providers.StreamSource
	seen := make(map[string]bool)
	addSource := func(src *providers.StreamSource) {
		if src == nil || strings.TrimSpace(src.URL) == "" || seen[src.URL] {
			return
		}
		seen[src.URL] = true
		official = append(official, *src)
	}

	resolveMaybeYouTube := func(name, label, rawURL string) {
		if ytID := providers.ExtractYouTubeID(rawURL); ytID != "" {
			if ytSrc := providers.ExtractYouTubeInnertube(ctx, ytID); ytSrc != nil {
				ytSrc.Name = name + " · YouTube"
				ytSrc.Title = chName + " [Canlı · YouTube]"
				addSource(ytSrc)
			}
			return
		}
		addSource(makeLiveEntry(name, label, rawURL, nil))
	}

	var koolTarget, koolFallbackURL string
	isSport := false

	if ch != nil {
		if ch.StreamURL != "" && !isKoolPlaceholder(ch.StreamURL) {
			resolveMaybeYouTube("Resmi Akış", ch.Name+" [Canlı HD · Resmi]", ch.StreamURL)
		} else if isKoolPlaceholder(ch.StreamURL) {
			koolFallbackURL = ch.StreamURL
		}

		for i, bURL := range ch.Backups {
			suffix := " [Yedek Akış]"
			if len(ch.Backups) > 1 {
				suffix = fmt.Sprintf(" [Yedek Akış %d]", i+1)
			}
			resolveMaybeYouTube("Yedek", ch.Name+suffix, bURL)
		}

		for _, ns := range ch.NamedSources {
			resolveMaybeYouTube(ns.Name, fmt.Sprintf("%s [%s]", ch.Name, ns.Name), ns.URL)
		}

		verifiedKey := StripQualitySuffix(CleanKey(strings.TrimPrefix(ch.ID, "tv:")))
		if vURL, ok := verifiedLiveBackups[verifiedKey]; ok {
			addSource(makeLiveEntry("Resmi Yedek", ch.Name+" [Resmi Akış]", vURL, nil))
		}

		if koolFallbackURL != "" {
			koolTarget = GetKoolKeyByURLOrID(koolFallbackURL)
		}
		if koolTarget == "" {
			koolTarget = ExtractCanonicalKey(ch.ID)
			if !HasKoolKey(koolTarget) {
				nameKey := ExtractCanonicalKey(ch.Name)
				if HasKoolKey(nameKey) {
					koolTarget = nameKey
				}
			}
		}
		isSport = ch.IsSport
	} else {
		koolTarget = GetKoolKeyByURLOrID(targetID)
		if koolTarget == "" {
			koolTarget = ExtractCanonicalKey(targetID)
		}
		if FindSportChannelMapping(targetID) != nil {
			isSport = true
		}
	}

	// Resolve Kool.ws and Sports platforms in parallel
	var (
		wg         sync.WaitGroup
		koolList   []providers.StreamSource
		sportList  []providers.StreamSource
	)

	if koolTarget != "" || koolFallbackURL != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			koolList = ResolveAllKoolStreams(ctx, koolTarget, chName, koolFallbackURL)
		}()
	}

	if isSport {
		wg.Add(1)
		go func() {
			defer wg.Done()
			idArg := targetID
			if ch != nil {
				idArg = ch.ID
			}
			sportList = ResolveMultiSportStreams(ctx, idArg, chName, true)
		}()
	}

	wg.Wait()

	// Order: Official streams first, then Kool.ws, then Sports platforms
	candidates := make([]providers.StreamSource, 0, len(official)+len(koolList)+len(sportList))
	candidates = append(candidates, official...)
	for _, s := range koolList {
		if s.URL != "" && !seen[s.URL] {
			seen[s.URL] = true
			candidates = append(candidates, s)
		}
	}
	for _, s := range sportList {
		if s.URL != "" && !seen[s.URL] {
			seen[s.URL] = true
			candidates = append(candidates, s)
		}
	}

	return ch, candidates
}

// ResolveChannel resolves a Live TV channel to a StreamResult (with working candidates prioritized).
// preferredSource optionally filters/prioritizes by source name substring (e.g., "kool s6", "mahsun", "resmi").
func (m *Manager) ResolveChannel(ctx context.Context, targetID, preferredSource string) (*providers.StreamResult, error) {
	pref := strings.ToLower(strings.TrimSpace(preferredSource))
	cacheKey := strings.ToLower(strings.TrimSpace(targetID)) + "|" + pref

	m.mu.RLock()
	if entry, ok := m.cache[cacheKey]; ok && time.Now().Before(entry.expiresAt) && entry.res != nil {
		res := entry.res
		m.mu.RUnlock()
		return res, nil
	}
	m.mu.RUnlock()

	_, candidates := m.collectCandidates(ctx, targetID)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("live: no stream sources found for %q", targetID)
	}

	// If a specific source preference was given, move matching candidates to the front
	if pref != "" && pref != "auto" {
		var matched, rest []providers.StreamSource
		for _, c := range candidates {
			if strings.Contains(strings.ToLower(c.Name+" "+c.Title), pref) {
				matched = append(matched, c)
			} else {
				rest = append(rest, c)
			}
		}
		if len(matched) > 0 {
			candidates = append(matched, rest...)
		}
	}

	// Probe candidates in parallel (prioritizing synced alive streams over desynced/unverified ones)
	checkSync := len(candidates) > 1
	aliveFlags := make([]bool, len(candidates))
	desyncFlags := make([]bool, len(candidates))
	var wg sync.WaitGroup
	for i := range candidates {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			aliveFlags[idx], desyncFlags[idx] = m.probeLiveCandidate(ctx, &candidates[idx], checkSync)
		}(i)
	}
	wg.Wait()

	var syncedAlive, desyncAlive, fallback []providers.StreamSource
	for i, c := range candidates {
		if aliveFlags[i] {
			if desyncFlags[i] {
				desyncAlive = append(desyncAlive, c)
			} else {
				syncedAlive = append(syncedAlive, c)
			}
		} else {
			fallback = append(fallback, c)
		}
	}

	ordered := make([]providers.StreamSource, 0, len(candidates))
	ordered = append(ordered, syncedAlive...)
	ordered = append(ordered, desyncAlive...)
	ordered = append(ordered, fallback...)
	res := &providers.StreamResult{
		Primary: ordered[0],
	}
	if len(ordered) > 1 {
		res.Alternates = ordered[1:]
	}

	m.mu.Lock()
	m.cache[cacheKey] = cachedLiveResult{
		res:       res,
		expiresAt: time.Now().Add(liveStreamCacheTTL),
	}
	m.mu.Unlock()

	return res, nil
}

// DiscoverChannelSources returns all resolved sources with their liveness status for the Web UI.
func (m *Manager) DiscoverChannelSources(ctx context.Context, targetID string) (*Channel, []LiveSourceInfo) {
	ch, candidates := m.collectCandidates(ctx, targetID)
	if len(candidates) == 0 {
		return ch, nil
	}

	aliveFlags := make([]bool, len(candidates))
	var wg sync.WaitGroup
	for i := range candidates {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			aliveFlags[idx] = m.probeLiveStream(ctx, &candidates[idx])
		}(i)
	}
	wg.Wait()

	infos := make([]LiveSourceInfo, 0, len(candidates))
	for i, c := range candidates {
		infos = append(infos, LiveSourceInfo{
			Index:   i,
			Name:    c.Name,
			Title:   c.Title,
			Quality: providers.NormalizeQuality(c.Quality),
			Format:  c.Format,
			Alive:   aliveFlags[i],
		})
	}
	return ch, infos
}
