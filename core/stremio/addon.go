// Package stremio exposes the Atlas catalog as a Stremio addon.
//
// Why: an M3U playlist gives a player one URL per channel, so a viewer cannot
// choose between a channel's mirrors — the format has no such concept. Stremio's
// stream resource does: Stremio asks for the streams of one item and renders
// whatever comes back as a picker. Publishing every source as its own stream
// turns that picker into the source switcher the TV players never had.
//
// The protocol is small: /manifest.json plus
// /catalog/{type}/{id}.json, /meta/{type}/{id}.json and
// /stream/{type}/{id}.json. Every response needs permissive CORS.
package stremio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"anthology-dav/config"
	"anthology-dav/live"
)

const (
	// liveType is the Stremio content type used for channels.
	liveType = "tv"
	// catalogID is the single catalog this addon publishes.
	catalogID = "atlas-live"
	// idPrefix marks Atlas channel ids so this addon only answers for its own
	// items, whatever else the viewer has installed.
	idPrefix = "atlas:"

	manifestVersion = "1.0.0"
	maxCatalogItems = 500
)

// Handler serves the addon. It needs a base URL so the streams it returns point
// at this server rather than at whatever host Stremio happened to use.
type Handler struct {
	// baseURL is the origin Stremio should fetch streams from, e.g.
	// "http://192.168.1.20:8085". Resolved per request when empty.
	baseURL string
}

// NewHandler builds the addon handler. baseURL may be empty, in which case the
// origin is taken from each incoming request.
func NewHandler(baseURL string) *Handler {
	return &Handler{baseURL: strings.TrimSpace(baseURL)}
}

// Manifest is the subset of the Stremio addon manifest this addon fills in.
type Manifest struct {
	ID          string        `json:"id"`
	Version     string        `json:"version"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Types       []string      `json:"types"`
	Resources   []interface{} `json:"resources"`
	Catalogs    []Catalog     `json:"catalogs"`
	IDPrefixes  []string      `json:"idPrefixes,omitempty"`
	BehaviorHints BehaviorHints `json:"behaviorHints,omitempty"`
}

// Catalog describes one catalog. The "search" extra lets Stremio filter the
// channel list as the viewer types, instead of scrolling hundreds of rows.
type Catalog struct {
	Type  string        `json:"type"`
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Extra []CatalogExtra `json:"extra,omitempty"`
}

// CatalogExtra declares a supported catalog filter.
type CatalogExtra struct {
	Name       string `json:"name"`
	IsRequired bool   `json:"isRequired,omitempty"`
	Options    []string `json:"options,omitempty"`
}

// BehaviorHints keeps Stremio from treating this as a scheduled EPG provider.
// The catalog is a plain channel list: there is no schedule behind it, and
// claiming otherwise would render an empty guide grid.
type BehaviorHints struct {
	EPGProvider bool `json:"epgProvider"`
}

// MetaPreview is the shape Stremio renders in a catalog row.
type MetaPreview struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Poster      string `json:"poster,omitempty"`
	PosterShape string `json:"posterShape,omitempty"`
	Description string `json:"description,omitempty"`
	Logo        string `json:"logo,omitempty"`
	ReleaseInfo string `json:"releaseInfo,omitempty"`
}

// Stream is one playable choice. Stremio lists them in order, which is exactly
// the source ordering the server already computes.
type Stream struct {
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
	// BehaviorHints tells Stremio how to play this. Live TV is an HLS stream
	// proxied over plain HTTP on the LAN, which is neither "web ready" (not MP4,
	// not HTTPS) nor something the player should try to sniff first.
	BehaviorHints *StreamBehaviorHints `json:"behaviorHints,omitempty"`
}

// StreamBehaviorHints mirrors Stremio's stream behaviorHints object.
type StreamBehaviorHints struct {
	// NotWebReady marks a stream that Stremio's built-in web player would choke
	// on: non-HTTPS and/or not MP4. Without it Stremio hands an http:// HLS URL
	// to a page served over https, and the browser blocks it as mixed content.
	NotWebReady bool `json:"notWebReady,omitempty"`
	// ProxyHeaders asks Stremio's own streaming server to re-serve the URL, which
	// is how a mixed-content-blocked stream still plays.
	ProxyHeaders *ProxyHeaders `json:"proxyHeaders,omitempty"`
}

// ProxyHeaders is empty on purpose: Stremio only checks that the object exists.
// An empty object means "proxy this, add no extra headers".
type ProxyHeaders struct{}

// Manifest returns the addon manifest.
func (h *Handler) Manifest() Manifest {
	return Manifest{
		ID:          "app.atlas.server.live",
		Version:     manifestVersion,
		Name:        "Atlas Server",
		Description: "Live TV from your Atlas Server, one stream entry per source — pick the mirror that works.",
		Types:       []string{liveType},
		Resources:   []interface{}{"catalog", "meta", "stream"},
		Catalogs: []Catalog{{
			Type: liveType,
			ID:   catalogID,
			Name: "Atlas Live TV",
			Extra: []CatalogExtra{
				{Name: "search"},
				{Name: "skip"},
			},
		}},
		IDPrefixes: []string{idPrefix},
		BehaviorHints: BehaviorHints{
			EPGProvider: false,
		},
	}
}

// ServeHTTP routes the addon's three resources. A 404 JSON body (not an HTML
// error page) matters: Stremio shows a parse failure rather than "no streams".
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Every addon response must be readable cross-origin; Stremio runs in a web
	// view on TV and fetches these from a different origin.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	path := strings.Trim(r.URL.Path, "/")
	if path == "manifest.json" {
		h.writeJSON(w, h.Manifest())
		return
	}

	parts := strings.Split(path, "/")
	// The addon can be mounted two ways, and both must work:
	//   /stremio/catalog/tv/...  — the prefix, used when the manifest URL carries it
	//   /catalog/tv/...          — the root, used when the manifest was installed as
	//                              /manifest.json, because Stremio resolves every
	//                              other resource relative to the manifest's own URL.
	// Getting this wrong is invisible until install: the manifest loads and the
	// catalogs 404.
	if len(parts) > 0 && parts[0] == "stremio" {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		h.writeJSON(w, map[string]string{"error": "unknown addon route"})
		return
	}
	// Expected: {resource}/{type}/{id...}. The id may itself contain ":" but not
	// "/", so three parts is the normal case; catalog adds a 4th (extra args).
	if len(parts) < 2 {
		h.writeJSON(w, map[string]string{"error": "unknown addon route"})
		return
	}

	switch parts[0] {
	case "catalog":
		h.handleCatalog(w, parts)
	case "meta":
		h.handleMeta(w, r, parts)
	case "stream":
		h.handleStream(w, r, parts)
	default:
		h.writeJSON(w, map[string]string{"error": "unsupported resource"})
	}
}

// handleCatalog lists channels, honouring Stremio's search and skip extras.
func (h *Handler) handleCatalog(w http.ResponseWriter, path []string) {
	typeName := ""
	if len(path) >= 2 {
		typeName = path[1]
	}
	if typeName != "" && typeName != liveType {
		h.writeJSON(w, map[string]any{"metas": []MetaPreview{}})
		return
	}

	// The id segment may carry the extras: "atlas-live/search=news&skip=100".
	catalogIDPart := ""
	if len(path) >= 3 {
		catalogIDPart = path[2]
	}
	search, skip := parseCatalogExtras(catalogIDPart)
	if len(path) >= 4 {
		s, k := parseCatalogExtras(path[3])
		if s != "" {
			search = s
		}
		if k > 0 {
			skip = k
		}
	}

	channels := live.GetVisibleChannels(context.Background())
	if search != "" {
		channels = filterChannels(channels, search)
	}
	if skip > 0 && skip < len(channels) {
		channels = channels[skip:]
	}
	if len(channels) > maxCatalogItems {
		channels = channels[:maxCatalogItems]
	}

	metas := make([]MetaPreview, 0, len(channels))
	for i := range channels {
		metas = append(metas, channelToPreview(&channels[i]))
	}
	h.writeJSON(w, map[string]any{"metas": metas})
}

// handleMeta returns one channel's details, which Stremio needs before it will
// ask for streams.
func (h *Handler) handleMeta(w http.ResponseWriter, r *http.Request, path []string) {
	id := channelIDFromPath(path)
	ch := live.FindChannel(r.Context(), id)
	if ch == nil {
		h.writeJSON(w, map[string]any{"meta": nil})
		return
	}
	preview := channelToPreview(ch)
	h.writeJSON(w, map[string]any{
		"meta": map[string]any{
			"id":          preview.ID,
			"type":        liveType,
			"name":        preview.Name,
			"poster":      preview.Poster,
			"posterShape": "landscape",
			"logo":        preview.Logo,
			"description": preview.Description,
			"releaseInfo": preview.ReleaseInfo,
			"behaviorHints": map[string]any{
				"isLive": true,
			},
		},
	})
}

// handleStream is the point of the addon: every source of the channel becomes
// its own stream entry, so Stremio's list is the source switcher.
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request, path []string) {
	id := channelIDFromPath(path)
	ch := live.FindChannel(r.Context(), id)
	if ch == nil {
		h.writeJSON(w, map[string]any{"streams": []Stream{}})
		return
	}

	base := h.originFor(r)
	rawID := strings.TrimPrefix(ch.ID, "tv:")
	streams := make([]Stream, 0, 8)

	// First entry is the server's own choice, proxied: it is the resilient one,
	// because /live/stream walks the candidates if the first fails.
	primary := fmt.Sprintf("%s/live/stream?id=%s", base, url.QueryEscape(ch.ID))
	streams = append(streams, Stream{
		Name:          "Atlas",
		Title:         fmt.Sprintf("Otomatik · %s", firstNonEmpty(ch.Name, rawID)),
		URL:           primary,
		Description:   "Sunucunun seçtiği kaynak (biri düşerse sıradakine geçer)",
		BehaviorHints: liveStreamHints(),
	})

	// One entry per source, addressed by index so the URLs stay on this server.
	for idx, choice := range live.ChannelSourceChoices(*ch) {
		label := strings.TrimSpace(choice.Label)
		if label == "" {
			label = fmt.Sprintf("Kaynak %d", idx+1)
		}
		title := label
		if choice.Pinned {
			title = "📌 " + label
		}
		streams = append(streams, Stream{
			Name:          label,
			Title:         title,
			URL:           fmt.Sprintf("%s/live/stream?id=%s&src=%d", base, url.QueryEscape(ch.ID), idx),
			Description:   hostOf(choice.URL),
			BehaviorHints: liveStreamHints(),
		})
	}

	h.writeJSON(w, map[string]any{"streams": streams})
}

// liveStreamHints marks every stream this addon returns. They are all HLS behind
// plain HTTP on the LAN: a web page served over https will not fetch that, so
// Stremio must treat them as not-web-ready and proxy them through its own
// streaming server instead of handing the URL to the browser.
func liveStreamHints() *StreamBehaviorHints {
	return &StreamBehaviorHints{
		NotWebReady:  true,
		ProxyHeaders: &ProxyHeaders{},
	}
}

// originFor resolves the origin Stremio must use to reach this server. A player
// on the TV cannot use 127.0.0.1, so a loopback Host is replaced by the LAN
// address when one is configured.
func (h *Handler) originFor(r *http.Request) string {
	if h.baseURL != "" {
		return strings.TrimSuffix(h.baseURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	low := strings.ToLower(host)
	if strings.HasPrefix(low, "127.0.0.1") || strings.HasPrefix(low, "localhost") || strings.HasPrefix(low, "[::1]") {
		// Same port the request came in on, on the LAN interface: a player on the
		// TV can never reach 127.0.0.1.
		if port := portFromHost(r.Host); port > 0 {
			if lan := config.DetectLANAddressesWithScheme(port, r.TLS != nil); lan.PrimaryURL != "" {
				return strings.TrimSuffix(lan.PrimaryURL, "/")
			}
		}
	}
	return scheme + "://" + host
}

func channelToPreview(ch *live.Channel) MetaPreview {
	rawID := strings.TrimPrefix(ch.ID, "tv:")
	name := firstNonEmpty(ch.Name, rawID)
	desc := "Atlas Server · canlı kanal"
	if len(live.ChannelSourceChoices(*ch)) > 1 {
		desc = fmt.Sprintf("Atlas Server · %d kaynak", len(live.ChannelSourceChoices(*ch)))
	}
	return MetaPreview{
		ID:          idPrefix + rawID,
		Type:        liveType,
		Name:        name,
		Poster:      ch.Logo,
		PosterShape: "landscape",
		Logo:        ch.Logo,
		Description: desc,
		ReleaseInfo: ch.CleanGroup,
	}
}

// channelIDFromPath extracts the Atlas channel id from
// [stream, tv, atlas:87, ...] — the prefix is stripped and the "tv:" storage
// prefix is put back, because that is what the catalog is keyed by.
func channelIDFromPath(path []string) string {
	if len(path) < 3 {
		return ""
	}
	id := path[2]
	id = strings.TrimSuffix(id, ".json")
	id = strings.TrimPrefix(id, idPrefix)
	if id == "" {
		return ""
	}
	if !strings.HasPrefix(id, "tv:") {
		id = "tv:" + id
	}
	return id
}

// parseCatalogExtras reads Stremio's "search=...&skip=N" segment. Stremio sends
// it joined with "&" inside one path segment.
func parseCatalogExtras(segment string) (search string, skip int) {
	segment = strings.TrimSuffix(segment, ".json")
	// Stremio usually sends the extras as their own segment ("search=bTV"), but
	// the catalog id can arrive glued on as "atlas-live/search=bTV". Accept both
	// rather than silently ignoring the search in one of the two shapes.
	if idx := strings.LastIndex(segment, "/"); idx >= 0 {
		segment = segment[idx+1:]
	}
	if segment == "" || !strings.Contains(segment, "=") {
		return "", 0
	}
	for _, pair := range strings.Split(segment, "&") {
		key, value, found := strings.Cut(pair, "=")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "search":
			if unescaped, err := url.QueryUnescape(value); err == nil {
				search = strings.TrimSpace(unescaped)
			}
		case "skip":
			if n, err := strconv.Atoi(value); err == nil && n > 0 {
				skip = n
			}
		}
	}
	return search, skip
}

// filterChannels keeps channels whose name or group matches every word of the
// query, which is what a viewer expects from a search box.
func filterChannels(channels []live.Channel, query string) []live.Channel {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(terms) == 0 {
		return channels
	}
	out := make([]live.Channel, 0, len(channels))
	for _, ch := range channels {
		haystack := strings.ToLower(ch.Name + " " + ch.ID + " " + ch.CleanGroup + " " + ch.CustomName)
		matched := true
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, ch)
		}
	}
	return out
}

func (h *Handler) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Addon responses are cheap to rebuild and change whenever a pref changes.
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

// portFromHost returns the port in a Host header, if any.
func portFromHost(host string) int {
	_, portStr, found := strings.Cut(host, ":")
	if !found {
		return 0
	}
	port, err := strconv.Atoi(strings.TrimSpace(portStr))
	if err != nil || port <= 0 {
		return 0
	}
	return port
}

func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
