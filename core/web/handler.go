package web

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"anthology-dav/auth"
	"anthology-dav/config"
	"anthology-dav/live"
	"anthology-dav/media"
	"anthology-dav/providers"
	"anthology-dav/stream"
	"anthology-dav/vfs"
)

//go:embed assets/logo.png
var atlasLogoPNG []byte

//go:embed assets/favicon.ico
var atlasFaviconICO []byte

// Handler serves the Atlas Web UI and its JSON APIs.
type Handler struct {
	cfg      *config.Config
	cache    *vfs.MemoryCache
	resolver *stream.MultiResolver
	liveMgr  *live.Manager
	proxy    *stream.ProxyHandler
}

// NewHandler creates a new Web UI Handler.
func NewHandler(cfg *config.Config, cache *vfs.MemoryCache, resolver *stream.MultiResolver) *Handler {
	return &Handler{
		cfg:      cfg,
		cache:    cache,
		resolver: resolver,
		proxy:    stream.NewProxyHandler(cfg, cache),
	}
}

// SetLiveServices wires the Live TV manager and shared stream proxy handler into the Web UI handler.
func (h *Handler) SetLiveServices(mgr *live.Manager, proxy *stream.ProxyHandler) {
	h.liveMgr = mgr
	if proxy != nil {
		h.proxy = proxy
	}
}

func (h *Handler) getLiveManager() *live.Manager {
	if h.liveMgr == nil {
		h.liveMgr = live.NewManager()
	}
	return h.liveMgr
}

// ServeHTTP handles root "/" requests, static embedded assets or routes to APIs.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(glassmorphismHTML))
		return
	}
	if r.URL.Path == "/logo.png" || r.URL.Path == "/assets/logo.png" {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(atlasLogoPNG)
		return
	}
	if r.URL.Path == "/favicon.ico" || r.URL.Path == "/assets/favicon.ico" {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(atlasFaviconICO)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.HandleAPI(w, r)
		return
	}
	http.NotFound(w, r)
}

// HandleAPI routes /api/... endpoints.
func (h *Handler) HandleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS, DELETE")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Atlas-Token, X-File-Name")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api")
	switch {
	case path == "/auth/register" && r.Method == http.MethodPost:
		h.handleAuthRegister(w, r)
	case path == "/auth/login" && r.Method == http.MethodPost:
		h.handleAuthLogin(w, r)
	case path == "/auth/logout" && r.Method == http.MethodPost:
		h.handleAuthLogout(w, r)
	case path == "/auth/me" && r.Method == http.MethodGet:
		h.handleAuthMe(w, r)
	case path == "/search":
		h.handleSearch(w, r)
	case path == "/sources":
		h.handleDiscoverSources(w, r)
	case path == "/library" && r.Method == http.MethodGet:
		h.handleLibraryList(w, r)
	case path == "/library/add" && r.Method == http.MethodPost:
		h.handleLibraryAdd(w, r)
	case (path == "/library/remove" && r.Method == http.MethodPost) || (path == "/library" && r.Method == http.MethodDelete):
		h.handleLibraryRemove(w, r)
	case path == "/library/provider" && r.Method == http.MethodPost:
		h.handleLibraryProvider(w, r)
	case path == "/providers":
		h.handleProviders(w, r)
	case path == "/status":
		h.handleStatus(w, r)
	case path == "/live/channels" && r.Method == http.MethodGet:
		h.handleLiveChannels(w, r)
	case path == "/live/sources" && r.Method == http.MethodGet:
		h.handleLiveSources(w, r)
	case path == "/live/epg" && r.Method == http.MethodGet:
		h.handleLiveEPG(w, r)
	case path == "/live/extra-sources" && r.Method == http.MethodGet:
		h.handleLiveExtraSources(w, r)
	case path == "/live/extra-sources" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleLiveExtraSourcesUpdate(w, r)
	case path == "/live/extra-sources/upload" && r.Method == http.MethodPost:
		h.handleLiveExtraSourcesUpload(w, r)
	case strings.HasPrefix(path, "/live/extra-sources/") && r.Method == http.MethodDelete:
		h.handleLiveExtraSourcesDelete(w, r, strings.TrimPrefix(path, "/live/extra-sources/"))
	case path == "/live/reload" && r.Method == http.MethodPost:
		h.handleLiveReload(w, r)
	case path == "/live/health" && r.Method == http.MethodGet:
		h.handleLiveHealth(w, r)
	case path == "/live/health/check" && r.Method == http.MethodPost:
		h.handleLiveHealthCheck(w, r)
	case path == "/live/prefs" && r.Method == http.MethodGet:
		h.handleLivePrefsList(w, r)
	case path == "/live/prefs/bulk" && r.Method == http.MethodPost:
		h.handleLivePrefsBulk(w, r)
	case strings.HasPrefix(path, "/live/prefs/") && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleLivePrefUpdate(w, r, strings.TrimPrefix(path, "/live/prefs/"))
	case strings.HasPrefix(path, "/live/prefs/") && r.Method == http.MethodDelete:
		h.handleLivePrefDelete(w, r, strings.TrimPrefix(path, "/live/prefs/"))
	case path == "/live/epg/status" && r.Method == http.MethodGet:
		h.handleLiveEPGStatus(w, r)
	case path == "/live/epg/refresh" && r.Method == http.MethodPost:
		h.handleLiveEPGRefresh(w, r)
	case path == "/live/scheduler" && r.Method == http.MethodGet:
		h.handleLiveSchedulerStatus(w, r)
	case path == "/backup" && r.Method == http.MethodGet:
		h.handleBackupExport(w, r)
	case path == "/backup/restore" && r.Method == http.MethodPost:
		h.handleBackupRestore(w, r)
	case path == "/ui-prefs" && r.Method == http.MethodGet:
		h.handleUIPrefsGet(w, r)
	case path == "/ui-prefs" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleUIPrefsUpdate(w, r)
	case path == "/media" && r.Method == http.MethodGet:
		h.handleMediaList(w, r)
	case path == "/media/upload" && r.Method == http.MethodPost:
		h.handleMediaUpload(w, r)
	case strings.HasPrefix(path, "/media/") && r.Method == http.MethodDelete:
		h.handleMediaDelete(w, r, strings.TrimPrefix(path, "/media/"))
	case path == "/radio" && r.Method == http.MethodGet:
		h.handleRadioList(w, r)
	case path == "/radio" && r.Method == http.MethodPost:
		h.handleRadioAdd(w, r)
	case strings.HasPrefix(path, "/radio/") && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		h.handleRadioUpdate(w, r, strings.TrimPrefix(path, "/radio/"))
	case strings.HasPrefix(path, "/radio/") && r.Method == http.MethodDelete:
		h.handleRadioDelete(w, r, strings.TrimPrefix(path, "/radio/"))
	case path == "/tmdb/home" && r.Method == http.MethodGet:
		h.handleTMDBHome(w, r)
	case path == "/tmdb/details" && r.Method == http.MethodGet:
		h.handleTMDBDetails(w, r)
	case path == "/tmdb/season" && r.Method == http.MethodGet:
		h.handleTMDBSeason(w, r)
	case path == "/tmdb/discover" && r.Method == http.MethodGet:
		h.handleTMDBDiscover(w, r)
	case path == "/tmdb/person" && r.Method == http.MethodGet:
		h.handleTMDBPerson(w, r)
	default:
		http.Error(w, `{"error":"endpoint not found"}`, http.StatusNotFound)
	}
}

func (h *Handler) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	if !h.cfg.AllowRegistration {
		http.Error(w, `{"error":"yeni kullanıcı kaydı şu anda kapalıdır"}`, http.StatusForbidden)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"geçersiz veri"}`, http.StatusBadRequest)
		return
	}
	u, err := auth.DB().Register(body.Username, body.Password)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusBadRequest)
		return
	}
	sess, err := auth.DB().CreateSession(u.ID)
	if err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "anthology_session",
			Value:    sess.Token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
		"token": sess.Token,
	})
}

func (h *Handler) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		http.Error(w, `{"error":"çok kullanıcılı mod aktif değil"}`, http.StatusBadRequest)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"geçersiz veri"}`, http.StatusBadRequest)
		return
	}
	u, err := auth.DB().Authenticate(body.Username, body.Password)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusUnauthorized)
		return
	}
	sess, err := auth.DB().CreateSession(u.ID)
	if err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "anthology_session",
			Value:    sess.Token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
		"token": sess.Token,
	})
}

func (h *Handler) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("anthology_session"); err == nil && c.Value != "" {
		_ = auth.DB().DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "anthology_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *Handler) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.MultiUser {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"multi_user": false,
			"user":       map[string]string{"username": "local"},
		})
		return
	}
	u := auth.ExtractWebUser(r)
	if u == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"multi_user":     true,
			"user":           nil,
			"login_required": true,
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"multi_user": true,
		"user": map[string]any{
			"id":       u.ID,
			"username": u.Username,
		},
	})
}

func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		_ = json.NewEncoder(w).Encode([]providers.TMDBSearchResult{})
		return
	}

	results, err := providers.SearchTMDBUnified(r.Context(), query)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(results)
}

func (h *Handler) handleDiscoverSources(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mediaType := strings.ToLower(strings.TrimSpace(q.Get("type")))
	tmdbID, _ := strconv.Atoi(q.Get("tmdb_id"))
	title := strings.TrimSpace(q.Get("title"))
	origTitle := strings.TrimSpace(q.Get("original_title"))
	year := strings.TrimSpace(q.Get("year"))
	season, _ := strconv.Atoi(strings.TrimSpace(q.Get("season")))
	episode, _ := strconv.Atoi(strings.TrimSpace(q.Get("episode")))

	if season <= 0 {
		season = 1
	}
	if episode <= 0 {
		episode = 1
	}

	sources := h.resolver.DiscoverSources(r.Context(), mediaType, tmdbID, title, origTitle, year, season, episode)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"sources": sources,
	})
}

func (h *Handler) handleLibraryList(w http.ResponseWriter, r *http.Request) {
	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		items, err := auth.DB().GetUserLibrary(u.ID)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if items == nil {
			items = []config.LibraryItem{}
		}
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	items := config.Library().All()
	_ = json.NewEncoder(w).Encode(items)
}

func (h *Handler) handleLibraryAdd(w http.ResponseWriter, r *http.Request) {
	var item config.LibraryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		http.Error(w, `{"error":"invalid json body"}`, http.StatusBadRequest)
		return
	}
	if item.Title == "" || item.TMDBID <= 0 {
		http.Error(w, `{"error":"missing title or tmdb_id"}`, http.StatusBadRequest)
		return
	}
	if item.Type == "" {
		item.Type = "movie"
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().AddUserLibraryItem(u.ID, item); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if saved, ok := auth.DB().GetUserLibraryItemByTMDB(u.ID, item.Type, item.TMDBID); ok {
			providers.PrewarmLibraryItemMetadata(r.Context(), saved)
			if len(saved.Seasons) > 0 {
				_ = auth.DB().UpdateUserItemSeasons(u.ID, saved.ID, saved.Seasons, saved.AltTitles)
			}
			item = *saved
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "item": item})
		return
	}

	if err := config.Library().Add(item); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	if saved, ok := config.Library().GetByTMDB(item.Type, item.TMDBID); ok {
		providers.PrewarmLibraryItemMetadata(r.Context(), &saved)
		item = saved
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "item": item})
}

func (h *Handler) handleLibraryRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		// Try query param
		body.ID = r.URL.Query().Get("id")
	}
	if body.ID == "" {
		http.Error(w, `{"error":"missing id"}`, http.StatusBadRequest)
		return
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().RemoveUserLibraryItem(u.ID, body.ID); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "removed": body.ID})
		return
	}

	if err := config.Library().Remove(body.ID); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "removed": body.ID})
}

func (h *Handler) handleLibraryProvider(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		http.Error(w, `{"error":"missing id or provider"}`, http.StatusBadRequest)
		return
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			http.Error(w, `{"error":"unauthorized","login_required":true}`, http.StatusUnauthorized)
			return
		}
		if err := auth.DB().UpdateUserProvider(u.ID, body.ID, body.Provider); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "provider": body.Provider})
		return
	}

	if err := config.Library().UpdateProvider(body.ID, body.Provider); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "provider": body.Provider})
}

func (h *Handler) handleProviders(w http.ResponseWriter, r *http.Request) {
	all := providers.All()
	type ProvInfo struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Title    string `json:"title"`
		Category string `json:"category"`
		Icon     string `json:"icon"`
		Domain   string `json:"domain"`
	}
	var list []ProvInfo
	for _, p := range all {
		id := strings.ToLower(p.ID())
		cat := "Genel"
		cleanTitle := p.Name()
		icon := "⚡"
		domain := ""

		switch id {
		// Anime
		case "animecix":
			cat, cleanTitle, icon, domain = "Anime", "AnimeciX", "⛩️", "animecix.tv"
		case "anizium":
			cat, cleanTitle, icon, domain = "Anime", "Anizium", "⛩️", "anizium.co"
		case "sonanime":
			cat, cleanTitle, icon, domain = "Anime", "SonAnime", "⛩️", "sonanime.com"
		case "animom":
			cat, cleanTitle, icon, domain = "Anime", "AniMom", "⛩️", "animom.org"
		case "seicode":
			cat, cleanTitle, icon, domain = "Anime", "SeiCode", "⛩️", "seicode.net"
		case "asyaanimeleri":
			cat, cleanTitle, icon, domain = "Anime", "AsyaAnimeleri", "⛩️", "asyaanimeleri.top"

		// Diziler
		case "diziboxizle":
			cat, cleanTitle, icon, domain = "Dizi", "DiziBox", "📺", "diziboxizle.com"
		case "diziyou":
			cat, cleanTitle, icon, domain = "Dizi", "DiziYou", "📺", "diziyou.one"
		case "dizimom":
			cat, cleanTitle, icon, domain = "Dizi", "DiziMom", "📺", "dizimom.diy"
		case "dizipod":
			cat, cleanTitle, icon, domain = "Dizi", "DiziPod", "📺", "dizipod.com"
		case "dizibak":
			cat, cleanTitle, icon, domain = "Dizi", "DiziBak", "📺", "dizibak.net"
		case "yabancidizi":
			cat, cleanTitle, icon, domain = "Dizi", "Yabancı Dizi", "📺", "yabancidizi.news"
		case "puhutv":
			cat, cleanTitle, icon, domain = "Dizi", "PuhuTV", "📺", "puhutv.com"
		case "trdiziizle":
			cat, cleanTitle, icon, domain = "Dizi", "TrDiziİzle", "📺", "trdiziizle.tv"
		case "tvdiziler":
			cat, cleanTitle, icon, domain = "Dizi", "TvDiziler", "📺", "tvdiziler.tv"
		case "anthology_diziler":
			cat, cleanTitle, icon, domain = "Dizi", "Anthology Dizi Arşivi", "📁", "github.com/falsisdev/anthology"

		// Filmler
		case "hdfilmcehennemi":
			cat, cleanTitle, icon, domain = "Film", "HDFilmCehennemi", "🎬", "hdfilmcehennemi.land"
		case "filmmodu":
			cat, cleanTitle, icon, domain = "Film", "FilmModu", "🎬", "filmmodu.one"
		case "hdfilmizle":
			cat, cleanTitle, icon, domain = "Film", "HDFilmİzle", "🎬", "hdfilmizle.vip"
		case "hdfilmdelisi":
			cat, cleanTitle, icon, domain = "Film", "HDFilmDelisi", "🎬", "hdfilmdelisi.one"
		case "kultfilmler":
			cat, cleanTitle, icon, domain = "Film", "Kült Filmler", "🎬", "kultfilmler.net"
		case "liderfilmizle":
			cat, cleanTitle, icon, domain = "Film", "LiderFilmİzle", "🎬", "liderfilmizle.vip"
		case "setfilmizle":
			cat, cleanTitle, icon, domain = "Film", "SetFilmİzle", "🎬", "setfilmizle.ltd"
		case "vidlink":
			cat, cleanTitle, icon, domain = "Film", "VidLink Cloud", "☁️", "vidlink.pro"
		case "vidmody":
			cat, cleanTitle, icon, domain = "Film", "Vidmody", "🎬", "vidmody.com"
		case "webteizle":
			cat, cleanTitle, icon, domain = "Film", "Webteİzle", "🎬", "webteizle.info"
		case "youtube_dizifilm":
			cat, cleanTitle, icon, domain = "Film", "YouTube Dizi & Film", "▶️", "youtube.com"
		case "anthology_m3u":
			cat, cleanTitle, icon, domain = "Film", "Anthology M3U Arşivi", "📁", "github.com/falsisdev/anthology"
		default:
			cat, cleanTitle, icon, domain = "Diğer", p.Name(), "⚡", ""
		}

		list = append(list, ProvInfo{
			ID:       p.ID(),
			Name:     p.Name(),
			Title:    cleanTitle,
			Category: cat,
			Icon:     icon,
			Domain:   domain,
		})
	}
	_ = json.NewEncoder(w).Encode(list)
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	libCount := len(config.Library().All())
	var curUser *auth.User
	if h.cfg.MultiUser {
		curUser = auth.ExtractWebUser(r)
		if curUser != nil {
			items, _ := auth.DB().GetUserLibrary(curUser.ID)
			libCount = len(items)
		} else {
			libCount = 0
		}
	}
	lan := config.DetectLANAddressesWithScheme(h.cfg.Port, h.cfg.TLSEnabled)
	liveCount := len(live.GetChannels(r.Context()))
	localMediaCount := len(media.ListItems(""))
	radioCount := media.CountEnabledRadioStations()
	resp := map[string]any{
		"status":               "ok",
		"version":              config.AppVersion,
		"tls_enabled":          h.cfg.TLSEnabled,
		"admin_token_required": h.cfg.AdminTokenActive,
		"apple_silicon":        true,
		"providers_count":      providers.Count(),
		"library_count":        libCount,
		"live_channels_count":  liveCount,
		"local_media_count":    localMediaCount,
		"radio_stations_count": radioCount,
		"webdav_root":          lan.PrimaryURL + "/dav/",
		"live_webdav_root":     lan.PrimaryURL + "/dav/" + vfs.FolderLiveTV + "/",
		"playlist_url":         lan.PrimaryURL + "/playlist.m3u",
		"live_playlist_url":    lan.PrimaryURL + "/live.m3u",
		"media_playlist_url":   lan.PrimaryURL + "/media.m3u",
		"radio_playlist_url":   lan.PrimaryURL + "/radio.m3u",
		"lan":                  lan,
		"multi_user":           h.cfg.MultiUser,
		"ui_prefs":             GetDefaultUIPrefs(),
	}
	if curUser != nil {
		resp["user"] = map[string]any{
			"id":       curUser.ID,
			"username": curUser.Username,
		}
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *Handler) clientBaseURL(r *http.Request) string {
	useTLS := (r != nil && r.TLS != nil) ||
		(h.cfg != nil && h.cfg.TLSEnabled) ||
		(r != nil && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	baseURL := h.cfg.BaseURL
	reqHost := ""
	if r != nil {
		reqHost = strings.TrimSpace(r.Host)
	}
	if reqHost != "" {
		lowHost := strings.ToLower(reqHost)
		if strings.HasPrefix(lowHost, "127.0.0.1") || strings.HasPrefix(lowHost, "localhost") || strings.HasPrefix(lowHost, "[::1]") {
			lan := config.DetectLANAddressesWithScheme(h.cfg.Port, useTLS)
			if lan.PrimaryIP != "" && lan.PrimaryIP != "127.0.0.1" && (h.cfg.Host == "" || h.cfg.Host == "0.0.0.0" || h.cfg.Host == "::") {
				return lan.PrimaryURL
			}
			return scheme + "://" + reqHost
		}
		return scheme + "://" + reqHost
	}
	return baseURL
}

func (h *Handler) handleLiveChannels(w http.ResponseWriter, r *http.Request) {
	includeHidden := r.URL.Query().Get("include_hidden") == "1" || strings.EqualFold(r.URL.Query().Get("include_hidden"), "true")
	rawChannels := live.GetChannels(r.Context())
	channels := live.ApplyChannelPrefs(rawChannels, includeHidden)
	prefsSummary := live.GetChannelPrefsSummary()

	groupOrder := make([]string, 0, 12)
	groupCounts := make(map[string]int)
	for _, ch := range channels {
		if _, exists := groupCounts[ch.CleanGroup]; !exists {
			groupOrder = append(groupOrder, ch.CleanGroup)
		}
		groupCounts[ch.CleanGroup]++
	}
	type groupInfo struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	groups := make([]groupInfo, 0, len(groupOrder))
	for _, g := range groupOrder {
		groups = append(groups, groupInfo{Name: g, Count: groupCounts[g]})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"total":          len(channels),
		"total_raw":      len(rawChannels),
		"hidden_count":   prefsSummary.HiddenCount,
		"favorite_count": prefsSummary.FavoriteCount,
		"renamed_count":  prefsSummary.RenamedCount,
		"groups":         groups,
		"channels":       channels,
	})
}

func (h *Handler) handleLiveSources(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, `{"error":"missing id parameter"}`, http.StatusBadRequest)
		return
	}
	ch, sources := h.getLiveManager().DiscoverChannelSources(r.Context(), id)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"channel": ch,
		"sources": sources,
	})
}

func (h *Handler) handleLiveExtraSources(w http.ResponseWriter, r *http.Request) {
	_ = live.GetChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"config":      live.GetExtraSourcesConfig(),
		"stats":       live.GetCatalogStats(),
		"presets":     live.BuiltinExtraSources(),
		"epg_regions": live.BuiltinEPGRegions(),
		"epg_status":  live.GetEPGStatus(),
		"scheduler":   live.GetSchedulerStatus(),
		"prefs":       live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveReload(w http.ResponseWriter, r *http.Request) {
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"stats":  stats,
	})
}

func (h *Handler) handleLiveExtraSourcesUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512*1024)
	var cfg live.ExtraSourcesConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz JSON yapılandırması"})
		return
	}
	for i := range cfg.CustomSources {
		if cfg.CustomSources[i].Kind == "" {
			cfg.CustomSources[i].Kind = "url"
		}
		if cfg.CustomSources[i].Kind == "url" && !live.IsValidExtraHTTPURL(cfg.CustomSources[i].URL) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz http:// veya https:// liste adresi"})
			return
		}
	}
	for _, eu := range cfg.CustomEPGURLs {
		if !live.IsValidExtraHTTPURL(eu) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz http:// veya https:// EPG adresi"})
			return
		}
	}
	if err := live.SetExtraSourcesConfig(cfg); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":      "ok",
		"config":      live.GetExtraSourcesConfig(),
		"stats":       stats,
		"presets":     live.BuiltinExtraSources(),
		"epg_regions": live.BuiltinEPGRegions(),
		"epg_status":  live.GetEPGStatus(),
		"scheduler":   live.GetSchedulerStatus(),
		"prefs":       live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveExtraSourcesUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 7*1024*1024)
	var payload struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Dosya okunamadı veya 6 MB sınırını aşıyor"})
		return
	}
	src, err := live.SaveCustomM3UFile(payload.Name, payload.Content)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	cfg := live.GetExtraSourcesConfig()
	cfg.CustomSources = append(cfg.CustomSources, src)
	if err := live.SetExtraSourcesConfig(cfg); err != nil {
		live.DeleteCustomM3UFile(src.FileName)
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"source":  src,
		"config":  live.GetExtraSourcesConfig(),
		"stats":   stats,
		"presets": live.BuiltinExtraSources(),
	})
}

func (h *Handler) handleLiveExtraSourcesDelete(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik liste kimliği"})
		return
	}
	cfg, removed, err := live.RemoveCustomSourceByID(id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if !removed {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Liste bulunamadı"})
		return
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"config":  cfg,
		"stats":   stats,
		"presets": live.BuiltinExtraSources(),
	})
}

func (h *Handler) handleLiveHealth(w http.ResponseWriter, r *http.Request) {
	channels := live.GetChannels(r.Context())
	snap := live.GetStreamHealthSnapshot()
	channelHealth := live.BuildChannelHealthMap(channels)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"summary":        snap.Summary,
		"channel_health": channelHealth,
	})
}

func (h *Handler) handleLiveHealthCheck(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	summary := live.StartStreamHealthCheck(force)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": summary,
	})
}

func (h *Handler) handleLivePrefsList(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": live.GetChannelPrefsSummary(),
		"prefs":   live.GetChannelPrefs(),
	})
}

func (h *Handler) handleLivePrefUpdate(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik kanal kimliği"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var pref live.ChannelPref
	if err := json.NewDecoder(r.Body).Decode(&pref); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz kanal tercihi JSON verisi"})
		return
	}
	saved, err := live.UpdateChannelPref(id, pref)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"id":      id,
		"pref":    saved,
		"summary": live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLivePrefDelete(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Eksik kanal kimliği"})
		return
	}
	if err := live.DeleteChannelPref(id); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"summary": live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLivePrefsBulk(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var payload struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz istek"})
		return
	}
	act := strings.ToLower(strings.TrimSpace(payload.Action))
	if act != "hide_geo" && act != "hide_dead" && act != "unhide_all" && act != "reset_all" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Desteklenmeyen toplu işlem"})
		return
	}
	channels := live.GetChannels(r.Context())
	affected, err := live.ApplyBulkChannelPrefAction(channels, act)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "ok",
		"affected": affected,
		"summary":  live.GetChannelPrefsSummary(),
	})
}

func (h *Handler) handleLiveEPGStatus(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"epg":     live.GetEPGStatus(),
		"regions": live.BuiltinEPGRegions(),
	})
}

func (h *Handler) handleLiveEPGRefresh(w http.ResponseWriter, r *http.Request) {
	st := live.RefreshEPG(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"epg":    st,
	})
}

func (h *Handler) handleLiveSchedulerStatus(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"scheduler": live.GetSchedulerStatus(),
	})
}

func (h *Handler) backupDataDir() string {
	if h.cfg != nil && strings.TrimSpace(h.cfg.LibraryPath) != "" {
		return filepath.Dir(h.cfg.LibraryPath)
	}
	return ""
}

func (h *Handler) handleUIPrefsGet(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"prefs":  GetDefaultUIPrefs(),
	})
}

func (h *Handler) handleUIPrefsUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
	var body UIPrefs
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid ui prefs json"})
		return
	}
	saved := SetDefaultUIPrefs(body.Theme, body.Palette, body.Lang)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"prefs":  saved,
	})
}

func (h *Handler) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	bundle, err := live.ExportBackupBundle(h.backupDataDir())
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if r.URL.Query().Get("download") == "1" {
		fname := fmt.Sprintf("atlas-server-backup-%s.json", time.Now().UTC().Format("20060102"))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(bundle)
}

func (h *Handler) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 18*1024*1024)
	var bundle live.ServerBackupBundle
	if err := json.NewDecoder(r.Body).Decode(&bundle); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Geçersiz yedek JSON dosyası"})
		return
	}
	summary, err := live.ImportBackupBundle(h.backupDataDir(), bundle)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if summary.RadioStationsRestored {
		media.SetDataDir(h.backupDataDir())
		media.ReloadRadioState()
	}
	_, stats := live.ReloadChannels(r.Context())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"restored":  summary,
		"config":    live.GetExtraSourcesConfig(),
		"stats":     stats,
		"presets":   live.BuiltinExtraSources(),
		"scheduler": live.GetSchedulerStatus(),
		"prefs":     live.GetChannelPrefsSummary(),
	})
}

// HandleLiveM3U dynamically generates an IPTV M3U8 playlist (/live.m3u & /live.m3u8)
// backed by Anthology's Live TV catalog, Kool.ws pools, and Sports platform resolvers.
func (h *Handler) HandleLiveM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-canli-tv.m3u"`)
	} else {
		w.Header().Set("Content-Disposition", `inline; filename="atlas-canli-tv.m3u"`)
	}

	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Atlas Live TV"`)
			http.Error(w, "#EXTM3U\n#EXTINF:-1,Yetkisiz Erisim - Lutfen kullanici adi ve sifrenizi girin\n", http.StatusUnauthorized)
			return
		}
	}

	baseURL := h.clientBaseURL(r)
	q := r.URL.Query()
	filterGroup := strings.ToLower(strings.TrimSpace(q.Get("group")))
	filterQuery := strings.ToLower(strings.TrimSpace(q.Get("q")))
	preferredSource := strings.TrimSpace(q.Get("source"))

	channels := live.GetVisibleChannels(r.Context())
	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")

	for _, ch := range channels {
		groupLabel := ch.CleanGroup
		if ch.Favorite && ch.CustomGroup == "" {
			groupLabel = live.FavoriteGroupLabel
		}
		if filterGroup != "" && !strings.Contains(strings.ToLower(ch.Group+" "+ch.CleanGroup+" "+groupLabel), filterGroup) {
			continue
		}
		if filterQuery != "" && !strings.Contains(strings.ToLower(ch.Name+" "+ch.ID), filterQuery) {
			continue
		}
		cleanTitle := strings.ReplaceAll(ch.Name, ",", " ")
		streamURL := fmt.Sprintf("%s/live/stream?id=%s", baseURL, url.QueryEscape(ch.ID))
		if preferredSource != "" {
			streamURL += "&source=" + url.QueryEscape(preferredSource)
		}
		sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%s\" tvg-name=\"%s\" tvg-logo=\"%s\" group-title=\"%s\",%s\n%s\n",
			strings.TrimPrefix(ch.ID, "tv:"), cleanTitle, ch.Logo, groupLabel, cleanTitle, streamURL))
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}

// HandleLiveStream resolves and proxies a Live TV channel stream (/live/stream?id=...&source=...).
func (h *Handler) HandleLiveStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.WriteHeader(http.StatusOK)
		return
	}

	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("channel"))
	}
	if id == "" {
		http.Error(w, "missing id parameter", http.StatusBadRequest)
		return
	}
	source := strings.TrimSpace(q.Get("source"))

	res, err := h.getLiveManager().ResolveChannel(r.Context(), id, source)
	if err != nil || res == nil || res.Primary.URL == "" {
		msg := "no live stream sources resolved"
		if err != nil {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusBadGateway)
		return
	}

	if err := h.proxy.ServeLiveStreamResult(w, r, res); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}

// HandlePlaylistM3U dynamically generates an M3U8 playlist (/playlist.m3u & /playlist.m3u8)
// for VLC (Android, iOS, Desktop), IINA, PotPlayer, and IPTV players that lack a WebDAV browser.
func (h *Handler) HandlePlaylistM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-kutuphane.m3u"`)
	} else {
		w.Header().Set("Content-Disposition", `inline; filename="atlas-kutuphane.m3u"`)
	}

	// Determine client-reachable base URL
	baseURL := h.cfg.BaseURL
	reqHost := strings.TrimSpace(r.Host)
	if reqHost != "" {
		lowHost := strings.ToLower(reqHost)
		if strings.HasPrefix(lowHost, "127.0.0.1") || strings.HasPrefix(lowHost, "localhost") || strings.HasPrefix(lowHost, "[::1]") {
			lan := config.DetectLANAddresses(h.cfg.Port)
			if lan.PrimaryIP != "" && lan.PrimaryIP != "127.0.0.1" && (h.cfg.Host == "" || h.cfg.Host == "0.0.0.0" || h.cfg.Host == "::") {
				baseURL = lan.PrimaryURL
			} else {
				baseURL = "http://" + reqHost
			}
		} else {
			baseURL = "http://" + reqHost
		}
	}

	q := r.URL.Query()
	filterID := strings.TrimSpace(q.Get("id"))
	filterType := strings.ToLower(strings.TrimSpace(q.Get("type")))
	filterSeason, _ := strconv.Atoi(strings.TrimSpace(q.Get("season")))
	filterEpisode, _ := strconv.Atoi(strings.TrimSpace(q.Get("episode")))
	overrideProv := strings.TrimSpace(q.Get("provider"))
	overrideAudio := strings.TrimSpace(q.Get("audio"))
	if overrideAudio == "" {
		overrideAudio = "auto"
	}
	overrideQuality := strings.TrimSpace(q.Get("quality"))
	if overrideQuality == "" {
		overrideQuality = "auto"
	}

	var items []config.LibraryItem
	if h.cfg.MultiUser {
		u := auth.ExtractWebUser(r)
		if u == nil {
			w.Header().Set("WWW-Authenticate", `Basic realm="Atlas Playlist"`)
			http.Error(w, "#EXTM3U\n#EXTINF:-1,Yetkisiz Erisim - Lutfen kullanici adi ve sifrenizi girin\n", http.StatusUnauthorized)
			return
		}
		var err error
		items, err = auth.DB().GetUserLibrary(u.ID)
		if err != nil {
			items = []config.LibraryItem{}
		}
	} else {
		items = config.Library().All()
	}

	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")

	for _, it := range items {
		if filterID != "" && it.ID != filterID {
			continue
		}
		if filterType != "" && !strings.EqualFold(it.Type, filterType) {
			continue
		}

		prov := it.SelectedProvider
		if overrideProv != "" {
			prov = overrideProv
		}
		if prov == "" {
			prov = "auto"
		}

		displayTitle := it.Title
		if it.Year != "" {
			displayTitle = fmt.Sprintf("%s (%s)", it.Title, it.Year)
		}
		cleanTitle := strings.ReplaceAll(displayTitle, ",", " ")
		logo := it.PosterURL

		if it.Type == "movie" {
			subURL := fmt.Sprintf("%s/sub/resolve?type=movie&tmdb_id=%d&title=%s&year=%s&lang=tr&format=vtt",
				baseURL, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.Year))
			streamURL := fmt.Sprintf("%s/stream/resolve?type=movie&tmdb_id=%d&title=%s&year=%s&provider=%s&audio=%s&quality=%s",
				baseURL, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.Year), url.QueryEscape(prov), url.QueryEscape(overrideAudio), url.QueryEscape(overrideQuality))
			sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d\" tvg-logo=\"%s\" group-title=\"Filmler\",%s\n#EXTVLCOPT:sub-file=%s\n%s\n",
				it.TMDBID, logo, cleanTitle, subURL, streamURL))
			continue
		}

		// Series or Anime
		itemCopy := it
		seasons := itemCopy.Seasons
		if len(seasons) == 0 {
			providers.PrewarmLibraryItemMetadata(r.Context(), &itemCopy)
			seasons = itemCopy.Seasons
		}
		if len(seasons) == 0 {
			seasons = []config.LibrarySeason{{SeasonNumber: 1, EpisodeCount: 12}}
		}

		catGroup := "Diziler"
		if it.Type == "anime" {
			catGroup = "Animeler"
		}
		groupTitle := fmt.Sprintf("%s - %s", catGroup, cleanTitle)

		for _, s := range seasons {
			if s.SeasonNumber <= 0 {
				continue
			}
			if filterSeason > 0 && s.SeasonNumber != filterSeason {
				continue
			}
			epCount := s.EpisodeCount
			if epCount <= 0 {
				epCount = 12
			}
			for ep := 1; ep <= epCount; ep++ {
				if filterEpisode > 0 && ep != filterEpisode {
					continue
				}
				epLabel := fmt.Sprintf("%s - S%02dE%02d", cleanTitle, s.SeasonNumber, ep)
				subURL := fmt.Sprintf("%s/sub/resolve?type=%s&tmdb_id=%d&title=%s&year=%s&season=%d&episode=%d&lang=tr&format=vtt",
					baseURL, it.Type, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.Year), s.SeasonNumber, ep)
				streamURL := fmt.Sprintf("%s/stream/resolve?type=%s&tmdb_id=%d&title=%s&year=%s&season=%d&episode=%d&provider=%s&audio=%s&quality=%s",
					baseURL, it.Type, it.TMDBID, url.QueryEscape(it.Title), url.QueryEscape(it.Year), s.SeasonNumber, ep, url.QueryEscape(prov), url.QueryEscape(overrideAudio), url.QueryEscape(overrideQuality))
				sb.WriteString(fmt.Sprintf("#EXTINF:-1 tvg-id=\"%d_S%02dE%02d\" tvg-logo=\"%s\" group-title=\"%s\",%s\n#EXTVLCOPT:sub-file=%s\n%s\n",
					it.TMDBID, s.SeasonNumber, ep, logo, groupTitle, epLabel, subURL, streamURL))
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}

// ── Material 3 (Material You) Native Design Web App (Embedded HTML/CSS/JS) ─────

const material3HTML = `<!DOCTYPE html>
<html lang="tr">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">
  <meta name="theme-color" content="#0A101D">
  <title>Atlas Server</title>
  <link rel="icon" type="image/x-icon" href="/favicon.ico?v=atlas">
  <link rel="icon" type="image/png" href="/logo.png?v=atlas">
  <link rel="apple-touch-icon" href="/logo.png?v=atlas">
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Roboto:wght@400;500;700&display=swap" rel="stylesheet">
  <style>
    :root {
      /* Atlas — Soft Sunrise & Midnight Navy Tonal Palette */
      --md-sys-color-primary: #F59879;
      --md-sys-color-on-primary: #17120F;
      --md-sys-color-primary-container: #4A251B;
      --md-sys-color-on-primary-container: #FFD8CB;

      --md-sys-color-secondary: #7DD3FC;
      --md-sys-color-on-secondary: #082334;
      --md-sys-color-secondary-container: #352326;
      --md-sys-color-on-secondary-container: #FFD8CB;

      --md-sys-color-tertiary: #F8B477;
      --md-sys-color-on-tertiary: #2E1A06;
      --md-sys-color-tertiary-container: #4A3016;
      --md-sys-color-on-tertiary-container: #FFE0C2;

      --md-sys-color-error: #EF6B6B;
      --md-sys-color-on-error: #3D0A0A;
      --md-sys-color-error-container: #5C191B;
      --md-sys-color-on-error-container: #FFDAD6;

      --md-sys-color-background: #0A101D;
      --md-sys-color-on-background: #F8FAFC;
      --md-sys-color-surface: #0A101D;
      --md-sys-color-on-surface: #F8FAFC;
      --md-sys-color-surface-dim: #070C16;
      --md-sys-color-surface-bright: #2B3B55;
      --md-sys-color-surface-container-lowest: #070C16;
      --md-sys-color-surface-container-low: #0D1525;
      --md-sys-color-surface-container: #10192B;
      --md-sys-color-surface-container-high: #1A263B;
      --md-sys-color-surface-container-highest: #23324A;

      --md-sys-color-surface-variant: #1A263B;
      --md-sys-color-on-surface-variant: #9FB0C4;
      --md-sys-color-outline: #4A5E7A;
      --md-sys-color-outline-variant: #2B3B55;
      --md-sys-color-scrim: #000000;

      --md-sys-color-inverse-surface: #F8FAFC;
      --md-sys-color-inverse-on-surface: #10192B;
      --md-sys-color-inverse-primary: #B84D32;

      /* Atlas Semantic Tokens */
      --atlas-success: #34D399;
      --atlas-success-soft: #A7F3D0;
      --atlas-gold: #F8B477;
      --atlas-sky: #7DD3FC;

      /* Media Category Badges */
      --badge-movie-bg: rgba(29, 75, 122, 0.88);
      --badge-movie-fg: #DBEAFE;
      --badge-series-bg: rgba(78, 43, 97, 0.88);
      --badge-series-fg: #F3E8FF;
      --badge-anime-bg: rgba(110, 44, 39, 0.88);
      --badge-anime-fg: #FFE1D6;

      /* Shape tokens */
      --md-sys-shape-corner-none: 0px;
      --md-sys-shape-corner-extra-small: 4px;
      --md-sys-shape-corner-small: 8px;
      --md-sys-shape-corner-medium: 12px;
      --md-sys-shape-corner-large: 18px;
      --md-sys-shape-corner-extra-large: 28px;
      --md-sys-shape-corner-full: 9999px;

      /* Elevation Shadows */
      --md-sys-elevation-0: none;
      --md-sys-elevation-1: 0 1px 3px 1px rgba(0,0,0,0.35), 0 1px 2px 0 rgba(0,0,0,0.3);
      --md-sys-elevation-2: 0 2px 6px 2px rgba(0,0,0,0.4), 0 1px 2px 0 rgba(0,0,0,0.3);
      --md-sys-elevation-3: 0 4px 12px 3px rgba(0,0,0,0.45), 0 1px 3px 0 rgba(0,0,0,0.35);
      --md-sys-elevation-4: 0 6px 16px 4px rgba(0,0,0,0.5), 0 2px 4px 0 rgba(0,0,0,0.4);

      /* Motion tokens */
      --md-sys-motion-easing-emphasized: cubic-bezier(0.2, 0, 0, 1);
      --md-sys-motion-easing-emphasized-decelerate: cubic-bezier(0.05, 0.7, 0.1, 1);
      --md-sys-motion-easing-emphasized-accelerate: cubic-bezier(0.3, 0, 0.8, 0.15);
      --md-sys-motion-duration-short: 150ms;
      --md-sys-motion-duration-medium: 300ms;
      --md-sys-motion-duration-long: 500ms;

      --font-family: Roboto, -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif;
    }

    * {
      box-sizing: border-box;
      margin: 0;
      padding: 0;
      -webkit-font-smoothing: antialiased;
      -moz-osx-font-smoothing: grayscale;
    }

    body {
      font-family: var(--font-family);
      background-color: var(--md-sys-color-background);
      background-image: radial-gradient(ellipse 65% 40% at 50% -10%, rgba(245, 152, 121, 0.08), transparent 70%);
      color: var(--md-sys-color-on-background);
      min-height: 100vh;
      overflow-x: hidden;
      display: flex;
    }

    /* Common M3 Icon styling */
    .m3-icon {
      width: 22px;
      height: 22px;
      fill: currentColor;
      flex-shrink: 0;
      display: inline-block;
      vertical-align: middle;
      transition: transform var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
    }

    /* M3 Ripple Wave Animation */
    .m3-ripple-container {
      position: relative;
      overflow: hidden;
      user-select: none;
    }

    .m3-ripple-wave {
      position: absolute;
      border-radius: 50%;
      background-color: currentColor;
      opacity: 0.18;
      pointer-events: none;
      transform: scale(0);
      animation: m3-ripple-anim 550ms var(--md-sys-motion-easing-emphasized-decelerate) forwards;
    }

    @keyframes m3-ripple-anim {
      to {
        transform: scale(2.6);
        opacity: 0;
      }
    }

    /* App Root Layout */
    .m3-app-root {
      display: flex;
      width: 100%;
      min-height: 100vh;
      position: relative;
    }

    /* Desktop Navigation Rail (>= 840px) */
    .m3-nav-rail {
      width: 88px;
      height: 100vh;
      position: fixed;
      top: 0;
      left: 0;
      background-color: var(--md-sys-color-surface-container-low);
      border-right: 1px solid var(--md-sys-color-outline-variant);
      display: flex;
      flex-direction: column;
      align-items: center;
      padding: 20px 0;
      z-index: 90;
      gap: 20px;
    }

    .m3-rail-brand {
      display: flex;
      align-items: center;
      justify-content: center;
      width: 52px;
      height: 52px;
      border-radius: 50%;
      background: linear-gradient(145deg, var(--md-sys-color-surface-container), var(--md-sys-color-surface-container-high));
      border: 1px solid rgba(245, 152, 121, 0.32);
      box-shadow: var(--md-sys-elevation-1);
      margin-bottom: 8px;
      overflow: hidden;
    }

    .m3-brand-logo {
      width: 44px;
      height: 44px;
      border-radius: 50%;
      object-fit: cover;
      filter: drop-shadow(0 2px 8px rgba(245, 152, 121, 0.35));
    }

    .m3-rail-nav {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 16px;
      flex: 1;
      width: 100%;
    }

    .m3-rail-item {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 6px;
      background: none;
      border: none;
      cursor: pointer;
      color: var(--md-sys-color-on-surface-variant);
      width: 100%;
      padding: 4px 0;
      transition: color var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
      font-family: inherit;
    }

    .m3-rail-indicator {
      width: 56px;
      height: 32px;
      border-radius: var(--md-sys-shape-corner-full);
      display: flex;
      align-items: center;
      justify-content: center;
      position: relative;
      transition: all var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-rail-item:hover .m3-rail-indicator {
      background-color: rgba(255, 255, 255, 0.06);
      color: var(--md-sys-color-on-surface);
    }

    .m3-rail-item.active {
      color: var(--md-sys-color-on-surface);
    }

    .m3-rail-item.active .m3-rail-indicator {
      background-color: var(--md-sys-color-secondary-container);
      color: var(--md-sys-color-on-secondary-container);
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-rail-label {
      font-size: 11px;
      font-weight: 500;
      letter-spacing: 0.1px;
    }

    .m3-rail-badge {
      position: absolute;
      top: -3px;
      right: 6px;
      background-color: var(--md-sys-color-error);
      color: var(--md-sys-color-on-error);
      font-size: 10px;
      font-weight: 700;
      min-width: 18px;
      height: 18px;
      line-height: 18px;
      border-radius: 9px;
      text-align: center;
      padding: 0 4px;
    }

    .m3-rail-footer {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 12px;
      width: 100%;
    }

    /* Main Shell */
    .m3-main-shell {
      flex: 1;
      margin-left: 88px;
      display: flex;
      flex-direction: column;
      min-height: 100vh;
      position: relative;
      background-color: var(--md-sys-color-background);
    }

    /* Top App Bar */
    .m3-top-app-bar {
      height: 64px;
      position: sticky;
      top: 0;
      z-index: 80;
      background-color: rgba(10, 16, 29, 0.86);
      backdrop-filter: blur(20px);
      -webkit-backdrop-filter: blur(20px);
      border-bottom: 1px solid var(--md-sys-color-outline-variant);
      padding: 0 32px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 16px;
    }

    .m3-top-brand {
      display: flex;
      align-items: center;
      gap: 12px;
    }

    .m3-mobile-logo {
      display: none;
      width: 34px;
      height: 34px;
      border-radius: 50%;
      object-fit: cover;
      border: 1px solid rgba(245, 152, 121, 0.32);
    }

    .m3-top-title {
      font-size: 19px;
      font-weight: 700;
      letter-spacing: -0.3px;
      color: var(--md-sys-color-on-surface);
    }

    .m3-status-chip {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 4px 12px;
      background-color: rgba(52, 211, 153, 0.12);
      border: 1px solid rgba(52, 211, 153, 0.32);
      border-radius: var(--md-sys-shape-corner-full);
      font-size: 11px;
      font-weight: 600;
      color: var(--atlas-success-soft);
    }

    .m3-status-dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background-color: var(--atlas-success);
      box-shadow: 0 0 8px var(--atlas-success);
      animation: m3-pulse 2s infinite ease-in-out;
    }

    @keyframes m3-pulse {
      0%, 100% { transform: scale(1); opacity: 1; }
      50% { transform: scale(0.85); opacity: 0.5; }
    }

    .m3-top-actions {
      display: flex;
      align-items: center;
      gap: 10px;
    }

    /* M3 Pill Buttons */
    .m3-pill-btn {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      height: 40px;
      padding: 0 18px;
      border-radius: var(--md-sys-shape-corner-full);
      font-family: inherit;
      font-size: 13px;
      font-weight: 500;
      cursor: pointer;
      border: 1px solid var(--md-sys-color-outline-variant);
      background-color: var(--md-sys-color-surface-container);
      color: var(--md-sys-color-on-surface);
      transition: all var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
    }

    .m3-pill-btn:hover {
      background-color: var(--md-sys-color-surface-container-high);
      border-color: var(--md-sys-color-outline);
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-pill-btn.primary {
      background-color: var(--md-sys-color-primary);
      color: var(--md-sys-color-on-primary);
      border-color: transparent;
      font-weight: 600;
    }

    .m3-pill-btn.primary:hover {
      background-color: #F9B097;
      box-shadow: var(--md-sys-elevation-2);
    }

    .m3-pill-btn.vlc {
      background-color: var(--md-sys-color-tertiary-container);
      color: var(--md-sys-color-on-tertiary-container);
      border-color: rgba(248, 180, 119, 0.32);
      font-weight: 600;
    }

    .m3-pill-btn.vlc:hover {
      background-color: #5F3E1D;
      box-shadow: var(--md-sys-elevation-2);
    }

    .m3-icon-btn {
      width: 44px;
      height: 44px;
      border-radius: 50%;
      border: none;
      background: none;
      color: var(--md-sys-color-on-surface-variant);
      display: inline-flex;
      align-items: center;
      justify-content: center;
      cursor: pointer;
      transition: background-color var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized), color var(--md-sys-motion-duration-short);
    }

    .m3-icon-btn:hover {
      background-color: rgba(255, 255, 255, 0.08);
      color: var(--md-sys-color-on-surface);
    }

    /* Content Area */
    .m3-content-area {
      flex: 1;
      width: 100%;
      max-width: 1400px;
      margin: 0 auto;
      padding: 32px 32px 80px;
    }

    /* Tab Transition Container */
    .m3-tab-pane {
      display: none;
      opacity: 0;
      transform: translateY(8px);
      transition: opacity var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized),
                  transform var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-tab-pane.active {
      display: block;
      opacity: 1;
      transform: translateY(0);
    }

    /* M3 Floating Search Bar */
    .m3-search-anchor {
      max-width: 720px;
      margin: 12px auto 28px;
      position: relative;
    }

    .m3-search-bar {
      display: flex;
      align-items: center;
      height: 56px;
      border-radius: var(--md-sys-shape-corner-full);
      background-color: var(--md-sys-color-surface-container-high);
      border: 1px solid var(--md-sys-color-outline-variant);
      box-shadow: var(--md-sys-elevation-2);
      padding: 0 16px 0 20px;
      gap: 14px;
      transition: all var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-search-bar:focus-within {
      background-color: var(--md-sys-color-surface-container-highest);
      border-color: var(--md-sys-color-primary);
      box-shadow: var(--md-sys-elevation-3);
    }

    .m3-search-input {
      flex: 1;
      height: 100%;
      background: none;
      border: none;
      outline: none;
      color: var(--md-sys-color-on-surface);
      font-family: inherit;
      font-size: 16px;
    }

    .m3-search-input::placeholder {
      color: var(--md-sys-color-on-surface-variant);
    }

    .m3-search-clear {
      display: none;
      width: 32px;
      height: 32px;
      border-radius: 50%;
      border: none;
      background: none;
      color: var(--md-sys-color-on-surface-variant);
      align-items: center;
      justify-content: center;
      cursor: pointer;
    }

    .m3-search-clear:hover {
      background-color: rgba(255, 255, 255, 0.1);
      color: var(--md-sys-color-on-surface);
    }

    .m3-search-shortcut {
      font-size: 11px;
      font-weight: 600;
      color: var(--md-sys-color-on-surface-variant);
      background-color: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-small);
      padding: 3px 8px;
      user-select: none;
    }

    /* M3 Filter Chips Row */
    .m3-chips-row {
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 10px;
      margin-top: 14px;
      flex-wrap: wrap;
    }

    .m3-filter-chip {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      height: 36px;
      padding: 0 16px;
      border-radius: var(--md-sys-shape-corner-small);
      background-color: var(--md-sys-color-surface-container-low);
      border: 1px solid var(--md-sys-color-outline-variant);
      color: var(--md-sys-color-on-surface-variant);
      font-family: inherit;
      font-size: 13px;
      font-weight: 500;
      cursor: pointer;
      transition: all var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
    }

    .m3-filter-chip:hover {
      background-color: var(--md-sys-color-surface-container-high);
      color: var(--md-sys-color-on-surface);
    }

    .m3-filter-chip.active {
      background-color: var(--md-sys-color-secondary-container);
      color: var(--md-sys-color-on-secondary-container);
      border-color: transparent;
      font-weight: 600;
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-chip-check {
      display: none;
      width: 16px;
      height: 16px;
    }

    .m3-filter-chip.active .m3-chip-check {
      display: inline-block;
    }

    /* Section Headers */
    .m3-section-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-top: 24px;
      margin-bottom: 20px;
    }

    .m3-section-title {
      font-size: 22px;
      font-weight: 700;
      letter-spacing: -0.4px;
      color: var(--md-sys-color-on-surface);
    }

    .m3-section-subtitle {
      font-size: 13px;
      color: var(--md-sys-color-on-surface-variant);
    }

    /* M3 Banner Card (Library VLC info) */
    .m3-banner-card {
      background-color: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-large);
      padding: 20px 24px;
      margin-bottom: 28px;
      display: flex;
      flex-direction: column;
      gap: 16px;
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-banner-header {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: 16px;
      flex-wrap: wrap;
    }

    .m3-banner-title {
      font-size: 15px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .m3-banner-desc {
      font-size: 13px;
      color: var(--md-sys-color-on-surface-variant);
      margin-top: 4px;
      line-height: 1.5;
    }

    .m3-banner-actions {
      display: flex;
      gap: 10px;
      flex-wrap: wrap;
    }

    /* Media Grid & Cards */
    .m3-media-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
      gap: 22px;
    }

    .m3-media-card {
      background-color: var(--md-sys-color-surface-container-low);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-large);
      overflow: hidden;
      display: flex;
      flex-direction: column;
      position: relative;
      box-shadow: var(--md-sys-elevation-1);
      transition: transform var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized),
                  box-shadow var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized),
                  border-color var(--md-sys-motion-duration-short);
    }

    .m3-media-card:hover {
      transform: translateY(-4px);
      box-shadow: var(--md-sys-elevation-3);
      border-color: var(--md-sys-color-outline);
    }

    .m3-poster-box {
      width: 100%;
      height: 295px;
      background-color: var(--md-sys-color-surface-container-highest);
      position: relative;
      overflow: hidden;
    }

    .m3-poster-img {
      width: 100%;
      height: 100%;
      object-fit: cover;
      transition: transform var(--md-sys-motion-duration-long) var(--md-sys-motion-easing-emphasized);
    }

    .m3-media-card:hover .m3-poster-img {
      transform: scale(1.04);
    }

    .m3-poster-scrim {
      position: absolute;
      bottom: 0;
      left: 0;
      right: 0;
      height: 80px;
      background: linear-gradient(to top, rgba(10, 16, 29, 0.96), transparent);
      pointer-events: none;
    }

    .m3-badge-type {
      position: absolute;
      top: 10px;
      left: 10px;
      padding: 4px 10px;
      border-radius: var(--md-sys-shape-corner-small);
      font-size: 10.5px;
      font-weight: 700;
      letter-spacing: 0.5px;
      text-transform: uppercase;
      backdrop-filter: blur(10px);
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-badge-movie { background-color: var(--badge-movie-bg); color: var(--badge-movie-fg); }
    .m3-badge-series { background-color: var(--badge-series-bg); color: var(--badge-series-fg); }
    .m3-badge-anime { background-color: var(--badge-anime-bg); color: var(--badge-anime-fg); }

    .m3-rating-badge {
      position: absolute;
      top: 10px;
      right: 10px;
      background-color: rgba(0, 0, 0, 0.75);
      border: 1px solid rgba(255, 255, 255, 0.15);
      backdrop-filter: blur(10px);
      padding: 3px 8px;
      border-radius: var(--md-sys-shape-corner-small);
      font-size: 11px;
      font-weight: 600;
      color: var(--atlas-gold);
      display: flex;
      align-items: center;
      gap: 4px;
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-card-body {
      padding: 16px;
      display: flex;
      flex-direction: column;
      flex: 1;
      justify-content: space-between;
      gap: 10px;
    }

    .m3-card-title {
      font-size: 14.5px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      line-height: 1.3;
    }

    .m3-card-meta {
      font-size: 12px;
      color: var(--md-sys-color-on-surface-variant);
      display: flex;
      align-items: center;
      gap: 6px;
    }

    .m3-card-select {
      width: 100%;
      height: 38px;
      background-color: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-small);
      color: var(--md-sys-color-on-surface);
      font-family: inherit;
      font-size: 12px;
      padding: 0 10px;
      outline: none;
      cursor: pointer;
    }

    .m3-card-select:focus {
      border-color: var(--md-sys-color-primary);
    }

    .m3-card-btn {
      width: 100%;
      height: 38px;
      border-radius: var(--md-sys-shape-corner-full);
      font-family: inherit;
      font-size: 12.5px;
      font-weight: 600;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 8px;
      border: 1px solid var(--md-sys-color-outline-variant);
      background-color: var(--md-sys-color-surface-container-high);
      color: var(--md-sys-color-on-surface);
      transition: all var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
    }

    .m3-card-btn:hover {
      background-color: var(--md-sys-color-surface-container-highest);
      border-color: var(--md-sys-color-outline);
    }

    .m3-card-btn.add-btn {
      background-color: var(--md-sys-color-primary-container);
      color: var(--md-sys-color-on-primary-container);
      border-color: transparent;
    }

    .m3-card-btn.add-btn:hover {
      background-color: #613124;
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-card-btn.added {
      background-color: rgba(52, 211, 153, 0.14);
      border-color: rgba(52, 211, 153, 0.35);
      color: var(--atlas-success);
      cursor: default;
    }

    .m3-card-btn.vlc {
      background-color: var(--md-sys-color-tertiary-container);
      color: var(--md-sys-color-on-tertiary-container);
      border-color: transparent;
    }

    .m3-card-btn.vlc:hover {
      background-color: #5F3E1D;
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-card-btn.danger {
      background: none;
      border-color: transparent;
      color: var(--md-sys-color-error);
    }

    .m3-card-btn.danger:hover {
      background-color: rgba(239, 107, 107, 0.12);
    }

    /* Providers Grid & Cards */
    .m3-providers-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
      gap: 16px;
    }

    .m3-provider-card {
      background-color: var(--md-sys-color-surface-container-low);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-large);
      padding: 16px;
      display: flex;
      align-items: center;
      gap: 14px;
      box-shadow: var(--md-sys-elevation-1);
      transition: all var(--md-sys-motion-duration-short) var(--md-sys-motion-easing-emphasized);
    }

    .m3-provider-card:hover {
      background-color: var(--md-sys-color-surface-container);
      border-color: var(--md-sys-color-outline);
      box-shadow: var(--md-sys-elevation-2);
      transform: translateY(-2px);
    }

    .m3-provider-logo-box {
      width: 44px;
      height: 44px;
      border-radius: var(--md-sys-shape-corner-medium);
      background-color: var(--md-sys-color-surface-container-high);
      display: flex;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
      overflow: hidden;
      border: 1px solid var(--md-sys-color-outline-variant);
    }

    .m3-provider-logo-img {
      width: 28px;
      height: 28px;
      object-fit: contain;
    }

    .m3-provider-info {
      flex: 1;
      overflow: hidden;
    }

    .m3-provider-name {
      font-size: 14px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .m3-provider-meta {
      font-size: 11.5px;
      color: var(--md-sys-color-on-surface-variant);
      display: flex;
      align-items: center;
      gap: 6px;
      margin-top: 3px;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .m3-provider-cat-tag {
      padding: 1px 6px;
      border-radius: var(--md-sys-shape-corner-extra-small);
      background-color: var(--md-sys-color-surface-container-highest);
      color: var(--md-sys-color-primary);
      font-size: 10px;
      font-weight: 600;
    }

    /* M3 Adaptive Modals & Bottom Sheets */
    .m3-scrim {
      position: fixed;
      top: 0;
      left: 0;
      right: 0;
      bottom: 0;
      background-color: rgba(0, 0, 0, 0.72);
      backdrop-filter: blur(8px);
      -webkit-backdrop-filter: blur(8px);
      z-index: 1000;
      display: flex;
      align-items: center;
      justify-content: center;
      opacity: 0;
      pointer-events: none;
      transition: opacity var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
      padding: 16px;
    }

    .m3-scrim.open {
      opacity: 1;
      pointer-events: auto;
    }

    .m3-dialog {
      background-color: var(--md-sys-color-surface-container-high);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-extra-large);
      box-shadow: var(--md-sys-elevation-4);
      width: 100%;
      max-width: 660px;
      max-height: 88vh;
      overflow-y: auto;
      display: flex;
      flex-direction: column;
      transform: scale(0.92);
      transition: transform var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-scrim.open .m3-dialog {
      transform: scale(1);
    }

    .m3-sheet-handle {
      display: none;
      width: 36px;
      height: 4px;
      border-radius: 2px;
      background-color: var(--md-sys-color-outline-variant);
      margin: 12px auto 4px auto;
    }

    .m3-dialog-header {
      padding: 24px 24px 16px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      border-bottom: 1px solid var(--md-sys-color-outline-variant);
    }

    .m3-dialog-title {
      font-size: 20px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      display: flex;
      align-items: center;
      gap: 10px;
    }

    .m3-dialog-body {
      padding: 24px;
      display: flex;
      flex-direction: column;
      gap: 16px;
      overflow-y: auto;
    }

    .m3-source-row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 14px 16px;
      border-radius: var(--md-sys-shape-corner-medium);
      background-color: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      gap: 12px;
      flex-wrap: wrap;
    }

    .m3-source-row-info {
      flex: 1;
      min-width: 200px;
    }

    .m3-source-row-name {
      font-size: 13.5px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .m3-source-row-sub {
      font-size: 11.5px;
      color: var(--md-sys-color-on-surface-variant);
      margin-top: 2px;
    }

    .m3-source-row-actions {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
    }

    /* M3 Outlined Text Field */
    .m3-text-field {
      display: flex;
      flex-direction: column;
      gap: 6px;
    }

    .m3-text-field-label {
      font-size: 12px;
      font-weight: 500;
      color: var(--md-sys-color-primary);
    }

    .m3-text-field-input {
      width: 100%;
      height: 48px;
      padding: 0 16px;
      border-radius: var(--md-sys-shape-corner-small);
      background-color: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline);
      color: var(--md-sys-color-on-surface);
      font-family: inherit;
      font-size: 14px;
      outline: none;
      transition: border-color var(--md-sys-motion-duration-short);
    }

    .m3-text-field-input:focus {
      border-color: var(--md-sys-color-primary);
      border-width: 2px;
    }

    /* M3 Code Snippet Container */
    .m3-code-snippet {
      background-color: var(--md-sys-color-surface-container-lowest);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-medium);
      padding: 14px 16px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 12.5px;
      color: #93C5FD;
      word-break: break-all;
    }

    /* M3 Snackbar (Toast) */
    .m3-snackbar {
      position: fixed;
      bottom: 28px;
      left: 50%;
      transform: translateX(-50%) translateY(40px);
      background-color: var(--md-sys-color-inverse-surface);
      color: var(--md-sys-color-inverse-on-surface);
      padding: 14px 22px;
      border-radius: var(--md-sys-shape-corner-extra-small);
      font-size: 13.5px;
      font-weight: 500;
      box-shadow: var(--md-sys-elevation-3);
      display: flex;
      align-items: center;
      gap: 12px;
      z-index: 2000;
      opacity: 0;
      pointer-events: none;
      transition: all var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-snackbar.show {
      transform: translateX(-50%) translateY(0);
      opacity: 1;
      pointer-events: auto;
    }

    /* Mobile Bottom Navigation Bar (< 840px) */
    .m3-bottom-nav {
      display: none;
      position: fixed;
      bottom: 0;
      left: 0;
      right: 0;
      height: 76px;
      background-color: var(--md-sys-color-surface-container);
      border-top: 1px solid var(--md-sys-color-outline-variant);
      z-index: 95;
      padding-bottom: env(safe-area-inset-bottom, 0px);
      align-items: center;
      justify-content: space-around;
    }

    .m3-bottom-item {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      flex: 1;
      height: 100%;
      background: none;
      border: none;
      color: var(--md-sys-color-on-surface-variant);
      cursor: pointer;
      gap: 4px;
      padding: 8px 0;
      transition: color var(--md-sys-motion-duration-short);
      font-family: inherit;
    }

    .m3-bottom-indicator {
      width: 64px;
      height: 32px;
      border-radius: var(--md-sys-shape-corner-full);
      display: flex;
      align-items: center;
      justify-content: center;
      position: relative;
      transition: all var(--md-sys-motion-duration-medium) var(--md-sys-motion-easing-emphasized);
    }

    .m3-bottom-item.active {
      color: var(--md-sys-color-on-surface);
    }

    .m3-bottom-item.active .m3-bottom-indicator {
      background-color: var(--md-sys-color-secondary-container);
      color: var(--md-sys-color-on-secondary-container);
      box-shadow: var(--md-sys-elevation-1);
    }

    .m3-bottom-label {
      font-size: 11.5px;
      font-weight: 500;
    }

    .m3-bottom-badge {
      position: absolute;
      top: -2px;
      right: 12px;
      background-color: var(--md-sys-color-error);
      color: var(--md-sys-color-on-error);
      font-size: 10px;
      font-weight: 700;
      min-width: 18px;
      height: 18px;
      line-height: 18px;
      border-radius: 9px;
      text-align: center;
      padding: 0 4px;
    }

    /* Empty States */
    .m3-empty-state {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 60px 20px;
      text-align: center;
      color: var(--md-sys-color-on-surface-variant);
      gap: 12px;
    }

    .m3-empty-icon {
      width: 56px;
      height: 56px;
      color: var(--md-sys-color-outline);
    }

    /* Responsive Rules */
    @media (max-width: 839px) {
      .m3-nav-rail {
        display: none;
      }
      .m3-main-shell {
        margin-left: 0;
        padding-bottom: 84px;
      }
      .m3-bottom-nav {
        display: flex;
      }
      .m3-mobile-logo {
        display: block;
      }
      .m3-top-app-bar {
        padding: 0 16px;
      }
      .m3-content-area {
        padding: 20px 16px 88px;
      }
      .m3-media-grid {
        grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
        gap: 14px;
      }
      .m3-poster-box {
        height: 230px;
      }
      .m3-search-shortcut {
        display: none;
      }
      .m3-snackbar {
        bottom: 96px;
      }

      /* M3 Modal Bottom Sheet in Mobile */
      .m3-scrim {
        align-items: flex-end;
        padding: 0;
      }
      .m3-dialog {
        border-radius: 28px 28px 0 0;
        max-height: 85vh;
        transform: translateY(100%);
        border-bottom: none;
      }
      .m3-scrim.open .m3-dialog {
        transform: translateY(0);
      }
      .m3-sheet-handle {
        display: block;
      }
    }

    /* Live TV Styles */
    .m3-live-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
      gap: 16px;
    }
    .m3-live-card {
      background-color: var(--md-sys-color-surface-container-low);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: var(--md-sys-shape-corner-large);
      padding: 16px;
      display: flex;
      flex-direction: column;
      gap: 12px;
      box-shadow: var(--md-sys-elevation-1);
      transition: transform var(--md-sys-motion-duration-short), border-color var(--md-sys-motion-duration-short), box-shadow var(--md-sys-motion-duration-short);
    }
    .m3-live-card:hover {
      transform: translateY(-2px);
      border-color: var(--md-sys-color-primary);
      box-shadow: var(--md-sys-elevation-2);
    }
    .m3-live-head {
      display: flex;
      align-items: center;
      gap: 12px;
    }
    .m3-live-logo {
      width: 52px;
      height: 52px;
      border-radius: 14px;
      background-color: var(--md-sys-color-surface-container-highest);
      border: 1px solid var(--md-sys-color-outline-variant);
      object-fit: contain;
      padding: 6px;
      flex-shrink: 0;
    }
    .m3-live-meta {
      min-width: 0;
      flex: 1;
    }
    .m3-live-name {
      font-size: 14.5px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .m3-live-group {
      font-size: 11.5px;
      color: var(--md-sys-color-on-surface-variant);
      margin-top: 2px;
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .m3-live-actions {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
    }
    .m3-live-player-video {
      width: 100%;
      max-height: 60vh;
      background: #000;
      border-radius: 14px;
      outline: none;
    }

    /* Atlas Extra Sources & Stream Health */
    .atlas-summary-bar {
      margin-top: 12px;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px;
      font-size: 12px;
    }
    .atlas-tag {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      padding: 3px 10px;
      border-radius: 9999px;
      font-size: 11px;
      font-weight: 600;
      background: var(--md-sys-color-surface-container-high);
      border: 1px solid var(--md-sys-color-outline-variant);
      color: var(--md-sys-color-on-surface-variant);
    }
    .atlas-tag.ok {
      background: rgba(52, 211, 153, 0.12);
      border-color: rgba(52, 211, 153, 0.35);
      color: var(--atlas-success-soft);
    }
    .atlas-tag.geo {
      background: rgba(248, 180, 119, 0.14);
      border-color: rgba(248, 180, 119, 0.38);
      color: var(--atlas-gold);
    }
    .atlas-tag.dead {
      background: rgba(239, 107, 107, 0.14);
      border-color: rgba(239, 107, 107, 0.38);
      color: var(--md-sys-color-error);
    }
    .atlas-tag.accent {
      background: rgba(245, 152, 121, 0.14);
      border-color: rgba(245, 152, 121, 0.36);
      color: var(--md-sys-color-primary);
    }
    .atlas-kpi-grid {
      display: grid;
      grid-template-columns: repeat(3, 1fr);
      gap: 10px;
      margin-bottom: 14px;
    }
    .atlas-kpi {
      background: var(--md-sys-color-surface-container-high);
      border: 1px solid var(--md-sys-color-outline-variant);
      border-radius: 14px;
      padding: 12px 8px;
      text-align: center;
    }
    .atlas-kpi-val {
      font-size: 20px;
      font-weight: 700;
      color: var(--md-sys-color-on-surface);
    }
    .atlas-kpi-lbl {
      font-size: 11px;
      color: var(--md-sys-color-on-surface-variant);
      margin-top: 2px;
    }
    .atlas-src-section {
      font-size: 12px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.6px;
      color: var(--md-sys-color-primary);
      margin: 16px 0 8px;
    }
    .atlas-src-row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      padding: 11px 14px;
      border-radius: 12px;
      background: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      margin-bottom: 8px;
    }
    .atlas-src-meta {
      min-width: 0;
      flex: 1;
    }
    .atlas-src-name {
      font-size: 13.5px;
      font-weight: 600;
      color: var(--md-sys-color-on-surface);
    }
    .atlas-src-sub {
      font-size: 11.5px;
      color: var(--md-sys-color-on-surface-variant);
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      margin-top: 2px;
    }
    .atlas-switch {
      position: relative;
      display: inline-block;
      width: 42px;
      height: 24px;
      flex-shrink: 0;
    }
    .atlas-switch input {
      opacity: 0;
      width: 0;
      height: 0;
    }
    .atlas-slider {
      position: absolute;
      cursor: pointer;
      inset: 0;
      background: var(--md-sys-color-surface-container-highest);
      border: 1px solid var(--md-sys-color-outline);
      border-radius: 9999px;
      transition: 0.2s;
    }
    .atlas-slider:before {
      content: "";
      position: absolute;
      height: 16px;
      width: 16px;
      left: 3px;
      top: 3px;
      background: var(--md-sys-color-on-surface-variant);
      border-radius: 50%;
      transition: 0.2s;
    }
    .atlas-switch input:checked + .atlas-slider {
      background: var(--md-sys-color-primary);
      border-color: var(--md-sys-color-primary);
    }
    .atlas-switch input:checked + .atlas-slider:before {
      transform: translateX(18px);
      background: var(--md-sys-color-on-primary);
    }
    .atlas-health-dot {
      display: inline-block;
      width: 7px;
      height: 7px;
      border-radius: 50%;
      flex-shrink: 0;
    }
    .atlas-health-dot.ok { background: var(--atlas-success); box-shadow: 0 0 6px var(--atlas-success); }
    .atlas-health-dot.geo { background: var(--atlas-gold); }
    .atlas-health-dot.dead { background: var(--md-sys-color-error); }

    /* Tier 3: Light theme & accent palette sync with Android Theme.kt */
    html[data-theme="light"] {
      --md-sys-color-primary: #B84D32;
      --md-sys-color-on-primary: #FFFFFF;
      --md-sys-color-primary-container: #FDE4DC;
      --md-sys-color-on-primary-container: #5C2012;
      --md-sys-color-secondary: #1D6B96;
      --md-sys-color-on-secondary: #FFFFFF;
      --md-sys-color-secondary-container: #E7EDF5;
      --md-sys-color-on-secondary-container: #131E2E;
      --md-sys-color-tertiary: #A15D00;
      --md-sys-color-on-tertiary: #FFFFFF;
      --md-sys-color-tertiary-container: #FDEBD2;
      --md-sys-color-on-tertiary-container: #542F00;
      --md-sys-color-error: #C22D25;
      --md-sys-color-on-error: #FFFFFF;
      --md-sys-color-error-container: #FDE2E1;
      --md-sys-color-on-error-container: #63110D;
      --md-sys-color-background: #F3F6FA;
      --md-sys-color-on-background: #131E2E;
      --md-sys-color-surface: #F3F6FA;
      --md-sys-color-on-surface: #131E2E;
      --md-sys-color-surface-dim: #E7EDF5;
      --md-sys-color-surface-bright: #FFFFFF;
      --md-sys-color-surface-container-lowest: #FFFFFF;
      --md-sys-color-surface-container-low: #F8FAFC;
      --md-sys-color-surface-container: #FFFFFF;
      --md-sys-color-surface-container-high: #E7EDF5;
      --md-sys-color-surface-container-highest: #DCE4EF;
      --md-sys-color-surface-variant: #E7EDF5;
      --md-sys-color-on-surface-variant: #526275;
      --md-sys-color-outline: #98A6B8;
      --md-sys-color-outline-variant: #CFD8E4;
      --md-sys-color-inverse-surface: #131E2E;
      --md-sys-color-inverse-on-surface: #F8FAFC;
      --md-sys-color-inverse-primary: #F59879;
      --atlas-success: #147A4B;
      --atlas-success-soft: #0F5B38;
      --atlas-gold: #A15D00;
      --atlas-sky: #1D6B96;
      --md-sys-elevation-1: 0 1px 3px rgba(19,30,46,0.08), 0 1px 2px rgba(19,30,46,0.05);
      --md-sys-elevation-2: 0 2px 8px rgba(19,30,46,0.10), 0 1px 2px rgba(19,30,46,0.06);
      --md-sys-elevation-3: 0 6px 18px rgba(19,30,46,0.12), 0 2px 6px rgba(19,30,46,0.06);
      --md-sys-elevation-4: 0 10px 24px rgba(19,30,46,0.15), 0 2px 8px rgba(19,30,46,0.08);
    }
    html[data-accent="ocean"] {
      --md-sys-color-primary: #73B7FF;
      --md-sys-color-on-primary: #071A2F;
      --md-sys-color-primary-container: #133457;
      --md-sys-color-on-primary-container: #D3E8FF;
      --md-sys-color-secondary-container: #172E4A;
      --md-sys-color-on-secondary-container: #D3E8FF;
    }
    html[data-theme="light"][data-accent="ocean"] {
      --md-sys-color-primary: #1769AA;
      --md-sys-color-on-primary: #FFFFFF;
      --md-sys-color-primary-container: #D8ECFF;
      --md-sys-color-on-primary-container: #0B3559;
    }
    html[data-accent="forest"] {
      --md-sys-color-primary: #72D6A0;
      --md-sys-color-on-primary: #072215;
      --md-sys-color-primary-container: #123D28;
      --md-sys-color-on-primary-container: #D0F6E1;
      --md-sys-color-secondary-container: #153526;
      --md-sys-color-on-secondary-container: #D0F6E1;
    }
    html[data-theme="light"][data-accent="forest"] {
      --md-sys-color-primary: #18764A;
      --md-sys-color-on-primary: #FFFFFF;
      --md-sys-color-primary-container: #D4F5E4;
      --md-sys-color-on-primary-container: #0A3E25;
    }
    html[data-accent="violet"] {
      --md-sys-color-primary: #C2A0FF;
      --md-sys-color-on-primary: #1D0B38;
      --md-sys-color-primary-container: #35205C;
      --md-sys-color-on-primary-container: #EDE2FF;
      --md-sys-color-secondary-container: #2D1E4D;
      --md-sys-color-on-secondary-container: #EDE2FF;
    }
    html[data-theme="light"][data-accent="violet"] {
      --md-sys-color-primary: #7043B5;
      --md-sys-color-on-primary: #FFFFFF;
      --md-sys-color-primary-container: #ECE2FF;
      --md-sys-color-on-primary-container: #391B66;
    }
    .atlas-appearance-wrap { position: relative; }
    .atlas-appearance-popover {
      display: none;
      position: absolute;
      right: 0;
      top: calc(100% + 8px);
      width: 248px;
      padding: 14px;
      border-radius: 16px;
      background: var(--md-sys-color-surface-container);
      border: 1px solid var(--md-sys-color-outline-variant);
      box-shadow: var(--md-sys-elevation-4);
      z-index: 1200;
      color: var(--md-sys-color-on-surface);
    }
    .atlas-appearance-popover.open { display: block; }
    .atlas-ap-label {
      font-size: 11px;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--md-sys-color-on-surface-variant);
      margin: 8px 0 6px;
    }
    .atlas-ap-label:first-child { margin-top: 0; }
    .atlas-ap-row { display: flex; gap: 6px; flex-wrap: wrap; }
    .atlas-ap-chip {
      flex: 1;
      border: 1px solid var(--md-sys-color-outline-variant);
      background: var(--md-sys-color-surface-container-high);
      color: var(--md-sys-color-on-surface);
      border-radius: 999px;
      padding: 6px 10px;
      font-size: 12px;
      font-weight: 500;
      cursor: pointer;
    }
    .atlas-ap-chip.active {
      background: var(--md-sys-color-primary);
      color: var(--md-sys-color-on-primary);
      border-color: var(--md-sys-color-primary);
    }
    .atlas-swatch-btn {
      width: 30px;
      height: 30px;
      border-radius: 999px;
      border: 2px solid transparent;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      justify-content: center;
    }
    .atlas-swatch-btn.active {
      border-color: var(--md-sys-color-on-surface);
      transform: scale(1.1);
    }
    .atlas-ap-sync {
      margin-top: 10px;
      width: 100%;
      background: transparent;
      border: 1px dashed var(--md-sys-color-outline-variant);
      color: var(--md-sys-color-on-surface-variant);
      border-radius: 10px;
      padding: 6px 8px;
      font-size: 11px;
      cursor: pointer;
    }
    .atlas-ap-sync:hover {
      color: var(--md-sys-color-primary);
      border-color: var(--md-sys-color-primary);
    }
  </style>
  <script>
    (function() {
      try {
        var raw = localStorage.getItem('atlas_ui_prefs_v1');
        if (raw) {
          var p = JSON.parse(raw);
          if (p.theme === 'light' || p.theme === 'dark') document.documentElement.setAttribute('data-theme', p.theme);
          if (p.palette) document.documentElement.setAttribute('data-accent', p.palette);
          if (p.lang === 'en' || p.lang === 'tr') document.documentElement.lang = p.lang;
        }
      } catch (e) {}
    })();
  </script>
  <script src="https://cdn.jsdelivr.net/npm/hls.js@1/dist/hls.min.js"></script>
</head>
<body>
  <div class="m3-app-root">
    <!-- Desktop Navigation Rail (>= 840px) -->
    <aside class="m3-nav-rail">
      <div class="m3-rail-brand" title="Atlas">
        <img src="/logo.png?v=atlas" class="m3-brand-logo" alt="Atlas Logo">
      </div>
      <nav class="m3-rail-nav">
        <button class="m3-rail-item active" onclick="switchTab('search')" id="railTabSearch" title="Keşfet ve Ara (⌘K)">
          <div class="m3-rail-indicator m3-ripple-container">
            <svg class="m3-icon" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>
          </div>
          <span class="m3-rail-label">Keşfet</span>
        </button>

        <button class="m3-rail-item" onclick="switchTab('library')" id="railTabLibrary" title="Kütüphanem">
          <div class="m3-rail-indicator m3-ripple-container">
            <svg class="m3-icon" viewBox="0 0 24 24"><path d="M4 6H2v14c0 1.1.9 2 2 2h14v-2H4V6zm16-4H8c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h12c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm-8 12.5v-9l6 4.5-6 4.5z"/></svg>
            <span class="m3-rail-badge" id="railLibCountBadge">0</span>
          </div>
          <span class="m3-rail-label">Kütüphane</span>
        </button>

        <button class="m3-rail-item" onclick="switchTab('live')" id="railTabLive" title="Canlı TV">
          <div class="m3-rail-indicator m3-ripple-container">
            <svg class="m3-icon" viewBox="0 0 24 24"><path d="M21 6h-7.59l3.29-3.29L16 2l-4 4-4-4-.71.71L10.59 6H3a2 2 0 0 0-2 2v12c0 1.1.9 2 2 2h18c1.1 0 2-.9 2-2V8a2 2 0 0 0-2-2zm0 14H3V8h18v12zM9 10v8l7-4z"/></svg>
          </div>
          <span class="m3-rail-label">Canlı TV</span>
        </button>

        <button class="m3-rail-item" onclick="switchTab('providers')" id="railTabProviders" title="Sağlayıcılar">
          <div class="m3-rail-indicator m3-ripple-container">
            <svg class="m3-icon" viewBox="0 0 24 24"><path d="M20.5 11H19V7c0-1.1-.9-2-2-2h-4V3.5C13 2.12 11.88 1 10.5 1S8 2.12 8 3.5V5H4c-1.1 0-1.99.9-1.99 2v3.8H3.5c1.49 0 2.7 1.21 2.7 2.7s-1.21 2.7-2.7 2.7H2V20c0 1.1.9 2 2 2h3.8v-1.5c0-1.49 1.21-2.7 2.7-2.7 1.49 0 2.7 1.21 2.7 2.7V22H17c1.1 0 2-.9 2-2v-4h1.5c1.38 0 2.5-1.12 2.5-2.5s-1.12-2.5-2.5-2.5z"/></svg>
          </div>
          <span class="m3-rail-label">Sağlayıcılar</span>
        </button>
      </nav>

      <div class="m3-rail-footer">
        <button class="m3-icon-btn m3-ripple-container" onclick="openConnectModal()" title="VLC, TV ve Ağ Bağlantı Rehberi">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M4 6h18V4H4c-1.1 0-2 .9-2 2v11H0v3h14v-3H4V6zm19 2h-6c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h6c.55 0 1-.45 1-1V9c0-.55-.45-1-1-1zm-1 9h-4v-7h4v7z"/></svg>
        </button>
        <div id="railUserHeaderBox"></div>
      </div>
    </aside>

    <!-- Main Shell -->
    <div class="m3-main-shell">
      <!-- Top App Bar -->
      <header class="m3-top-app-bar">
        <div class="m3-top-brand">
          <img src="/logo.png?v=atlas" class="m3-mobile-logo" alt="Atlas">
          <span class="m3-top-title">Atlas</span>
          <div class="m3-status-chip">
            <span class="m3-status-dot"></span>
            <span>WebDAV Çevrimiçi</span>
          </div>
        </div>

        <div class="m3-top-actions">
          <div class="atlas-appearance-wrap" id="atlasAppearanceWrap">
            <button class="m3-pill-btn m3-ripple-container" id="atlasAppearanceBtn" onclick="toggleAppearanceMenu(event)" title="Tema ve Dil / Theme & Language">
              <span id="atlasThemeBadgeIcon">🌙</span>
              <span id="atlasLangBadge">TR</span>
            </button>
            <div class="atlas-appearance-popover" id="atlasAppearanceMenu" onclick="event.stopPropagation()">
              <div class="atlas-ap-label" data-tr="Dil" data-en="Language">Dil</div>
              <div class="atlas-ap-row">
                <button class="atlas-ap-chip" id="apLangTr" onclick="setWebUIPref('lang','tr')">Türkçe</button>
                <button class="atlas-ap-chip" id="apLangEn" onclick="setWebUIPref('lang','en')">English</button>
              </div>
              <div class="atlas-ap-label" data-tr="Tema" data-en="Theme">Tema</div>
              <div class="atlas-ap-row">
                <button class="atlas-ap-chip" id="apThemeDark" onclick="setWebUIPref('theme','dark')" data-tr="🌙 Koyu" data-en="🌙 Dark">🌙 Koyu</button>
                <button class="atlas-ap-chip" id="apThemeLight" onclick="setWebUIPref('theme','light')" data-tr="☀️ Açık" data-en="☀️ Light">☀️ Açık</button>
              </div>
              <div class="atlas-ap-label" data-tr="Vurgu Rengi" data-en="Accent Color">Vurgu Rengi</div>
              <div class="atlas-ap-row" style="justify-content:space-between;">
                <button class="atlas-swatch-btn" id="apAccentCoral" style="background:#F59879;" title="Coral" onclick="setWebUIPref('palette','coral')"></button>
                <button class="atlas-swatch-btn" id="apAccentOcean" style="background:#73B7FF;" title="Ocean" onclick="setWebUIPref('palette','ocean')"></button>
                <button class="atlas-swatch-btn" id="apAccentForest" style="background:#72D6A0;" title="Forest" onclick="setWebUIPref('palette','forest')"></button>
                <button class="atlas-swatch-btn" id="apAccentViolet" style="background:#C2A0FF;" title="Violet" onclick="setWebUIPref('palette','violet')"></button>
              </div>
              <button class="atlas-ap-sync" onclick="syncWebUIPrefsFromServer()" data-tr="↻ Uygulama temasıyla eşitle" data-en="↻ Sync with Android app">↻ Uygulama temasıyla eşitle</button>
              <div style="margin-top:10px;padding-top:10px;border-top:1px solid var(--md-sys-color-outline-variant);">
                <div class="atlas-ap-label" data-tr="Yönetici API Anahtarı" data-en="Admin API Token">Yönetici API Anahtarı</div>
                <div class="atlas-ap-row" style="gap:4px;">
                  <input type="password" id="atlasAdminTokenInput" placeholder="X-Atlas-Token" autocomplete="off" style="flex:1;min-width:0;padding:6px 8px;border-radius:8px;border:1px solid var(--md-sys-color-outline-variant);background:var(--md-sys-color-surface-container);color:var(--md-sys-color-on-surface);font-size:11.5px;font-family:monospace;">
                  <button class="atlas-ap-chip" onclick="saveAtlasAdminToken()" data-tr="Kaydet" data-en="Save">Kaydet</button>
                </div>
                <div id="atlasAdminTokenState" style="margin-top:4px;font-size:10.5px;color:var(--md-sys-color-on-surface-variant);"></div>
              </div>
            </div>
          </div>
          <button class="m3-pill-btn m3-ripple-container" onclick="openMediaRadioModal('radio')" title="İnternet Radyosu ve Yerel Medya / Radio & Local Media">
            <span>🎵</span>
            <span data-tr="Medya & Radyo" data-en="Media & Radio">Medya & Radyo</span>
          </button>
          <button class="m3-pill-btn m3-ripple-container" onclick="openConnectModal()" title="VLC, TV ve Ağ Bağlantısı">
            <svg class="m3-icon" style="width:18px;height:18px;" viewBox="0 0 24 24"><path d="M4 6h18V4H4c-1.1 0-2 .9-2 2v11H0v3h14v-3H4V6zm19 2h-6c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h6c.55 0 1-.45 1-1V9c0-.55-.45-1-1-1zm-1 9h-4v-7h4v7z"/></svg>
            <span id="headerLanBadge">VLC & Cihazlar</span>
          </button>
          <div id="topUserHeaderBox"></div>
        </div>
      </header>

      <!-- Content Area -->
      <main class="m3-content-area">
        <!-- TAB 1: SEARCH & DISCOVER -->
        <section id="tab-search" class="m3-tab-pane active">
          <!-- Floating M3 Search Bar -->
          <div class="m3-search-anchor">
            <div class="m3-search-bar">
              <svg class="m3-icon" style="color:var(--md-sys-color-on-surface-variant);" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>
              <input type="text" id="searchInput" class="m3-search-input" placeholder="Film, dizi veya anime ara (örn: Solo Leveling, Inception, Breaking Bad)..." autocomplete="off" autofocus>
              <button class="m3-search-clear" id="searchClearBtn" onclick="clearSearch()" title="Temizle">
                <svg class="m3-icon" style="width:18px;height:18px;" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
              </button>
              <span class="m3-search-shortcut">⌘K</span>
            </div>

            <!-- Category Filter Chips -->
            <div class="m3-chips-row">
              <button class="m3-filter-chip active m3-ripple-container" onclick="filterSearchResults('all', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>Tümü</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterSearchResults('movie', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>🎬 Filmler</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterSearchResults('series', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>📺 Diziler</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterSearchResults('anime', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>⛩️ Animeler</span>
              </button>
            </div>
          </div>

          <div class="m3-section-header">
            <h2 class="m3-section-title" id="searchHeader">Arama Sonuçları</h2>
            <span class="m3-section-subtitle" id="searchResultCount"></span>
          </div>

          <div id="searchResults" class="m3-media-grid"></div>
        </section>

        <!-- TAB 2: MY LIBRARY -->
        <section id="tab-library" class="m3-tab-pane">
          <!-- VLC & LAN Quick Connect Card -->
          <div class="m3-banner-card">
            <div class="m3-banner-header">
              <div>
                <div class="m3-banner-title">
                  <span style="color:var(--atlas-gold);">🟠</span> VLC, Tablet, Telefon & TV Kolay Erişim
                </div>
                <div class="m3-banner-desc">
                  Android VLC'de WebDAV tarayıcısı bulunmadığından içerikleri <strong>"▶ VLC'de Oynat"</strong> butonuyla doğrudan açabilir veya VLC <strong>Akışlar (Streams)</strong> sekmesine kütüphane M3U adresini ekleyebilirsiniz.
                </div>
              </div>
              <div class="m3-banner-actions">
                <button class="m3-pill-btn vlc m3-ripple-container" onclick="openFullPlaylistInVLC()">
                  <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg>
                  <span>Tümünü VLC'de Aç</span>
                </button>
                <button class="m3-pill-btn primary m3-ripple-container" onclick="copyEndpointPath('/playlist.m3u', 'VLC M3U adresi kopyalandı!')">
                  <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z"/></svg>
                  <span>M3U Kopyala</span>
                </button>
                <button class="m3-pill-btn m3-ripple-container" onclick="openConnectModal()">
                  <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm1 15h-2v-6h2v6zm0-8h-2V7h2v2z"/></svg>
                  <span>Rehber</span>
                </button>
              </div>
            </div>
          </div>

          <div class="m3-section-header">
            <h2 class="m3-section-title">Kütüphanemdeki İçerikler</h2>
            <div class="m3-chips-row" style="margin-top:0;">
              <button class="m3-filter-chip active m3-ripple-container" onclick="filterLibrary('all', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>Tümü</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterLibrary('movie', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>🎬 Filmler</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterLibrary('series', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>📺 Diziler</span>
              </button>
              <button class="m3-filter-chip m3-ripple-container" onclick="filterLibrary('anime', this)">
                <svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>
                <span>⛩️ Animeler</span>
              </button>
            </div>
          </div>

          <div id="libraryGrid" class="m3-media-grid"></div>
        </section>

        <!-- TAB 3: LIVE TV -->
        <section id="tab-live" class="m3-tab-pane">
          <div class="m3-banner-card">
            <div class="m3-banner-header">
              <div>
                <div class="m3-banner-title">
                  <span style="color:var(--atlas-success);">📡</span> Atlas Canlı TV (M3U + Kool.ws + 5 Spor Motoru)
                </div>
                <div class="m3-banner-desc">
                  <strong>/live.m3u</strong> adresini VLC, Kodi, TiviMate veya IPTV oynatıcınıza ekleyebilir ya da <strong>/dav/Canli_TV/</strong> WebDAV klasörü üzerinden doğrudan açabilirsiniz.
                </div>
              </div>
              <div class="m3-banner-actions">
                <button class="m3-pill-btn vlc m3-ripple-container" onclick="openLivePlaylistInVLC()">
                  <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg>
                  <span>VLC'de Aç</span>
                </button>
                <button class="m3-pill-btn primary m3-ripple-container" onclick="copyEndpointPath('/live.m3u', 'Canlı TV M3U adresi kopyalandı!')">
                  <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z"/></svg>
                  <span>/live.m3u Kopyala</span>
                </button>
                <a class="m3-pill-btn m3-ripple-container" href="/live.m3u?download=1" style="text-decoration:none;">
                  <span>⬇ M3U İndir</span>
                </a>
                <button class="m3-pill-btn m3-ripple-container" onclick="openExtraSourcesModal()">
                  <span>⚙ Akış Listeleri</span>
                </button>
                <button class="m3-pill-btn m3-ripple-container" id="liveHealthCheckBtn" onclick="triggerLiveHealthCheck()">
                  <span>🩺 Sağlık Kontrolü</span>
                </button>
              </div>
            </div>
            <div class="atlas-summary-bar" id="liveSummaryBar" style="display:none;"></div>
          </div>

          <div class="m3-search-anchor" style="margin-top:0;">
            <div class="m3-search-bar">
              <svg class="m3-icon" style="color:var(--md-sys-color-on-surface-variant);" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>
              <input type="text" id="liveSearchInput" class="m3-search-input" placeholder="Kanal ara (örn: TRT 1, beIN Sports, NTV, Sinema)..." oninput="renderLiveChannels()">
            </div>
            <div class="m3-chips-row" id="liveGroupChips"></div>
          </div>

          <div class="m3-section-header">
            <h2 class="m3-section-title">Canlı TV Kanalları</h2>
            <span class="m3-section-subtitle" id="liveChannelCount">Yükleniyor...</span>
          </div>

          <div id="liveChannelsGrid" class="m3-live-grid"></div>
        </section>

        <!-- TAB 4: PROVIDERS -->
        <section id="tab-providers" class="m3-tab-pane">
          <div class="m3-section-header">
            <h2 class="m3-section-title">Kayıtlı 34 Sağlayıcı Motoru</h2>
            <span class="m3-section-subtitle">Atlas Akıllı Çözücü Aktif</span>
          </div>
          <div id="providersGrid" class="m3-providers-grid"></div>
        </section>
      </main>
    </div>

    <!-- Mobile Bottom Navigation Bar (< 840px) -->
    <nav class="m3-bottom-nav">
      <button class="m3-bottom-item active" onclick="switchTab('search')" id="bottomTabSearch">
        <div class="m3-bottom-indicator m3-ripple-container">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>
        </div>
        <span class="m3-bottom-label">Keşfet</span>
      </button>

      <button class="m3-bottom-item" onclick="switchTab('library')" id="bottomTabLibrary">
        <div class="m3-bottom-indicator m3-ripple-container">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M4 6H2v14c0 1.1.9 2 2 2h14v-2H4V6zm16-4H8c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h12c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm-8 12.5v-9l6 4.5-6 4.5z"/></svg>
          <span class="m3-bottom-badge" id="bottomLibCountBadge">0</span>
        </div>
        <span class="m3-bottom-label">Kütüphanem</span>
      </button>

      <button class="m3-bottom-item" onclick="switchTab('live')" id="bottomTabLive">
        <div class="m3-bottom-indicator m3-ripple-container">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M21 6h-7.59l3.29-3.29L16 2l-4 4-4-4-.71.71L10.59 6H3a2 2 0 0 0-2 2v12c0 1.1.9 2 2 2h18c1.1 0 2-.9 2-2V8a2 2 0 0 0-2-2zm0 14H3V8h18v12zM9 10v8l7-4z"/></svg>
        </div>
        <span class="m3-bottom-label">Canlı TV</span>
      </button>

      <button class="m3-bottom-item" onclick="switchTab('providers')" id="bottomTabProviders">
        <div class="m3-bottom-indicator m3-ripple-container">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M20.5 11H19V7c0-1.1-.9-2-2-2h-4V3.5C13 2.12 11.88 1 10.5 1S8 2.12 8 3.5V5H4c-1.1 0-1.99.9-1.99 2v3.8H3.5c1.49 0 2.7 1.21 2.7 2.7s-1.21 2.7-2.7 2.7H2V20c0 1.1.9 2 2 2h3.8v-1.5c0-1.49 1.21-2.7 2.7-2.7 1.49 0 2.7 1.21 2.7 2.7V22H17c1.1 0 2-.9 2-2v-4h1.5c1.38 0 2.5-1.12 2.5-2.5s-1.12-2.5-2.5-2.5z"/></svg>
        </div>
        <span class="m3-bottom-label">Sağlayıcılar</span>
      </button>
    </nav>
  </div>

  <!-- MODAL 1: AUTH DIALOG / BOTTOM SHEET -->
  <div class="m3-scrim" id="authModal" onclick="if(event.target===this && !authRequired) closeAuthModal()">
    <div class="m3-dialog" style="max-width: 440px;">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title" id="authModalTitle">Atlas Hesabı</div>
        <button class="m3-icon-btn" id="authModalClose" onclick="closeAuthModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body">
        <div class="m3-chips-row" style="margin-top:0; justify-content:stretch;">
          <button class="m3-filter-chip active m3-ripple-container" id="authTabLogin" style="flex:1; justify-content:center;" onclick="switchAuthMode('login')">Giriş Yap</button>
          <button class="m3-filter-chip m3-ripple-container" id="authTabRegister" style="flex:1; justify-content:center;" onclick="switchAuthMode('register')">Yeni Kayıt</button>
        </div>
        <form onsubmit="handleAuthSubmit(event)" style="display:flex; flex-direction:column; gap:16px;">
          <div class="m3-text-field">
            <label class="m3-text-field-label" for="authUsername">Kullanıcı Adı</label>
            <input type="text" id="authUsername" class="m3-text-field-input" required autocomplete="username">
          </div>
          <div class="m3-text-field">
            <label class="m3-text-field-label" for="authPassword">Şifre</label>
            <input type="password" id="authPassword" class="m3-text-field-input" required autocomplete="current-password">
          </div>
          <div id="authErrorMsg" style="display:none; color:var(--md-sys-color-error); font-size:12.5px; background:rgba(239,107,107,0.12); padding:10px 14px; border-radius:8px;"></div>
          <button type="submit" class="m3-pill-btn primary m3-ripple-container" style="height:46px; justify-content:center; margin-top:8px;">
            <span id="authSubmitText">Giriş Yap</span>
          </button>
        </form>
      </div>
    </div>
  </div>

  <!-- MODAL 2: CONNECT / DEVICES / VLC GUIDE -->
  <div class="m3-scrim" id="connectModal" onclick="if(event.target===this) closeConnectModal()">
    <div class="m3-dialog">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title">
          <svg class="m3-icon" style="color:var(--md-sys-color-primary);" viewBox="0 0 24 24"><path d="M4 6h18V4H4c-1.1 0-2 .9-2 2v11H0v3h14v-3H4V6zm19 2h-6c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h6c.55 0 1-.45 1-1V9c0-.55-.45-1-1-1zm-1 9h-4v-7h4v7z"/></svg>
          <span>Cihaz & VLC Bağlantı Rehberi</span>
        </div>
        <button class="m3-icon-btn" onclick="closeConnectModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body">
        <div>
          <div style="font-size:14px; font-weight:700; color:var(--md-sys-color-on-surface); margin-bottom:6px;">1. VLC Streams (Android, iOS, iPadOS, Smart TV, PC)</div>
          <div style="font-size:12.5px; color:var(--md-sys-color-on-surface-variant); margin-bottom:8px;">
            VLC uygulamasında <strong>Daha Fazla / Akışlar (Streams)</strong> sekmesine gidip aşağıdaki M3U bağlantısını yapıştırın:
          </div>
          <div class="m3-code-snippet">
            <span id="connectVlcCode">http://.../playlist.m3u</span>
            <button class="m3-pill-btn primary m3-ripple-container" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="copyEndpointPath('/playlist.m3u', 'VLC M3U adresi kopyalandı!')">Kopyala</button>
          </div>
          <div id="btnCopyVlcToken" style="display:none; margin-top:8px;">
            <button class="m3-pill-btn vlc m3-ripple-container" style="height:34px; font-size:12px;" onclick="copyVlcTokenPlaylist()">
              🔑 Şifresiz Tokenli VLC Linkini Kopyala
            </button>
          </div>
        </div>

        <div>
          <div style="font-size:14px; font-weight:700; color:var(--md-sys-color-on-surface); margin-bottom:6px;">2. WebDAV Oynatıcılar (Infuse, Kodi, VidHub, Nova)</div>
          <div style="font-size:12.5px; color:var(--md-sys-color-on-surface-variant); margin-bottom:8px;">
            Infuse veya Kodi'de <strong>WebDAV</strong> kaynağı ekleyin:
          </div>
          <div class="m3-code-snippet">
            <span id="connectDavCode">http://.../dav/</span>
            <button class="m3-pill-btn primary m3-ripple-container" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="copyEndpointPath('/dav/', 'WebDAV adresi kopyalandı!')">Kopyala</button>
          </div>
        </div>

        <div style="background:var(--md-sys-color-surface-container); border-radius:12px; padding:14px; border:1px solid var(--md-sys-color-outline-variant);">
          <div style="font-size:13px; font-weight:700; color:var(--md-sys-color-primary); margin-bottom:4px;">💡 İpucu: Tek Tıkla VLC</div>
          <div style="font-size:12px; color:var(--md-sys-color-on-surface-variant); line-height:1.5;">
            Android, iPhone veya Mac cihazınızda bir içeriği oynatmak için hiçbir şey kopyalamadan doğrudan web arayüzündeki <strong>"▶ VLC'de Oynat"</strong> butonuna basabilirsiniz. Cihazınızdaki VLC uygulaması otomatik olarak başlayacaktır.
          </div>
        </div>
      </div>
    </div>
  </div>

  <!-- MODAL 3: SOURCE FINDER & PLAY MODAL -->
  <div class="m3-scrim" id="sourceModal" onclick="if(event.target===this) closeSourceModal()">
    <div class="m3-dialog">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title" id="modalItemTitle">Bölüm Seç & Oynat</div>
        <button class="m3-icon-btn" onclick="closeSourceModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>

      <!-- Episode bar for series & anime -->
      <div id="modalEpisodeBar" style="padding: 12px 24px; display:flex; align-items:center; gap:12px; background-color:var(--md-sys-color-surface-container); border-bottom:1px solid var(--md-sys-color-outline-variant); flex-wrap:wrap;">
        <span id="lblSeason" style="font-size:12.5px; font-weight:600; color:var(--md-sys-color-on-surface-variant);">Sezon:</span>
        <input type="number" id="modalSeason" class="m3-text-field-input" style="width:70px; height:36px; padding:0 8px; text-align:center;" value="1" min="1">
        <span id="lblEpisode" style="font-size:12.5px; font-weight:600; color:var(--md-sys-color-on-surface-variant);">Bölüm:</span>
        <input type="number" id="modalEpisode" class="m3-text-field-input" style="width:70px; height:36px; padding:0 8px; text-align:center;" value="1" min="1">
        <button class="m3-pill-btn primary m3-ripple-container" style="height:36px; padding:0 14px; font-size:12px;" onclick="scanSourcesForModal()">
          <svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M12 4V1L8 5l4 4V6c3.31 0 6 2.69 6 6 0 1.01-.25 1.97-.7 2.8l1.46 1.46A7.93 7.93 0 0 0 20 12c0-4.42-3.58-8-8-8zm0 14c-3.31 0-6-2.69-6-6 0-1.01.25-1.97.7-2.8L5.24 7.74A7.93 7.93 0 0 0 4 12c0 4.42 3.58 8 8 8v3l4-4-4-4v3z"/></svg>
          <span>Taramayı Yenile</span>
        </button>
        <button class="m3-pill-btn vlc m3-ripple-container" style="height:36px; padding:0 14px; font-size:12px;" onclick="playModalCurrentInVLC()">
          ▶ Hemen VLC'de Aç
        </button>
        <button class="m3-pill-btn m3-ripple-container" style="height:36px; padding:0 12px; font-size:12px;" onclick="copyItemM3UPlaylist()" title="Tüm sezon ve bölümlerin M3U listesini kopyala">
          📋 M3U Listesi
        </button>
      </div>

      <div class="m3-dialog-body" id="modalSourceList"></div>
    </div>
  </div>

  <!-- MODAL 4: LIVE TV PLAYER MODAL -->
  <div class="m3-scrim" id="livePlayerModal" onclick="if(event.target===this) closeLivePlayerModal()">
    <div class="m3-dialog" style="max-width: 820px;">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title" id="livePlayerTitle">Canlı Yayın</div>
        <button class="m3-icon-btn" onclick="closeLivePlayerModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body">
        <video id="liveVideoEl" class="m3-live-player-video" controls autoplay playsinline></video>
        <div id="livePlayerStatus" style="margin-top:10px; font-size:12.5px; color:var(--md-sys-color-on-surface-variant);"></div>
        <div style="margin-top:14px; display:flex; gap:10px; flex-wrap:wrap;">
          <button class="m3-pill-btn vlc m3-ripple-container" id="livePlayerVlcBtn">▶ VLC'de Aç</button>
          <button class="m3-pill-btn m3-ripple-container" id="livePlayerCopyBtn">📋 Akış URL Kopyala</button>
        </div>
      </div>
    </div>
  </div>

  <!-- MODAL 5: LIVE TV SOURCES MODAL -->
  <div class="m3-scrim" id="liveSourceModal" onclick="if(event.target===this) closeLiveSourceModal()">
    <div class="m3-dialog">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title" id="liveSourceTitle">Canlı Kaynaklar</div>
        <button class="m3-icon-btn" onclick="closeLiveSourceModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body" id="liveSourceList"></div>
    </div>
  </div>

  <!-- MODAL 6: EXTRA M3U PLAYLISTS MANAGER -->
  <div class="m3-scrim" id="extraSourcesModal" onclick="if(event.target===this) closeExtraSourcesModal()">
    <div class="m3-dialog" style="max-width: 640px;">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title">⚙ Akış Listeleri ve Yedekler</div>
        <button class="m3-icon-btn" onclick="closeExtraSourcesModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body">
        <div class="atlas-kpi-grid">
          <div class="atlas-kpi">
            <div class="atlas-kpi-val" id="esKpiBase">—</div>
            <div class="atlas-kpi-lbl">Temel</div>
          </div>
          <div class="atlas-kpi">
            <div class="atlas-kpi-val" style="color:var(--md-sys-color-primary);" id="esKpiMirrors">—</div>
            <div class="atlas-kpi-lbl">+Yedek</div>
          </div>
          <div class="atlas-kpi">
            <div class="atlas-kpi-val" style="color:var(--atlas-success);" id="esKpiExtra">—</div>
            <div class="atlas-kpi-lbl">+Kanal</div>
          </div>
        </div>

        <div class="atlas-src-row">
          <div class="atlas-src-meta">
            <div class="atlas-src-name">Eşleşmeyen yeni kanalları ekle</div>
            <div class="atlas-src-sub" style="white-space:normal;">Yalnızca mevcut kanallara yedek akış eklemek için kapatın.</div>
          </div>
          <label class="atlas-switch">
            <input type="checkbox" id="esIncludeNewToggle" onchange="toggleIncludeNewExtra(this.checked)">
            <span class="atlas-slider"></span>
          </label>
        </div>

        <div style="display:flex; gap:8px; flex-wrap:wrap; margin:10px 0 4px;">
          <button class="m3-pill-btn primary m3-ripple-container" id="esReloadBtn" onclick="reloadExtraPlaylistsFromWeb()">
            <span>↻ Listeleri Yenile</span>
          </button>
        </div>

        <div class="atlas-src-section">Açık Ücretsiz (FTA) Listeler</div>
        <div id="esBuiltinsList"></div>

        <div class="atlas-src-section">Özel M3U Listeleri</div>
        <div style="display:flex; flex-direction:column; gap:8px; margin-bottom:10px;">
          <input type="text" id="esCustomName" class="m3-text-field-input" maxlength="48" placeholder="Etiket (isteğe bağlı)">
          <input type="url" id="esCustomUrl" class="m3-text-field-input" maxlength="512" placeholder="Liste adresi (http:// veya https://...m3u8)">
          <div style="display:flex; gap:8px; flex-wrap:wrap;">
            <button class="m3-pill-btn primary m3-ripple-container" onclick="addCustomExtraUrl()">+ Adres Ekle</button>
            <label class="m3-pill-btn m3-ripple-container" style="cursor:pointer;">
              <span>⬆ .m3u Yükle</span>
              <input type="file" id="esFileInput" accept=".m3u,.m3u8,text/plain,*/*" style="display:none;" onchange="uploadCustomExtraFile(this)">
            </label>
          </div>
        </div>
        <div id="esCustomList"></div>

        <div class="atlas-src-section">Otomatik Yenileme Zamanlaması</div>
        <div class="atlas-src-row" style="flex-direction:column; align-items:stretch; gap:10px;">
          <div style="display:flex; gap:6px; flex-wrap:wrap;" id="esSchedChips">
            <button class="m3-filter-chip" data-hours="0" onclick="setAutoRefreshHoursFromWeb(0)"><span>Kapalı</span></button>
            <button class="m3-filter-chip" data-hours="6" onclick="setAutoRefreshHoursFromWeb(6)"><span>6 saat</span></button>
            <button class="m3-filter-chip" data-hours="12" onclick="setAutoRefreshHoursFromWeb(12)"><span>12 saat</span></button>
            <button class="m3-filter-chip" data-hours="24" onclick="setAutoRefreshHoursFromWeb(24)"><span>24 saat</span></button>
          </div>
          <div style="display:flex; align-items:center; justify-content:space-between; gap:10px;">
            <div class="atlas-src-sub" style="white-space:normal;">Otomatik yenilemeden sonra akış sağlık taraması da çalıştır</div>
            <label class="atlas-switch">
              <input type="checkbox" id="esAutoHealthToggle" onchange="setAutoHealthCheckFromWeb(this.checked)">
              <span class="atlas-slider"></span>
            </label>
          </div>
          <div class="atlas-src-sub" id="esSchedInfo"></div>
        </div>

        <div class="atlas-src-section">EPG (TV Rehberi) Kaynakları</div>
        <div class="atlas-src-row" style="flex-direction:column; align-items:stretch; gap:8px;">
          <div style="display:flex; align-items:center; justify-content:space-between; gap:8px; flex-wrap:wrap;">
            <span class="atlas-tag ok" id="esEpgStatusTag">EPG hazır</span>
            <button class="m3-pill-btn m3-ripple-container" id="esEpgRefreshBtn" style="height:30px; padding:0 12px; font-size:11.5px;" onclick="refreshEpgFromWeb()">↻ EPG Yenile</button>
          </div>
          <div style="display:flex; gap:6px; flex-wrap:wrap;" id="esEpgRegionsRow"></div>
          <div style="display:flex; gap:6px; flex-wrap:wrap;">
            <input type="url" id="esCustomEpgUrl" class="m3-text-field-input" style="flex:1; min-width:180px;" maxlength="512" placeholder="Özel XMLTV adresi (https://...xml.gz)">
            <button class="m3-pill-btn primary" style="height:38px; padding:0 14px;" onclick="addCustomEpgUrlFromWeb()">+ Ekle</button>
          </div>
          <div id="esCustomEpgList"></div>
        </div>

        <div class="atlas-src-section">Kanal Filtreleme ve Temizlik</div>
        <div class="atlas-src-row" style="flex-direction:column; align-items:stretch; gap:8px;">
          <div class="atlas-src-sub" id="esPrefsSummary" style="white-space:normal;">Kanal kartlarından ★ favori, ✏ yeniden adlandır veya 👁 gizle kullanabilirsiniz.</div>
          <div style="display:flex; gap:6px; flex-wrap:wrap;">
            <button class="m3-pill-btn" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="runBulkChannelPref('hide_geo')">🌐 Geo-blocked Gizle</button>
            <button class="m3-pill-btn" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="runBulkChannelPref('hide_dead')">✕ Çevrimdışı Gizle</button>
            <button class="m3-pill-btn" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="runBulkChannelPref('unhide_all')">👁 Tümünü Göster</button>
          </div>
        </div>

        <div class="atlas-src-section">Yedekle ve Geri Yükle</div>
        <div style="display:flex; gap:8px; flex-wrap:wrap;">
          <a class="m3-pill-btn m3-ripple-container" href="/api/backup?download=1" onclick="if(atlasAdminToken){this.href='/api/backup?download=1&token='+encodeURIComponent(atlasAdminToken);}" style="text-decoration:none;">⬇ Yedek İndir (.json)</a>
          <label class="m3-pill-btn m3-ripple-container" style="cursor:pointer;">
            <span>⬆ Yedek Yükle (.json)</span>
            <input type="file" id="esBackupInput" accept=".json,application/json" style="display:none;" onchange="restoreBackupFromWeb(this)">
          </label>
        </div>
      </div>
    </div>
  </div>

  <!-- MODAL 7: EDIT CHANNEL PREFERENCES -->
  <div class="m3-scrim" id="editChannelModal" onclick="if(event.target===this) closeEditChannelModal()">
    <div class="m3-dialog" style="max-width: 440px;">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title">✏ Kanalı Düzenle</div>
        <button class="m3-icon-btn" onclick="closeEditChannelModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body" style="display:flex; flex-direction:column; gap:10px;">
        <div class="atlas-src-sub" id="ecOrigInfo" style="white-space:normal;"></div>
        <input type="text" id="ecCustomName" class="m3-text-field-input" maxlength="80" placeholder="Özel kanal adı (boş = varsayılan)">
        <input type="text" id="ecCustomGroup" class="m3-text-field-input" maxlength="60" placeholder="Özel grup (boş = varsayılan)">
        <div style="display:flex; align-items:center; justify-content:space-between; padding:4px 2px;">
          <span style="font-size:13px;">★ Favorilere ekle</span>
          <label class="atlas-switch"><input type="checkbox" id="ecFav"><span class="atlas-slider"></span></label>
        </div>
        <div style="display:flex; align-items:center; justify-content:space-between; padding:4px 2px;">
          <span style="font-size:13px;">👁 Listeden (/live.m3u) gizle</span>
          <label class="atlas-switch"><input type="checkbox" id="ecHidden"><span class="atlas-slider"></span></label>
        </div>
        <div style="display:flex; gap:8px; justify-content:flex-end; margin-top:6px;">
          <button class="m3-pill-btn" onclick="resetEditingChannelPref()">Sıfırla</button>
          <button class="m3-pill-btn primary" onclick="saveEditingChannelPref()">Kaydet</button>
        </div>
      </div>
    </div>
  </div>

  <!-- MODAL 7: LOCAL MEDIA & INTERNET RADIO MODAL -->
  <div class="m3-scrim" id="mediaRadioModal" onclick="if(event.target===this) closeMediaRadioModal()">
    <div class="m3-dialog" style="max-width: 780px;">
      <div class="m3-sheet-handle"></div>
      <div class="m3-dialog-header">
        <div class="m3-dialog-title" data-tr="🎵 Yerel Medya ve İnternet Radyosu" data-en="🎵 Local Media & Internet Radio">🎵 Yerel Medya ve İnternet Radyosu</div>
        <button class="m3-icon-btn" onclick="closeMediaRadioModal()" title="Kapat">
          <svg class="m3-icon" viewBox="0 0 24 24"><path d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/></svg>
        </button>
      </div>
      <div class="m3-dialog-body">
        <div style="display:flex;gap:8px;flex-wrap:wrap;margin-bottom:12px;align-items:center;">
          <button class="atlas-ap-chip active" id="mrTabRadio" onclick="switchMediaRadioTab('radio')" data-tr="📻 İnternet Radyosu" data-en="📻 Internet Radio">📻 İnternet Radyosu</button>
          <button class="atlas-ap-chip" id="mrTabMedia" onclick="switchMediaRadioTab('media')" data-tr="🎧 Yerel Medya" data-en="🎧 Local Media">🎧 Yerel Medya</button>
          <div style="flex:1;"></div>
          <button class="m3-pill-btn" onclick="copyEndpointPath('/radio.m3u', 'Radyo M3U kopyalandı!')" style="padding:5px 10px;font-size:11.5px;">/radio.m3u</button>
          <button class="m3-pill-btn" onclick="copyEndpointPath('/media.m3u', 'Medya M3U kopyalandı!')" style="padding:5px 10px;font-size:11.5px;">/media.m3u</button>
        </div>

        <div id="mrPlayerBar" style="display:none;margin-bottom:12px;padding:10px 12px;border-radius:14px;background:var(--md-sys-color-surface-container-high);border:1px solid var(--md-sys-color-outline-variant);">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;">
            <span id="mrNowPlaying" style="font-size:12.5px;font-weight:600;color:var(--md-sys-color-on-surface);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></span>
            <button class="atlas-ap-chip" onclick="stopMediaRadioPlayer()" data-tr="Durdur" data-en="Stop">Durdur</button>
          </div>
          <audio id="mrAudioEl" controls style="width:100%;height:36px;"></audio>
          <video id="mrVideoEl" controls playsinline style="display:none;width:100%;max-height:280px;border-radius:10px;background:#000;"></video>
        </div>

        <div id="mrPaneRadio">
          <div style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:10px;">
            <input type="text" id="mrRadioName" placeholder="İstasyon adı / Name" style="flex:1;min-width:130px;padding:7px 10px;border-radius:10px;border:1px solid var(--md-sys-color-outline-variant);background:var(--md-sys-color-surface-container);color:var(--md-sys-color-on-surface);font-size:12.5px;">
            <input type="url" id="mrRadioUrl" placeholder="https://.../stream.mp3" style="flex:2;min-width:190px;padding:7px 10px;border-radius:10px;border:1px solid var(--md-sys-color-outline-variant);background:var(--md-sys-color-surface-container);color:var(--md-sys-color-on-surface);font-size:12.5px;font-family:monospace;">
            <input type="text" id="mrRadioGenre" placeholder="Tür / Genre" style="width:100px;padding:7px 10px;border-radius:10px;border:1px solid var(--md-sys-color-outline-variant);background:var(--md-sys-color-surface-container);color:var(--md-sys-color-on-surface);font-size:12.5px;">
            <button class="m3-pill-btn primary" onclick="addWebRadioStation()" style="padding:7px 12px;font-size:12px;" data-tr="+ Ekle" data-en="+ Add">+ Ekle</button>
          </div>
          <div id="mrRadioList" style="display:flex;flex-direction:column;gap:6px;max-height:340px;overflow-y:auto;"></div>
        </div>

        <div id="mrPaneMedia" style="display:none;">
          <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:10px;">
            <label class="m3-pill-btn primary" style="cursor:pointer;padding:7px 12px;font-size:12px;">
              <span data-tr="⬆ Dosya Yükle (MP3/FLAC/MP4/MKV)" data-en="⬆ Upload File (MP3/FLAC/MP4/MKV)">⬆ Dosya Yükle (MP3/FLAC/MP4/MKV)</span>
              <input type="file" id="mrUploadInput" multiple accept=".mp3,.flac,.m4a,.aac,.ogg,.opus,.wav,.weba,.mp4,.m4v,.mkv,.webm,.mov,.avi,.ts" onchange="uploadWebMediaFiles(this)" style="display:none;">
            </label>
            <button class="m3-pill-btn" onclick="loadWebLocalMedia()" style="padding:7px 12px;font-size:12px;" data-tr="↻ Yenile" data-en="↻ Refresh">↻ Yenile</button>
            <span id="mrMediaStats" style="font-size:11.5px;color:var(--md-sys-color-on-surface-variant);"></span>
          </div>
          <div id="mrMediaList" style="display:flex;flex-direction:column;gap:6px;max-height:340px;overflow-y:auto;"></div>
        </div>
      </div>
    </div>
  </div>

  <!-- M3 SNACKBAR (TOAST) -->
  <div class="m3-snackbar" id="m3Snackbar">
    <span id="snackbarIcon">✓</span>
    <span id="snackbarMsg">İşlem tamamlandı.</span>
  </div>

  <script>
    let currentTab = 'search';
    let libraryItems = [];
    let providerList = [];
    let searchTimeout = null;
    let activeFilter = 'all';
    let activeSearchFilter = 'all';
    let lastSearchResults = [];
    let activeModalItem = null;
    let serverLanInfo = null;

    // Multi-User Authentication State
    let isMultiUser = false;
    let currentUser = null;
    let authRequired = false;
    let currentAuthMode = 'login';
    let authToken = localStorage.getItem('anthology_token') || '';
    const ATLAS_ADMIN_TOKEN_KEY = 'atlas_admin_token_v1';
    let atlasAdminToken = localStorage.getItem(ATLAS_ADMIN_TOKEN_KEY) || '';

    function authHeaders() {
      const h = { 'Content-Type': 'application/json' };
      if (authToken) {
        h['Authorization'] = 'Bearer ' + authToken;
      }
      if (atlasAdminToken) {
        h['X-Atlas-Token'] = atlasAdminToken;
      }
      return h;
    }

    (function() {
      var origFetch = window.fetch;
      if (typeof origFetch !== 'function') return;
      window.fetch = function(input, init) {
        var urlStr = (typeof input === 'string') ? input : (input && input.url ? input.url : '');
        if (atlasAdminToken && urlStr.indexOf('/api/') >= 0) {
          init = init ? Object.assign({}, init) : {};
          if (init.headers instanceof Headers) {
            if (!init.headers.has('X-Atlas-Token')) init.headers.set('X-Atlas-Token', atlasAdminToken);
          } else {
            var hdrs = Object.assign({}, init.headers || {});
            if (!hdrs['X-Atlas-Token']) hdrs['X-Atlas-Token'] = atlasAdminToken;
            init.headers = hdrs;
          }
        }
        return origFetch.call(window, input, init).then(function(resp) {
          if (resp && resp.status === 403 && resp.headers && resp.headers.get('X-Atlas-Admin-Required') === '1') {
            var isEn = (document.documentElement.lang === 'en');
            var msg = isEn
              ? 'Admin API token required — open the top-right Theme menu to enter X-Atlas-Token.'
              : 'Yönetici API anahtarı gerekli — sağ üst menüden X-Atlas-Token girin.';
            if (typeof showToast === 'function') showToast(msg, '🔒');
          }
          return resp;
        });
      };
    })();

    // Material 3 Ripple Effect Implementation
    document.addEventListener('pointerdown', (e) => {
      const target = e.target.closest('.m3-ripple-container, .m3-pill-btn, .m3-filter-chip, .m3-card-btn, .m3-rail-item, .m3-bottom-item, .m3-icon-btn, .m3-media-card');
      if (!target) return;
      
      const rect = target.getBoundingClientRect();
      const circle = document.createElement('span');
      const diameter = Math.max(rect.width, rect.height);
      const radius = diameter / 2;
      
      circle.style.width = circle.style.height = diameter + 'px';
      circle.style.left = (e.clientX - rect.left - radius) + 'px';
      circle.style.top = (e.clientY - rect.top - radius) + 'px';
      circle.classList.add('m3-ripple-wave');
      
      const existing = target.getElementsByClassName('m3-ripple-wave')[0];
      if (existing) existing.remove();
      
      target.appendChild(circle);
      setTimeout(() => circle.remove(), 580);
    });

    // Hotkey: Command+K / Ctrl+K to focus search
    window.addEventListener('keydown', (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        switchTab('search');
        const input = document.getElementById('searchInput');
        input.focus();
        input.select();
      }
      if (e.key === 'Escape') {
        closeSourceModal();
        closeConnectModal();
        closeLivePlayerModal();
        closeLiveSourceModal();
        if (!authRequired) closeAuthModal();
      }
    });

    function escapeHtml(str) {
      if (!str) return '';
      return String(str).replace(/[&<>"']/g, s => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'})[s]);
    }

    function getReachableBaseOrigin() {
      const loc = window.location.origin;
      if ((loc.includes('127.0.0.1') || loc.includes('localhost')) && serverLanInfo && serverLanInfo.primary_url) {
        return serverLanInfo.primary_url;
      }
      return loc;
    }

    async function loadServerStatus() {
      try {
        const res = await fetch('/api/status', { headers: authHeaders() });
        const data = await res.json();
        if (data && data.lan) {
          serverLanInfo = data.lan;
        }
        if (data && data.multi_user !== undefined) {
          isMultiUser = !!data.multi_user;
        }
        if (data && data.ui_prefs) {
          initWebUIPrefs(data.ui_prefs);
        }
      } catch (e) {}
    }

    async function checkAuthMe() {
      try {
        const res = await fetch('/api/auth/me', { headers: authHeaders() });
        const data = await res.json();
        isMultiUser = !!data.multi_user;
        if (data.user && data.user.username && data.user.username !== 'local') {
          currentUser = data.user;
          authRequired = false;
        } else {
          currentUser = null;
        }
        updateUserHeader();
      } catch (e) {
        currentUser = null;
        updateUserHeader();
      }
    }

    function updateUserHeader() {
      const topBox = document.getElementById('topUserHeaderBox');
      const railBox = document.getElementById('railUserHeaderBox');
      
      const userHtml = (!isMultiUser)
        ? '<div class="m3-pill-btn" style="color:var(--md-sys-color-on-surface-variant); cursor:default; height:36px; padding:0 12px; font-size:11.5px;">Yerel Mod</div>'
        : (currentUser
            ? '<div style="display:flex; align-items:center; gap:8px;">' +
                '<span class="m3-pill-btn" style="height:36px; padding:0 12px; font-size:12px; border-color:var(--md-sys-color-primary);">' +
                  '👤 <strong>' + escapeHtml(currentUser.username) + '</strong>' +
                '</span>' +
                '<button class="m3-icon-btn" onclick="handleLogout()" title="Çıkış Yap">' +
                  '<svg class="m3-icon" viewBox="0 0 24 24"><path d="M17 7l-1.41 1.41L18.17 11H8v2h10.17l-2.58 2.58L17 17l5-5zM4 5h8V3H4c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h8v-2H4V5z"/></svg>' +
                '</button>' +
              '</div>'
            : '<button class="m3-pill-btn primary m3-ripple-container" onclick="openAuthModal(\'login\', false)" style="height:36px; padding:0 14px; font-size:12.5px;">Giriş Yap</button>'
          );

      if (topBox) topBox.innerHTML = userHtml;
      if (railBox) {
        if (!isMultiUser) {
          railBox.innerHTML = '';
        } else if (currentUser) {
          railBox.innerHTML = '<button class="m3-icon-btn m3-ripple-container" onclick="handleLogout()" title="' + escapeHtml(currentUser.username) + ' (Çıkış)">' +
            '<svg class="m3-icon" viewBox="0 0 24 24"><path d="M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z"/></svg>' +
          '</button>';
        } else {
          railBox.innerHTML = '<button class="m3-icon-btn m3-ripple-container" onclick="openAuthModal(\'login\', false)" title="Giriş Yap">' +
            '<svg class="m3-icon" viewBox="0 0 24 24"><path d="M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z"/></svg>' +
          '</button>';
        }
      }
    }

    function openAuthModal(mode = 'login', required = false) {
      authRequired = required;
      document.getElementById('authModalClose').style.display = required ? 'none' : 'flex';
      switchAuthMode(mode);
      document.getElementById('authErrorMsg').style.display = 'none';
      document.getElementById('authModal').classList.add('open');
      setTimeout(() => document.getElementById('authUsername').focus(), 120);
    }

    function closeAuthModal() {
      if (authRequired && !currentUser) return;
      document.getElementById('authModal').classList.remove('open');
    }

    function switchAuthMode(mode) {
      currentAuthMode = mode;
      const isLogin = mode === 'login';
      document.getElementById('authTabLogin').classList.toggle('active', isLogin);
      document.getElementById('authTabRegister').classList.toggle('active', !isLogin);
      document.getElementById('authModalTitle').textContent = isLogin ? 'Atlas Girişi' : 'Yeni Hesap Oluştur';
      document.getElementById('authSubmitText').textContent = isLogin ? 'Giriş Yap' : 'Hesap Oluştur ve Başla';
      document.getElementById('authErrorMsg').style.display = 'none';
    }

    async function handleAuthSubmit(e) {
      e.preventDefault();
      const u = document.getElementById('authUsername').value.trim();
      const p = document.getElementById('authPassword').value;
      const errEl = document.getElementById('authErrorMsg');
      errEl.style.display = 'none';

      const endpoint = currentAuthMode === 'login' ? '/api/auth/login' : '/api/auth/register';
      try {
        const res = await fetch(endpoint, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ username: u, password: p })
        });
        const data = await res.json();
        if (!res.ok || data.error) {
          errEl.textContent = data.error || 'İşlem başarısız oldu.';
          errEl.style.display = 'block';
          return;
        }

        if (data.token) {
          authToken = data.token;
          localStorage.setItem('anthology_token', authToken);
        }
        currentUser = data.user;
        authRequired = false;
        updateUserHeader();
        closeAuthModal();
        showToast('Hoş geldiniz, ' + currentUser.username + '!', '👤');
        await loadLibrary();
      } catch (err) {
        errEl.textContent = 'Sunucuya bağlanırken hata oluştu.';
        errEl.style.display = 'block';
      }
    }

    async function handleLogout() {
      try {
        await fetch('/api/auth/logout', { method: 'POST', headers: authHeaders() });
      } catch (e) {}
      authToken = '';
      localStorage.removeItem('anthology_token');
      currentUser = null;
      updateUserHeader();
      showToast('Oturum kapatıldı.', '✓');
      if (isMultiUser) {
        libraryItems = [];
        updateLibraryBadges(0);
        renderLibrary();
        openAuthModal('login', true);
      }
    }

    function openConnectModal() {
      const baseOrigin = getReachableBaseOrigin();
      const vlcCode = document.getElementById('connectVlcCode');
      const davCode = document.getElementById('connectDavCode');
      const vlcTokenBtn = document.getElementById('btnCopyVlcToken');

      if (isMultiUser && currentUser) {
        if (vlcCode) {
          const hostPort = baseOrigin.replace(/^https?:\/\//i, '');
          vlcCode.innerHTML = 'http://<strong style="color:var(--md-sys-color-primary);">' + escapeHtml(currentUser.username) + ':&lt;sifreniz&gt;</strong>@' + hostPort + '/playlist.m3u';
        }
        if (davCode) {
          davCode.innerHTML = baseOrigin + '/dav/<br><span style="font-size:11.5px; color:var(--md-sys-color-on-surface-variant);">' +
            'Kullanıcı: <strong style="color:var(--md-sys-color-primary);">' + escapeHtml(currentUser.username) + '</strong> | Şifre: <strong>(hesap şifreniz)</strong></span>';
        }
        if (vlcTokenBtn) {
          vlcTokenBtn.style.display = authToken ? 'inline-block' : 'none';
        }
      } else {
        if (vlcCode) {
          vlcCode.textContent = baseOrigin + '/playlist.m3u';
        }
        if (davCode) {
          davCode.innerHTML = baseOrigin + '/dav/<br><span style="font-size:11px; color:var(--md-sys-color-on-surface-variant);">(Yerel mod: Kullanıcı adı ve şifre gerekmez)</span>';
        }
        if (vlcTokenBtn) {
          vlcTokenBtn.style.display = 'none';
        }
      }
      document.getElementById('connectModal').classList.add('open');
    }

    function closeConnectModal() {
      document.getElementById('connectModal').classList.remove('open');
    }

    function copyVlcTokenPlaylist() {
      if (!authToken) return;
      const url = getReachableBaseOrigin() + '/playlist.m3u?token=' + encodeURIComponent(authToken);
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(url).then(() => showToast('Tokenli şifresiz VLC linki kopyalandı!', '📋'));
      } else {
        prompt('VLC M3U Adresi:', url);
      }
    }

    function copyEndpointPath(pathSuffix, msg) {
      let txt = getReachableBaseOrigin() + pathSuffix;
      if (isMultiUser && currentUser && pathSuffix === '/playlist.m3u') {
        txt = 'http://' + encodeURIComponent(currentUser.username) + ':sifreniz@' + getReachableBaseOrigin().replace(/^https?:\/\//i, '') + pathSuffix;
      }
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(txt).then(() => showToast(msg, '📋'));
      } else {
        prompt('Aşağıdaki adresi kopyalayın:', txt);
      }
    }

    function openInVLC(streamUrl, title) {
      const ua = navigator.userAgent || '';
      const isAndroid = /Android/i.test(ua);
      const isIOS = /iPad|iPhone|iPod/i.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

      showToast((title || 'Medya') + ' VLC uygulamasında açılıyor...', '▶');

      if (isAndroid) {
        const noScheme = streamUrl.replace(/^https?:\/\//i, '');
        const scheme = streamUrl.startsWith('https://') ? 'https' : 'http';
        const fallbackVlc = 'vlc://' + streamUrl;
        const intentUrl = 'intent://' + noScheme +
          '#Intent;scheme=' + scheme +
          ';type=video/*;package=org.videolan.vlc' +
          (title ? ';S.title=' + encodeURIComponent(title) : '') +
          ';S.browser_fallback_url=' + encodeURIComponent(fallbackVlc) +
          ';end';
        window.location.href = intentUrl;
        return;
      }

      if (isIOS) {
        window.location.href = 'vlc-x-callback://x-callback-url/stream?url=' + encodeURIComponent(streamUrl);
        return;
      }

      window.location.href = 'vlc://' + streamUrl;
    }

    function openFullPlaylistInVLC() {
      let playlistUrl = getReachableBaseOrigin() + '/playlist.m3u';
      if (isMultiUser && authToken) {
        playlistUrl += '?token=' + encodeURIComponent(authToken);
      }
      openInVLC(playlistUrl, 'Atlas Kütüphanesi');
    }

    function playMovieInVLC(itemId) {
      const it = libraryItems.find(x => x.id === itemId);
      if (!it) return;
      const prov = it.selected_provider || 'auto';
      let playUrl = getReachableBaseOrigin() + '/playlist.m3u?id=' + encodeURIComponent(it.id) +
        '&provider=' + encodeURIComponent(prov);
      if (isMultiUser && authToken) {
        playUrl += '&token=' + encodeURIComponent(authToken);
      }
      openInVLC(playUrl, it.title + (it.year ? ' (' + it.year + ')' : ''));
    }

    function playModalCurrentInVLC(provOverride, audioOverride, qualityOverride) {
      if (!activeModalItem) return;
      const it = activeModalItem;
      const s = parseInt(document.getElementById('modalSeason').value || '1', 10);
      const e = parseInt(document.getElementById('modalEpisode').value || '1', 10);
      const prov = provOverride || it.selected_provider || 'auto';
      const audio = audioOverride || 'auto';
      const qual = qualityOverride || 'auto';
      let playUrl = getReachableBaseOrigin() + '/playlist.m3u?id=' + encodeURIComponent(it.id) +
        '&season=' + s + '&episode=' + e +
        '&provider=' + encodeURIComponent(prov) +
        '&audio=' + encodeURIComponent(audio) +
        '&quality=' + encodeURIComponent(qual);
      if (isMultiUser && authToken) {
        playUrl += '&token=' + encodeURIComponent(authToken);
      }
      const label = it.type === 'movie'
        ? it.title
        : (it.title + ' - S' + String(s).padStart(2, '0') + 'E' + String(e).padStart(2, '0'));
      openInVLC(playUrl, label);
    }

    function copyItemM3UPlaylist() {
      if (!activeModalItem) return;
      let url = getReachableBaseOrigin() + '/playlist.m3u?id=' + encodeURIComponent(activeModalItem.id);
      if (isMultiUser && authToken) {
        url += '&token=' + encodeURIComponent(authToken);
      }
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(url).then(() => {
          showToast(activeModalItem.title + ' M3U listesi kopyalandı! VLC Akışlar kısmına yapıştırabilirsiniz.', '📋');
        });
      } else {
        prompt('M3U Oynatma Listesi Adresi:', url);
      }
    }

    function showToast(msg, icon = '✓') {
      const snackbar = document.getElementById('m3Snackbar');
      document.getElementById('snackbarMsg').textContent = msg;
      document.getElementById('snackbarIcon').textContent = icon;
      snackbar.classList.add('show');
      setTimeout(() => snackbar.classList.remove('show'), 2800);
    }

    function switchTab(tab) {
      currentTab = tab;
      
      // Update Rail navigation items
      document.getElementById('railTabSearch').classList.toggle('active', tab === 'search');
      document.getElementById('railTabLibrary').classList.toggle('active', tab === 'library');
      document.getElementById('railTabLive').classList.toggle('active', tab === 'live');
      document.getElementById('railTabProviders').classList.toggle('active', tab === 'providers');

      // Update Bottom navigation items
      document.getElementById('bottomTabSearch').classList.toggle('active', tab === 'search');
      document.getElementById('bottomTabLibrary').classList.toggle('active', tab === 'library');
      document.getElementById('bottomTabLive').classList.toggle('active', tab === 'live');
      document.getElementById('bottomTabProviders').classList.toggle('active', tab === 'providers');

      // Update Tab panes
      document.getElementById('tab-search').classList.toggle('active', tab === 'search');
      document.getElementById('tab-library').classList.toggle('active', tab === 'library');
      document.getElementById('tab-live').classList.toggle('active', tab === 'live');
      document.getElementById('tab-providers').classList.toggle('active', tab === 'providers');

      if (tab === 'library') loadLibrary();
      if (tab === 'live') loadLiveChannels();
      if (tab === 'providers') loadProviders();
    }

    function updateLibraryBadges(count) {
      const str = String(count || 0);
      const railBadge = document.getElementById('railLibCountBadge');
      const bottomBadge = document.getElementById('bottomLibCountBadge');
      if (railBadge) railBadge.textContent = str;
      if (bottomBadge) bottomBadge.textContent = str;
    }

    async function loadLibrary() {
      if (isMultiUser && !currentUser) {
        updateLibraryBadges(0);
        renderLibrary();
        return;
      }
      try {
        const res = await fetch('/api/library', { headers: authHeaders() });
        if (res.status === 401) {
          if (isMultiUser) openAuthModal('login', true);
          return;
        }
        libraryItems = await res.json() || [];
        updateLibraryBadges(libraryItems.length);
        renderLibrary();
      } catch (e) {
        console.error(e);
      }
    }

    function filterLibrary(type, btn) {
      activeFilter = type;
      btn.parentElement.querySelectorAll('.m3-filter-chip').forEach(p => p.classList.remove('active'));
      btn.classList.add('active');
      renderLibrary();
    }

    function renderLibrary() {
      const grid = document.getElementById('libraryGrid');
      let filtered = libraryItems;
      if (activeFilter !== 'all') {
        filtered = libraryItems.filter(it => it.type === activeFilter);
      }

      if (filtered.length === 0) {
        grid.innerHTML = '<div class="m3-empty-state" style="grid-column: 1/-1;">' +
          '<svg class="m3-empty-icon" viewBox="0 0 24 24"><path d="M4 6H2v14c0 1.1.9 2 2 2h14v-2H4V6zm16-4H8c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h12c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm-8 12.5v-9l6 4.5-6 4.5z"/></svg>' +
          '<h3 style="font-size:17px; color:var(--md-sys-color-on-surface);">Kütüphanenizde henüz içerik yok.</h3>' +
          '<p style="font-size:13px;">"Keşfet" sekmesinden arama yaparak dilediğiniz film, dizi ve animeleri ekleyebilirsiniz.</p>' +
        '</div>';
        return;
      }

      grid.innerHTML = filtered.map(it => {
        const badgeClass = it.type === 'anime' ? 'm3-badge-anime' : (it.type === 'series' ? 'm3-badge-series' : 'm3-badge-movie');
        const badgeLabel = it.type === 'anime' ? '⛩️ Anime' : (it.type === 'series' ? '📺 Dizi' : '🎬 Film');
        const poster = it.poster_url || 'https://via.placeholder.com/300x450/131720/8c919d?text=Poster';
        const workingSet = new Set(it.working_providers || []);

        let relevantProvs = [...providerList];
        if (workingSet.size > 0) {
          relevantProvs.sort((a, b) => (workingSet.has(b.id) ? 1 : 0) - (workingSet.has(a.id) ? 1 : 0));
        }

        let provOptions = '<option value="auto">⚡ Otomatik (En Yüksek Kalite)</option>';
        relevantProvs.forEach(p => {
          const selected = (it.selected_provider === p.id) ? 'selected' : '';
          const prefix = workingSet.has(p.id) ? '✓ ' : '';
          const suffix = workingSet.has(p.id) ? ' (Çalışıyor)' : '';
          provOptions += '<option value="' + p.id + '" ' + selected + '>' + prefix + (p.title || p.name) + suffix + '</option>';
        });

        const workInfo = workingSet.size > 0 ? (workingSet.size + ' kaynak doğrulandı') : 'Yayına Hazır';
        const vlcBtn = (it.type === 'movie')
          ? '<button class="m3-card-btn vlc m3-ripple-container" onclick="playMovieInVLC(\'' + it.id + '\')"><svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg><span>▶ VLC\'de Oynat</span></button>'
          : '<button class="m3-card-btn vlc m3-ripple-container" onclick="openSourceFinder(\'' + it.id + '\')"><svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M8 5v14l11-7z"/></svg><span>▶ Bölüm Seç & Oynat</span></button>';

        return '<div class="m3-media-card">' +
          '<div class="m3-poster-box">' +
            '<img class="m3-poster-img" src="' + poster + '" loading="lazy" alt="' + escapeHtml(it.title) + '">' +
            '<div class="m3-poster-scrim"></div>' +
            '<span class="m3-badge-type ' + badgeClass + '">' + badgeLabel + '</span>' +
          '</div>' +
          '<div class="m3-card-body">' +
            '<div>' +
              '<div class="m3-card-title" title="' + escapeHtml(it.title) + '">' + escapeHtml(it.title) + '</div>' +
              '<div class="m3-card-meta"><span>' + (it.year || 'N/A') + '</span> • <span style="color:var(--atlas-success-soft); font-weight:600;">' + workInfo + '</span></div>' +
            '</div>' +
            '<div>' +
              '<label style="font-size:10.5px; color:var(--md-sys-color-on-surface-variant); display:block; margin-bottom:4px;">Oynatma Kaynağı:</label>' +
              '<select class="m3-card-select" onchange="changeProvider(\'' + it.id + '\', this.value)">' +
                provOptions +
              '</select>' +
            '</div>' +
            vlcBtn +
            '<button class="m3-card-btn m3-ripple-container" onclick="openSourceFinder(\'' + it.id + '\')">' +
              '<svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>' +
              '<span>Kaynakları Bul</span>' +
            '</button>' +
            '<button class="m3-card-btn danger m3-ripple-container" onclick="removeFromLibrary(\'' + it.id + '\', \'' + it.title.replace(/'/g, "\\'") + '\')">' +
              '<svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M6 19c0 1.1.9 2 2 2h8c1.1 0 2-.9 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z"/></svg>' +
              '<span>Kütüphaneden Çıkar</span>' +
            '</button>' +
          '</div>' +
        '</div>';
      }).join('');
    }

    function openSourceFinder(itemId) {
      const it = libraryItems.find(x => x.id === itemId);
      if (!it) return;
      activeModalItem = it;
      document.getElementById('modalItemTitle').textContent = it.title + (it.year ? ' (' + it.year + ')' : '');
      const isMovie = (it.type === 'movie');
      document.getElementById('lblSeason').style.display = isMovie ? 'none' : 'inline';
      document.getElementById('modalSeason').style.display = isMovie ? 'none' : 'inline-block';
      document.getElementById('lblEpisode').style.display = isMovie ? 'none' : 'inline';
      document.getElementById('modalEpisode').style.display = isMovie ? 'none' : 'inline-block';
      document.getElementById('modalSeason').value = 1;
      document.getElementById('modalEpisode').value = 1;
      document.getElementById('sourceModal').classList.add('open');
      scanSourcesForModal();
    }

    function closeSourceModal() {
      document.getElementById('sourceModal').classList.remove('open');
      activeModalItem = null;
    }

    async function scanSourcesForModal() {
      if (!activeModalItem) return;
      const it = activeModalItem;
      const s = parseInt(document.getElementById('modalSeason').value || '1', 10);
      const e = parseInt(document.getElementById('modalEpisode').value || '1', 10);
      const listEl = document.getElementById('modalSourceList');
      listEl.innerHTML = '<div class="m3-empty-state"><div style="font-size:24px;">⏳</div><div>Sağlayıcılar eşzamanlı taranıyor ve doğrulanıyor...</div><div style="font-size:12px; color:var(--md-sys-color-on-surface-variant);">Beklemek istemiyorsanız üstteki "▶ Hemen VLC\'de Aç" butonuyla anında izleyebilirsiniz.</div></div>';

      try {
        const u = '/api/sources?type=' + encodeURIComponent(it.type) +
          '&tmdb_id=' + encodeURIComponent(it.tmdb_id) +
          '&title=' + encodeURIComponent(it.title) +
          '&original_title=' + encodeURIComponent(it.original_title || '') +
          '&year=' + encodeURIComponent(it.year || '') +
          '&season=' + s + '&episode=' + e;

        const res = await fetch(u, { headers: authHeaders() });
        const data = await res.json();
        const sources = (data && data.sources) ? data.sources : [];

        if (sources.length === 0) {
          listEl.innerHTML = '<div class="m3-empty-state"><div style="font-size:24px;">⚠️</div><div style="color:var(--md-sys-color-error);">Bu bölüm için şu an aktif bir yayın kaynağı bulunamadı.</div></div>';
          return;
        }

        await loadLibrary();

        const bestQual = sources[0].quality || '1080p';
        let html = '<div class="m3-source-row" style="border-color: rgba(52, 211, 153, 0.4); background: rgba(52, 211, 153, 0.08);">' +
          '<div class="m3-source-row-info">' +
            '<div class="m3-source-row-name">⚡ Otomatik En İyi (Akıllı Öncelik) <span class="m3-status-chip" style="font-size:10px; padding:2px 8px;">' + bestQual + '</span></div>' +
            '<div class="m3-source-row-sub">Orijinal ses ve Türkçe altyazı öncelikli olarak tüm kaynaklar arasından otomatik seçer</div>' +
          '</div>' +
          '<div class="m3-source-row-actions" style="display:flex; flex-wrap:wrap; gap:8px;">' +
            '<button class="m3-pill-btn vlc m3-ripple-container" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="playModalCurrentInVLC(\'auto\', \'sub\')">▶ Altyazılı Aç</button>' +
            '<button class="m3-pill-btn vlc m3-ripple-container" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="playModalCurrentInVLC(\'auto\', \'dub\')">▶ Dublaj Aç</button>' +
            '<button class="m3-pill-btn primary m3-ripple-container" style="height:32px; padding:0 12px; font-size:11.5px;" onclick="selectWorkingProvider(\'' + it.id + '\', \'auto\')">Varsayılan Yap</button>' +
          '</div>' +
        '</div>';

        const grouped = [];
        const groupMap = {};
        sources.forEach(src => {
          if (!groupMap[src.provider_id]) {
            groupMap[src.provider_id] = {
              provider_id: src.provider_id,
              provider_name: src.provider_name,
              variants: []
            };
            grouped.push(groupMap[src.provider_id]);
          }
          groupMap[src.provider_id].variants.push(src);
        });

        grouped.forEach((grp, idx) => {
          const isCurrent = (it.selected_provider === grp.provider_id);
          html += '<div class="m3-source-row" style="flex-direction:column; align-items:stretch; gap:10px;">' +
            '<div style="display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px;">' +
              '<div class="m3-source-row-info">' +
                '<div class="m3-source-row-name">' + (idx + 1) + '. ' + escapeHtml(grp.provider_name) + '</div>' +
              '</div>' +
              '<div style="display:flex; align-items:center; gap:8px;">' +
                '<button class="m3-pill-btn ' + (isCurrent ? '' : 'primary') + ' m3-ripple-container" style="height:30px; padding:0 12px; font-size:11px;" onclick="selectWorkingProvider(\'' + it.id + '\', \'' + grp.provider_id + '\')">' +
                  (isCurrent ? '✓ Seçili Sağlayıcı' : 'Sağlayıcıyı Seç') +
                '</button>' +
              '</div>' +
            '</div>' +
            '<div style="display:flex; flex-direction:column; gap:6px; padding-left:12px; border-left:2px solid var(--md-sys-color-outline-variant);">' +
              grp.variants.map(v => {
                const aLbl = v.audio_label || (v.audio_type === 'dub' ? '🎙️ Türkçe Dublaj' : '💬 Türkçe Altyazı');
                const qList = (v.available_qualities && v.available_qualities.length > 0) ? v.available_qualities : [v.quality];
                const qChips = qList.map(q => {
                  return '<button class="m3-chip m3-ripple-container" style="height:22px; font-size:10px; padding:0 8px; cursor:pointer; background:rgba(245,152,121,0.14); border:1px solid rgba(245,152,121,0.35); color:var(--md-sys-color-primary);" onclick="playModalCurrentInVLC(\'' + grp.provider_id + '\', \'' + v.audio_type + '\', \'' + q + '\')" title="' + escapeHtml(q) + ' çözünürlüğünde VLC\'de Aç">' +
                    escapeHtml(q) +
                  '</button>';
                }).join('');

                return '<div style="display:flex; flex-direction:column; gap:6px; background:rgba(255,255,255,0.03); padding:8px 10px; border-radius:8px;">' +
                  '<div style="display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:6px;">' +
                    '<div style="display:flex; align-items:center; gap:8px;">' +
                      '<span style="font-size:12.5px; font-weight:600; color:var(--md-sys-color-on-surface);">' + escapeHtml(aLbl) + '</span>' +
                      '<span class="m3-status-chip" style="font-size:10px; padding:2px 8px;">' + escapeHtml(v.quality) + ' • ' + escapeHtml(v.format) + '</span>' +
                    '</div>' +
                    '<div style="display:flex; align-items:center; gap:6px;">' +
                      '<button class="m3-pill-btn vlc m3-ripple-container" style="height:28px; padding:0 10px; font-size:11px;" onclick="playModalCurrentInVLC(\'' + grp.provider_id + '\', \'' + v.audio_type + '\')">▶ VLC\'de Aç</button>' +
                      '<button class="m3-pill-btn m3-ripple-container" style="height:28px; padding:0 10px; font-size:11px;" onclick="copyWorkingStreamURL(\'' + grp.provider_id + '\', ' + s + ', ' + e + ', \'' + v.audio_type + '\')">Linki Kopyala</button>' +
                    '</div>' +
                  '</div>' +
                  (qList.length > 1 ? '<div style="display:flex; align-items:center; flex-wrap:wrap; gap:5px; margin-top:2px;"><span style="font-size:10.5px; color:var(--md-sys-color-on-surface-variant); margin-right:4px;">Çözünürlükler:</span>' + qChips + '</div>' : '') +
                '</div>';
              }).join('') +
            '</div>' +
          '</div>';
        });

        listEl.innerHTML = html;
      } catch (err) {
        listEl.innerHTML = '<div class="m3-empty-state"><div style="color:var(--md-sys-color-error);">Tarama sırasında hata oluştu.</div></div>';
      }
    }

    async function selectWorkingProvider(itemId, provId) {
      await changeProvider(itemId, provId);
      await loadLibrary();
      closeSourceModal();
    }

    function copyWorkingStreamURL(provId, s, e, audioType, quality) {
      if (!activeModalItem) return;
      const it = activeModalItem;
      const audio = audioType || 'auto';
      const qual = quality || 'auto';
      const url = getReachableBaseOrigin() + '/stream/resolve?type=' + encodeURIComponent(it.type) +
        '&tmdb_id=' + encodeURIComponent(it.tmdb_id) +
        '&title=' + encodeURIComponent(it.title) +
        '&year=' + encodeURIComponent(it.year || '') +
        '&season=' + s + '&episode=' + e +
        '&provider=' + encodeURIComponent(provId) +
        '&audio=' + encodeURIComponent(audio) +
        '&quality=' + encodeURIComponent(qual);
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(url).then(() => {
          showToast('Doğrulanmış yayın linki kopyalandı! (VLC, IINA, Infuse ile açabilirsiniz)', '▶');
        });
      } else {
        prompt('Yayın Linki:', url);
      }
    }

    const searchInputEl = document.getElementById('searchInput');
    const searchClearBtn = document.getElementById('searchClearBtn');

    searchInputEl.addEventListener('input', (e) => {
      clearTimeout(searchTimeout);
      const q = e.target.value.trim();
      searchClearBtn.style.display = q ? 'flex' : 'none';
      if (!q) {
        lastSearchResults = [];
        document.getElementById('searchResults').innerHTML = '';
        document.getElementById('searchResultCount').textContent = '';
        return;
      }
      searchTimeout = setTimeout(() => doSearch(q), 280);
    });

    function clearSearch() {
      searchInputEl.value = '';
      searchClearBtn.style.display = 'none';
      lastSearchResults = [];
      document.getElementById('searchResults').innerHTML = '';
      document.getElementById('searchResultCount').textContent = '';
      searchInputEl.focus();
    }

    function filterSearchResults(type, btn) {
      activeSearchFilter = type;
      btn.parentElement.querySelectorAll('.m3-filter-chip').forEach(p => p.classList.remove('active'));
      btn.classList.add('active');
      renderSearchResults();
    }

    async function doSearch(query) {
      const resultsContainer = document.getElementById('searchResults');
      resultsContainer.innerHTML = '<div style="grid-column: 1/-1; text-align:center; padding: 48px; color: var(--md-sys-color-on-surface-variant);">' +
        '<div style="font-size:24px; margin-bottom:8px;">⏳</div><div>TMDB taranıyor...</div></div>';
      try {
        const res = await fetch('/api/search?q=' + encodeURIComponent(query));
        lastSearchResults = await res.json() || [];
        renderSearchResults();
      } catch (e) {
        resultsContainer.innerHTML = '<div style="color:var(--md-sys-color-error); padding:24px; text-align:center;">Arama sırasında hata oluştu.</div>';
      }
    }

    function renderSearchResults() {
      const resultsContainer = document.getElementById('searchResults');
      let filtered = lastSearchResults;
      if (activeSearchFilter !== 'all') {
        filtered = lastSearchResults.filter(it => it.type === activeSearchFilter);
      }

      document.getElementById('searchResultCount').textContent = filtered.length + ' sonuç bulundu';

      if (filtered.length === 0) {
        resultsContainer.innerHTML = '<div class="m3-empty-state" style="grid-column: 1/-1;">' +
          '<svg class="m3-empty-icon" viewBox="0 0 24 24"><path d="M15.5 14h-.79l-.28-.27A6.471 6.471 0 0 0 16 9.5 6.5 6.5 0 1 0 9.5 16c1.61 0 3.09-.59 4.23-1.57l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0C7.01 14 5 11.99 5 9.5S7.01 5 9.5 5 14 7.01 14 9.5 11.99 14 9.5 14z"/></svg>' +
          '<h3 style="font-size:16px; color:var(--md-sys-color-on-surface);">Sonuç bulunamadı</h3>' +
          '<p style="font-size:12.5px;">Arama terimini değiştirerek veya filtreyi "Tümü" yaparak tekrar deneyebilirsiniz.</p>' +
        '</div>';
        return;
      }

      resultsContainer.innerHTML = filtered.map(it => {
        const isAdded = libraryItems.some(lib => lib.tmdb_id === it.id);
        const badgeClass = it.type === 'anime' ? 'm3-badge-anime' : (it.type === 'series' ? 'm3-badge-series' : 'm3-badge-movie');
        const badgeLabel = it.type === 'anime' ? '⛩️ Anime' : (it.type === 'series' ? '📺 Dizi' : '🎬 Film');
        const poster = it.poster_url || 'https://via.placeholder.com/300x450/131720/8c919d?text=Poster';
        const rating = it.rating ? '★ ' + it.rating.toFixed(1) : '';

        const actionBtn = isAdded
          ? '<button class="m3-card-btn added">✓ Kütüphanede</button>'
          : '<button class="m3-card-btn add-btn m3-ripple-container" onclick="addToLibrary(' + JSON.stringify(it).replace(/"/g, '&quot;') + ')">' +
              '<svg class="m3-icon" style="width:16px;height:16px;" viewBox="0 0 24 24"><path d="M19 13h-6v6h-2v-6H5v-2h6V5h2v6h6v2z"/></svg>' +
              '<span>Kütüphaneme Ekle</span>' +
            '</button>';

        return '<div class="m3-media-card">' +
          '<div class="m3-poster-box">' +
            '<img class="m3-poster-img" src="' + poster + '" loading="lazy" alt="' + escapeHtml(it.title) + '">' +
            '<div class="m3-poster-scrim"></div>' +
            '<span class="m3-badge-type ' + badgeClass + '">' + badgeLabel + '</span>' +
            (rating ? '<span class="m3-rating-badge">' + rating + '</span>' : '') +
          '</div>' +
          '<div class="m3-card-body">' +
            '<div>' +
              '<div class="m3-card-title" title="' + escapeHtml(it.title) + '">' + escapeHtml(it.title) + '</div>' +
              '<div class="m3-card-meta"><span>' + (it.year || 'N/A') + '</span></div>' +
            '</div>' +
            actionBtn +
          '</div>' +
        '</div>';
      }).join('');
    }

    async function addToLibrary(it) {
      if (isMultiUser && !currentUser) {
        openAuthModal('login', true);
        return;
      }
      try {
        const payload = {
          tmdb_id: it.id,
          title: it.title,
          original_title: it.original_title,
          year: it.year,
          type: it.type,
          poster_url: it.poster_url,
          backdrop_url: it.backdrop_url,
          overview: it.overview,
          selected_provider: 'auto'
        };
        const res = await fetch('/api/library/add', {
          method: 'POST',
          headers: authHeaders(),
          body: JSON.stringify(payload)
        });
        if (res.status === 401) {
          openAuthModal('login', true);
          return;
        }
        if (res.ok) {
          showToast(it.title + ' kütüphanenize eklendi!', '✓');
          await loadLibrary();
          renderSearchResults();
        }
      } catch (e) {
        showToast('Ekleme başarısız!', '✕');
      }
    }

    async function removeFromLibrary(id, title) {
      if (isMultiUser && !currentUser) {
        openAuthModal('login', true);
        return;
      }
      try {
        const res = await fetch('/api/library/remove', {
          method: 'POST',
          headers: authHeaders(),
          body: JSON.stringify({ id: id })
        });
        if (res.status === 401) {
          openAuthModal('login', true);
          return;
        }
        if (res.ok) {
          showToast(title + ' kütüphaneden çıkarıldı.', '✓');
          await loadLibrary();
        }
      } catch (e) {
        showToast('Silme başarısız!', '✕');
      }
    }

    async function changeProvider(id, prov) {
      if (isMultiUser && !currentUser) {
        openAuthModal('login', true);
        return;
      }
      try {
        const res = await fetch('/api/library/provider', {
          method: 'POST',
          headers: authHeaders(),
          body: JSON.stringify({ id: id, provider: prov })
        });
        if (res.status === 401) {
          openAuthModal('login', true);
          return;
        }
        showToast('Varsayılan oynatma kaynağı güncellendi: ' + prov, '⚡');
      } catch (e) {
        console.error(e);
      }
    }

    async function loadProviders() {
      const grid = document.getElementById('providersGrid');
      grid.innerHTML = '<div style="grid-column: 1/-1; text-align:center; padding: 48px; color:var(--md-sys-color-on-surface-variant);">' +
        '<div style="font-size:24px; margin-bottom:8px;">⏳</div><div>Sağlayıcılar taranıyor...</div></div>';
      try {
        const res = await fetch('/api/providers');
        providerList = await res.json() || [];
        grid.innerHTML = providerList.map(p => {
          const title = p.title || p.name;
          const icon = p.icon || '⚡';
          const domain = p.domain || '';
          const hasFavicon = domain && !domain.includes('github.com');
          const faviconUrl = hasFavicon ? 'https://www.google.com/s2/favicons?domain=' + encodeURIComponent(domain) + '&sz=64' : '';

          let logoHtml = '';
          if (hasFavicon) {
            logoHtml = '<div class="m3-provider-logo-box">' +
              '<img class="m3-provider-logo-img" src="' + faviconUrl + '" alt="' + escapeHtml(title) + '" ' +
                'onload="this.style.display=\'block\'; if(this.nextElementSibling) this.nextElementSibling.style.display=\'none\';" ' +
                'onerror="this.style.display=\'none\'; if(this.nextElementSibling) this.nextElementSibling.style.display=\'flex\';">' +
              '<div style="display:none; font-size:18px;">' + icon + '</div>' +
            '</div>';
          } else {
            logoHtml = '<div class="m3-provider-logo-box"><div style="font-size:18px;">' + icon + '</div></div>';
          }

          const domainText = domain ? domain : p.id;

          return '<div class="m3-provider-card">' +
            logoHtml +
            '<div class="m3-provider-info">' +
              '<div class="m3-provider-name" title="' + escapeHtml(title) + '">' + escapeHtml(title) + '</div>' +
              '<div class="m3-provider-meta">' +
                '<span class="m3-provider-cat-tag">' + p.category + '</span>' +
                '<span>•</span>' +
                '<span title="' + domainText + '">' + domainText + '</span>' +
              '</div>' +
            '</div>' +
            '<span class="m3-status-chip" style="font-size:10px; padding:2px 8px;">AKTİF</span>' +
          '</div>';
        }).join('');
      } catch (e) {
        grid.innerHTML = '<div style="color:var(--md-sys-color-error); padding:24px; text-align:center;">Sağlayıcılar yüklenemedi.</div>';
      }
    }

    let liveChannels = [];
    let liveGroups = [];
    let activeLiveGroup = 'all';
    let showHiddenLive = false;
    let livePrefsMeta = { hidden_count: 0, favorite_count: 0, renamed_count: 0 };
    let editingChannelId = '';
    let liveHlsInstance = null;
    let extraSourcesState = { config: null, stats: null, presets: [], epg_regions: [], epg_status: null, scheduler: null, prefs: null };
    let extraSourcesBusy = false;
    let liveHealthSummary = null;
    let liveChannelHealth = {};
    let liveHealthPollTimer = null;

    const PRESET_META = {
      iptv_org_tr: { title: 'iptv-org · Turkey', sub: 'streams/tr.m3u — açık Türkçe FTA yayınları ve yedekler' },
      freetv_tr: { title: 'Free-TV · Turkey', sub: 'playlist_turkey.m3u8 — resmi TRT yayınları' },
      freetv_az: { title: 'Free-TV · Azerbaijan', sub: 'playlist_azerbaijan.m3u8 — CBC Sport, AZTV, İctimai TV' },
      iptv_org_az: { title: 'iptv-org · Azerbaijan', sub: 'streams/az.m3u — ek Azerbaycan FTA yayınları' },
      iptv_org_cy: { title: 'iptv-org · Cyprus', sub: 'streams/cy.m3u — BRT ve Kıbrıs FTA yayınları' },
      freetv_bg: { title: 'Free-TV · Bulgaria', sub: 'playlist_bulgaria.m3u8 — BNT 1–4, City TV, Euronews BG, TV1' }
    };

    async function loadLiveChannels(forceReload = false) {
      const grid = document.getElementById('liveChannelsGrid');
      if (!forceReload && liveChannels.length > 0) {
        renderLiveChannels();
        return;
      }
      grid.innerHTML = '<div style="grid-column:1/-1; text-align:center; padding:48px; color:var(--md-sys-color-on-surface-variant);">⏳ Canlı TV kanalları yükleniyor...</div>';
      try {
        const res = await fetch('/api/live/channels' + (showHiddenLive ? '?include_hidden=1' : ''), { headers: authHeaders() });
        const data = await res.json();
        liveChannels = (data && data.channels) ? data.channels : [];
        liveGroups = (data && data.groups) ? data.groups : [];
        livePrefsMeta = {
          hidden_count: (data && data.hidden_count) || 0,
          favorite_count: (data && data.favorite_count) || 0,
          renamed_count: (data && data.renamed_count) || 0
        };
        if (activeLiveGroup !== 'all' && activeLiveGroup !== '__fav__' && !liveGroups.some(g => g.name === activeLiveGroup)) {
          activeLiveGroup = 'all';
        }
        renderLiveGroupChips();
        renderLiveChannels();
        refreshLiveSummaryData();
      } catch (e) {
        grid.innerHTML = '<div style="grid-column:1/-1; color:var(--md-sys-color-error); padding:24px; text-align:center;">Canlı TV listesi yüklenemedi.</div>';
      }
    }

    async function refreshLiveSummaryData() {
      try {
        const [esRes, hRes] = await Promise.all([
          fetch('/api/live/extra-sources', { headers: authHeaders() }),
          fetch('/api/live/health', { headers: authHeaders() })
        ]);
        if (esRes.ok) {
          const esData = await esRes.json();
          extraSourcesState = {
            config: esData.config || null,
            stats: esData.stats || null,
            presets: esData.presets || [],
            epg_regions: esData.epg_regions || [],
            epg_status: esData.epg_status || null,
            scheduler: esData.scheduler || null,
            prefs: esData.prefs || null
          };
        }
        if (hRes.ok) {
          const hData = await hRes.json();
          liveHealthSummary = hData.summary || null;
          liveChannelHealth = hData.channel_health || {};
          if (liveHealthSummary && liveHealthSummary.running) {
            scheduleLiveHealthPoll();
          }
        }
        renderLiveSummaryBar();
        if (liveChannels.length > 0) renderLiveChannels();
      } catch (e) {}
    }

    function renderLiveSummaryBar() {
      const bar = document.getElementById('liveSummaryBar');
      const btn = document.getElementById('liveHealthCheckBtn');
      if (!bar) return;
      const parts = [];
      const st = extraSourcesState.stats;
      if (st && (st.extra_backups > 0 || st.extra_channels > 0 || st.active_sources > 0)) {
        parts.push('<span class="atlas-tag accent" style="cursor:pointer;" onclick="openExtraSourcesModal()">+' + (st.extra_backups || 0) + ' yedek • +' + (st.extra_channels || 0) + ' kanal</span>');
      }
      const hs = liveHealthSummary;
      if (hs && hs.running) {
        const prog = hs.total > 0 ? (hs.checked + '/' + hs.total) : 'hazırlanıyor...';
        parts.push('<span class="atlas-tag accent">⏳ Akışlar kontrol ediliyor: ' + prog + '</span>');
        if (btn) {
          btn.disabled = true;
          btn.innerHTML = '<span>⏳ Taranıyor (' + prog + ')</span>';
        }
      } else {
        if (btn) {
          btn.disabled = false;
          btn.innerHTML = '<span>🩺 Sağlık Kontrolü</span>';
        }
        if (hs && (hs.ok_count > 0 || hs.geo_count > 0 || hs.dead_count > 0)) {
          parts.push('<span class="atlas-tag ok">✓ ' + hs.ok_count + ' aktif</span>');
          if (hs.geo_count > 0) parts.push('<span class="atlas-tag geo">🌐 ' + hs.geo_count + ' bölge kısıtlı</span>');
          if (hs.dead_count > 0) parts.push('<span class="atlas-tag dead">✕ ' + hs.dead_count + ' çevrimdışı</span>');
        }
      }
      if (parts.length > 0) {
        bar.style.display = 'flex';
        bar.innerHTML = parts.join('');
      } else {
        bar.style.display = 'none';
      }
    }

    function scheduleLiveHealthPoll() {
      if (liveHealthPollTimer) return;
      liveHealthPollTimer = setInterval(async () => {
        try {
          const res = await fetch('/api/live/health', { headers: authHeaders() });
          if (!res.ok) return;
          const data = await res.json();
          liveHealthSummary = data.summary || null;
          liveChannelHealth = data.channel_health || {};
          renderLiveSummaryBar();
          if (liveChannels.length > 0) renderLiveChannels();
          if (!liveHealthSummary || !liveHealthSummary.running) {
            clearInterval(liveHealthPollTimer);
            liveHealthPollTimer = null;
            if (liveHealthSummary) {
              showToast('Sağlık kontrolü tamamlandı: ' + liveHealthSummary.ok_count + ' aktif, ' + liveHealthSummary.dead_count + ' çevrimdışı');
            }
          }
        } catch (e) {}
      }, 2500);
    }

    async function triggerLiveHealthCheck() {
      try {
        const res = await fetch('/api/live/health/check?force=1', { method: 'POST', headers: authHeaders() });
        const data = await res.json();
        liveHealthSummary = data.summary || null;
        renderLiveSummaryBar();
        scheduleLiveHealthPoll();
        showToast('Arka plan akış sağlık kontrolü başlatıldı', '🩺');
      } catch (e) {
        showToast('Sağlık kontrolü başlatılamadı', '⚠');
      }
    }

    async function openExtraSourcesModal() {
      document.getElementById('extraSourcesModal').classList.add('open');
      try {
        const res = await fetch('/api/live/extra-sources', { headers: authHeaders() });
        if (res.ok) {
          const data = await res.json();
          extraSourcesState = {
            config: data.config || { include_new_channels: true, enabled_builtins: [], custom_sources: [], enabled_epg_regions: [], custom_epg_urls: [], auto_refresh_hours: 12, auto_health_check: false },
            stats: data.stats || null,
            presets: data.presets || [],
            epg_regions: data.epg_regions || [],
            epg_status: data.epg_status || null,
            scheduler: data.scheduler || null,
            prefs: data.prefs || null
          };
          renderExtraSourcesModal();
          renderLiveSummaryBar();
        }
      } catch (e) {
        showToast('Akış listeleri yüklenemedi', '⚠');
      }
    }

    function closeExtraSourcesModal() {
      document.getElementById('extraSourcesModal').classList.remove('open');
    }

    function formatSourceResultBadge(r) {
      if (!r) return '';
      if (r.error) {
        return '<div style="margin-top:4px;"><span class="atlas-tag dead">Hata: ' + escapeHtml(r.error) + '</span></div>';
      }
      if (r.updated_at > 0) {
        let out = '<div style="margin-top:4px; display:flex; gap:6px; flex-wrap:wrap;">' +
          '<span class="atlas-tag ' + ((r.backups_added > 0 || r.channels_added > 0) ? 'ok' : '') + '">+' + (r.backups_added || 0) + ' yedek • +' + (r.channels_added || 0) + ' kanal</span>';
        if (r.from_cache) out += '<span class="atlas-tag geo">Önbellek</span>';
        out += '</div>';
        return out;
      }
      return '';
    }

    function renderExtraSourcesModal() {
      const cfg = extraSourcesState.config || { include_new_channels: true, enabled_builtins: [], custom_sources: [] };
      const st = extraSourcesState.stats;
      const presets = extraSourcesState.presets || [];
      const resultsById = {};
      if (st && Array.isArray(st.sources)) {
        st.sources.forEach(s => { resultsById[s.id] = s; });
      }

      document.getElementById('esKpiBase').textContent = (st && st.total_channels > 0) ? String(st.base_channels) : '—';
      document.getElementById('esKpiMirrors').textContent = (st && st.total_channels > 0) ? ('+' + st.extra_backups) : '—';
      document.getElementById('esKpiExtra').textContent = (st && st.total_channels > 0) ? ('+' + st.extra_channels) : '—';
      const incEl = document.getElementById('esIncludeNewToggle');
      if (incEl) {
        incEl.checked = !!cfg.include_new_channels;
        incEl.disabled = extraSourcesBusy;
      }
      const reloadBtn = document.getElementById('esReloadBtn');
      if (reloadBtn) {
        reloadBtn.disabled = extraSourcesBusy;
        reloadBtn.innerHTML = extraSourcesBusy ? '<span>⏳ Yenileniyor...</span>' : '<span>↻ Listeleri Yenile</span>';
      }

      const enabledSet = new Set(cfg.enabled_builtins || []);
      const bEl = document.getElementById('esBuiltinsList');
      bEl.innerHTML = presets.map(p => {
        const meta = PRESET_META[p.id] || { title: p.name || p.id, sub: p.url || '' };
        const on = enabledSet.has(p.id);
        const badge = on ? formatSourceResultBadge(resultsById[p.id]) : '';
        return '<div class="atlas-src-row">' +
          '<div class="atlas-src-meta">' +
            '<div class="atlas-src-name">' + escapeHtml(meta.title) + '</div>' +
            '<div class="atlas-src-sub" title="' + escapeHtml(meta.sub) + '">' + escapeHtml(meta.sub) + '</div>' +
            badge +
          '</div>' +
          '<label class="atlas-switch">' +
            '<input type="checkbox" ' + (on ? 'checked ' : '') + (extraSourcesBusy ? 'disabled ' : '') + 'data-pid="' + escapeHtml(p.id) + '" onchange="toggleBuiltinExtra(this.dataset.pid, this.checked)">' +
            '<span class="atlas-slider"></span>' +
          '</label>' +
        '</div>';
      }).join('');

      const custom = cfg.custom_sources || [];
      const cEl = document.getElementById('esCustomList');
      if (custom.length === 0) {
        cEl.innerHTML = '<div style="font-size:12px; color:var(--md-sys-color-on-surface-variant); padding:8px 2px;">Henüz özel liste eklenmedi.</div>';
      } else {
        cEl.innerHTML = custom.map(s => {
          const sub = s.kind === 'file' ? ('Yerel dosya • ' + (s.file_name || '')) : (s.url || '');
          const badge = s.enabled ? formatSourceResultBadge(resultsById[s.id]) : '';
          return '<div class="atlas-src-row">' +
            '<div class="atlas-src-meta">' +
              '<div class="atlas-src-name">' + (s.kind === 'file' ? '📄 ' : '🔗 ') + escapeHtml(s.name || s.id) + '</div>' +
              '<div class="atlas-src-sub" style="font-family:monospace;" title="' + escapeHtml(sub) + '">' + escapeHtml(sub) + '</div>' +
              badge +
            '</div>' +
            '<div style="display:flex; align-items:center; gap:8px;">' +
              '<label class="atlas-switch">' +
                '<input type="checkbox" ' + (s.enabled ? 'checked ' : '') + (extraSourcesBusy ? 'disabled ' : '') + 'data-cid="' + escapeHtml(s.id) + '" onchange="toggleCustomExtra(this.dataset.cid, this.checked)">' +
                '<span class="atlas-slider"></span>' +
              '</label>' +
              '<button class="m3-card-btn danger" style="padding:6px 8px; min-width:auto;" ' + (extraSourcesBusy ? 'disabled ' : '') + 'data-cid="' + escapeHtml(s.id) + '" data-cname="' + escapeHtml(s.name || s.id) + '" onclick="deleteCustomExtra(this.dataset.cid, this.dataset.cname)" title="Listeyi kaldır">🗑</button>' +
            '</div>' +
          '</div>';
        }).join('');
      }

      // Auto-refresh schedule controls
      const curHours = Number(cfg.auto_refresh_hours || 0);
      document.querySelectorAll('#esSchedChips button').forEach(btn => {
        btn.classList.toggle('active', Number(btn.dataset.hours) === curHours);
        btn.disabled = extraSourcesBusy;
      });
      const ahEl = document.getElementById('esAutoHealthToggle');
      if (ahEl) {
        ahEl.checked = !!cfg.auto_health_check;
        ahEl.disabled = extraSourcesBusy || curHours === 0;
      }
      const schedInfo = document.getElementById('esSchedInfo');
      const sc = extraSourcesState.scheduler;
      if (schedInfo) {
        if (curHours === 0) {
          schedInfo.textContent = 'Otomatik yenileme kapalı.';
        } else if (sc && sc.next_run_at > 0) {
          schedInfo.textContent = 'Sonraki yenileme: ' + new Date(sc.next_run_at * 1000).toLocaleString();
        } else {
          schedInfo.textContent = 'Her ' + curHours + ' saatte bir listeler ve EPG otomatik güncellenir.';
        }
      }

      // Regional EPG (TR + AZ/BG/CY + custom XMLTV URLs)
      const epgSt = extraSourcesState.epg_status;
      const epgTag = document.getElementById('esEpgStatusTag');
      if (epgTag) {
        if (epgSt && epgSt.channels_matched > 0) {
          epgTag.textContent = '✓ ' + epgSt.channels_matched + ' kanal • ' + (epgSt.total_programmes || 0) + ' program';
        } else {
          epgTag.textContent = 'EPG henüz yüklenmedi';
        }
      }
      const manualRegions = new Set(cfg.enabled_epg_regions || []);
      const autoRegions = new Set();
      if (enabledSet.has('freetv_az') || enabledSet.has('iptv_org_az')) autoRegions.add('az');
      if (enabledSet.has('freetv_bg')) autoRegions.add('bg');
      if (enabledSet.has('iptv_org_cy')) autoRegions.add('cy');
      const regRow = document.getElementById('esEpgRegionsRow');
      if (regRow) {
        let rHtml = '<span class="atlas-tag ok">TR (Her zaman açık)</span>';
        const regionDefs = [
          { code: 'az', label: 'AZ · Azerbaycan' },
          { code: 'bg', label: 'BG · Bulgaristan' },
          { code: 'cy', label: 'CY · Kıbrıs' }
        ];
        regionDefs.forEach(rd => {
          const isAuto = autoRegions.has(rd.code);
          const isOn = isAuto || manualRegions.has(rd.code);
          rHtml += '<button class="m3-filter-chip ' + (isOn ? 'active' : '') + '" ' + (extraSourcesBusy ? 'disabled ' : '') + 'data-reg="' + rd.code + '" onclick="toggleEpgRegionFromWeb(this.dataset.reg)"><span>' + escapeHtml(rd.label) + (isAuto ? ' (Oto)' : '') + '</span></button>';
        });
        regRow.innerHTML = rHtml;
      }
      const cEpgEl = document.getElementById('esCustomEpgList');
      const cEpgUrls = cfg.custom_epg_urls || [];
      if (cEpgEl) {
        cEpgEl.innerHTML = cEpgUrls.map((u, idx) =>
          '<div style="display:flex; align-items:center; justify-content:space-between; gap:8px; padding:4px 0;">' +
            '<span class="atlas-src-sub" style="font-family:monospace; flex:1;" title="' + escapeHtml(u) + '">📺 ' + escapeHtml(u) + '</span>' +
            '<button class="m3-card-btn danger" style="padding:4px 7px; min-width:auto;" ' + (extraSourcesBusy ? 'disabled ' : '') + 'onclick="removeCustomEpgUrlFromWeb(' + idx + ')">✕</button>' +
          '</div>'
        ).join('');
      }

      // Channel prefs summary
      const pf = extraSourcesState.prefs || livePrefsMeta;
      const pfEl = document.getElementById('esPrefsSummary');
      if (pfEl) {
        pfEl.textContent = '★ ' + (pf.favorite_count || 0) + ' favori • 👁 ' + (pf.hidden_count || 0) + ' gizli • ✏ ' + (pf.renamed_count || 0) + ' yeniden adlandırılmış';
      }
    }

    async function saveExtraSourcesConfig(nextCfg, toastMsg) {
      extraSourcesBusy = true;
      renderExtraSourcesModal();
      try {
        const res = await fetch('/api/live/extra-sources', {
          method: 'PUT',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify(nextCfg)
        });
        const data = await res.json();
        if (!res.ok) {
          showToast(data.error || 'Ayarlar kaydedilemedi', '⚠');
          return;
        }
        extraSourcesState = {
          config: data.config || nextCfg,
          stats: data.stats || extraSourcesState.stats,
          presets: data.presets || extraSourcesState.presets,
          epg_regions: data.epg_regions || extraSourcesState.epg_regions,
          epg_status: data.epg_status || extraSourcesState.epg_status,
          scheduler: data.scheduler || extraSourcesState.scheduler,
          prefs: data.prefs || extraSourcesState.prefs
        };
        if (toastMsg) showToast(toastMsg);
        await loadLiveChannels(true);
      } catch (e) {
        showToast('Bağlantı hatası', '⚠');
      } finally {
        extraSourcesBusy = false;
        renderExtraSourcesModal();
        renderLiveSummaryBar();
      }
    }

    function cloneExtraCfg() {
      const c = extraSourcesState.config || { include_new_channels: true, enabled_builtins: [], custom_sources: [], enabled_epg_regions: [], custom_epg_urls: [], auto_refresh_hours: 12, auto_health_check: false };
      return {
        include_new_channels: !!c.include_new_channels,
        enabled_builtins: (c.enabled_builtins || []).slice(),
        custom_sources: (c.custom_sources || []).map(x => Object.assign({}, x)),
        enabled_epg_regions: (c.enabled_epg_regions || []).slice(),
        custom_epg_urls: (c.custom_epg_urls || []).slice(),
        auto_refresh_hours: Number(c.auto_refresh_hours || 0),
        auto_health_check: !!c.auto_health_check
      };
    }

    function setAutoRefreshHoursFromWeb(hours) {
      const cfg = cloneExtraCfg();
      cfg.auto_refresh_hours = hours;
      saveExtraSourcesConfig(cfg, hours > 0 ? ('Otomatik yenileme: ' + hours + ' saat') : 'Otomatik yenileme kapatıldı');
    }

    function setAutoHealthCheckFromWeb(checked) {
      const cfg = cloneExtraCfg();
      cfg.auto_health_check = !!checked;
      saveExtraSourcesConfig(cfg);
    }

    function toggleEpgRegionFromWeb(code) {
      const cfg = cloneExtraCfg();
      const set = new Set(cfg.enabled_epg_regions || []);
      if (set.has(code)) set.delete(code);
      else set.add(code);
      cfg.enabled_epg_regions = Array.from(set);
      saveExtraSourcesConfig(cfg, 'EPG bölgesi güncellendi: ' + code.toUpperCase());
    }

    function addCustomEpgUrlFromWeb() {
      const el = document.getElementById('esCustomEpgUrl');
      const raw = (el.value || '').trim();
      if (!/^https?:\/\/\S+$/i.test(raw)) {
        showToast('Geçerli bir http:// veya https:// XMLTV adresi girin', '⚠');
        return;
      }
      const cfg = cloneExtraCfg();
      if (cfg.custom_epg_urls.some(u => u.toLowerCase() === raw.toLowerCase())) {
        showToast('Bu EPG adresi zaten ekli', '⚠');
        return;
      }
      cfg.custom_epg_urls.push(raw);
      el.value = '';
      saveExtraSourcesConfig(cfg, 'Özel EPG kaynağı eklendi');
    }

    function removeCustomEpgUrlFromWeb(idx) {
      const cfg = cloneExtraCfg();
      cfg.custom_epg_urls.splice(idx, 1);
      saveExtraSourcesConfig(cfg, 'EPG kaynağı kaldırıldı');
    }

    async function refreshEpgFromWeb() {
      const btn = document.getElementById('esEpgRefreshBtn');
      if (btn) { btn.disabled = true; btn.textContent = '⏳ Güncelleniyor...'; }
      try {
        const res = await fetch('/api/live/epg/refresh', { method: 'POST', headers: authHeaders() });
        const data = await res.json();
        if (res.ok && data.epg) {
          extraSourcesState.epg_status = data.epg;
          renderExtraSourcesModal();
          showToast('EPG güncellendi: ' + data.epg.channels_matched + ' kanal');
        }
      } catch (e) {
        showToast('EPG güncellenemedi', '⚠');
      } finally {
        if (btn) { btn.disabled = false; btn.textContent = '↻ EPG Yenile'; }
      }
    }

    async function runBulkChannelPref(action) {
      try {
        const res = await fetch('/api/live/prefs/bulk', {
          method: 'POST',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify({ action: action })
        });
        const data = await res.json();
        if (res.ok) {
          extraSourcesState.prefs = data.summary || extraSourcesState.prefs;
          showToast((data.affected || 0) + ' kanal güncellendi');
          await loadLiveChannels(true);
          renderExtraSourcesModal();
        }
      } catch (e) {
        showToast('Toplu işlem başarısız', '⚠');
      }
    }

    async function restoreBackupFromWeb(input) {
      const file = input.files && input.files[0];
      input.value = '';
      if (!file) return;
      const text = await file.text();
      extraSourcesBusy = true;
      renderExtraSourcesModal();
      try {
        const res = await fetch('/api/backup/restore', {
          method: 'POST',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: text
        });
        const data = await res.json();
        if (!res.ok) {
          showToast(data.error || 'Geri yükleme başarısız', '⚠');
          return;
        }
        extraSourcesState.config = data.config || extraSourcesState.config;
        extraSourcesState.stats = data.stats || extraSourcesState.stats;
        extraSourcesState.scheduler = data.scheduler || extraSourcesState.scheduler;
        extraSourcesState.prefs = data.prefs || extraSourcesState.prefs;
        showToast('Yedek başarıyla geri yüklendi');
        await loadLiveChannels(true);
        await loadLibrary();
      } catch (e) {
        showToast('Yedek dosyası okunamadı', '⚠');
      } finally {
        extraSourcesBusy = false;
        renderExtraSourcesModal();
      }
    }

    async function toggleShowHiddenLive() {
      showHiddenLive = !showHiddenLive;
      await loadLiveChannels(true);
    }

    async function quickToggleChannelPref(channelId, field) {
      const ch = liveChannels.find(c => c.id === channelId);
      if (!ch) return;
      const pref = {
        hidden: field === 'hidden' ? !ch.hidden : !!ch.hidden,
        favorite: field === 'favorite' ? !ch.favorite : !!ch.favorite,
        custom_name: ch.custom_name || '',
        custom_group: ch.custom_group || ''
      };
      try {
        const res = await fetch('/api/live/prefs/' + encodeURIComponent(channelId), {
          method: 'PUT',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify(pref)
        });
        if (res.ok) {
          await loadLiveChannels(true);
          showToast(field === 'favorite' ? (pref.favorite ? 'Favorilere eklendi ★' : 'Favorilerden çıkarıldı') : (pref.hidden ? 'Kanal gizlendi' : 'Kanal görünür yapıldı'));
        }
      } catch (e) {
        showToast('Tercih kaydedilemedi', '⚠');
      }
    }

    function openEditChannelModal(channelId) {
      const ch = liveChannels.find(c => c.id === channelId);
      if (!ch) return;
      editingChannelId = channelId;
      const origName = ch.original_name || ch.name;
      const origGroup = ch.original_group || ch.clean_group;
      document.getElementById('ecOrigInfo').textContent = 'Orijinal: ' + origName + ' (' + origGroup + ') • ID: ' + ch.id;
      document.getElementById('ecCustomName').value = ch.custom_name || '';
      document.getElementById('ecCustomGroup').value = ch.custom_group || '';
      document.getElementById('ecFav').checked = !!ch.favorite;
      document.getElementById('ecHidden').checked = !!ch.hidden;
      document.getElementById('editChannelModal').classList.add('open');
    }

    function closeEditChannelModal() {
      document.getElementById('editChannelModal').classList.remove('open');
      editingChannelId = '';
    }

    async function saveEditingChannelPref() {
      if (!editingChannelId) return;
      const pref = {
        custom_name: (document.getElementById('ecCustomName').value || '').trim(),
        custom_group: (document.getElementById('ecCustomGroup').value || '').trim(),
        favorite: !!document.getElementById('ecFav').checked,
        hidden: !!document.getElementById('ecHidden').checked
      };
      try {
        const res = await fetch('/api/live/prefs/' + encodeURIComponent(editingChannelId), {
          method: 'PUT',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify(pref)
        });
        if (res.ok) {
          closeEditChannelModal();
          await loadLiveChannels(true);
          showToast('Kanal güncellendi');
        }
      } catch (e) {
        showToast('Kaydedilemedi', '⚠');
      }
    }

    async function resetEditingChannelPref() {
      if (!editingChannelId) return;
      try {
        const res = await fetch('/api/live/prefs/' + encodeURIComponent(editingChannelId), {
          method: 'DELETE',
          headers: authHeaders()
        });
        if (res.ok) {
          closeEditChannelModal();
          await loadLiveChannels(true);
          showToast('Kanal varsayılana sıfırlandı');
        }
      } catch (e) {
        showToast('Sıfırlanamadı', '⚠');
      }
    }

    function toggleIncludeNewExtra(checked) {
      const cfg = cloneExtraCfg();
      cfg.include_new_channels = !!checked;
      saveExtraSourcesConfig(cfg);
    }

    function toggleBuiltinExtra(id, checked) {
      const cfg = cloneExtraCfg();
      const list = cfg.enabled_builtins.filter(x => x !== id);
      if (checked) list.push(id);
      cfg.enabled_builtins = list;
      saveExtraSourcesConfig(cfg);
    }

    function deriveLabelFromUrl(rawUrl) {
      try {
        const u = new URL(rawUrl);
        const seg = (u.pathname || '').replace(/\/+$/, '').split('/').pop() || '';
        const clean = seg.replace(/\.m3u8?$/i, '');
        return clean || u.hostname || 'Özel M3U';
      } catch (e) {
        return 'Özel M3U';
      }
    }

    function addCustomExtraUrl() {
      const nameEl = document.getElementById('esCustomName');
      const urlEl = document.getElementById('esCustomUrl');
      const rawUrl = (urlEl.value || '').trim();
      if (!/^https?:\/\/\S+$/i.test(rawUrl)) {
        showToast('Geçerli bir http:// veya https:// liste adresi girin', '⚠');
        return;
      }
      const cfg = cloneExtraCfg();
      if (cfg.custom_sources.some(s => s.kind === 'url' && (s.url || '').toLowerCase() === rawUrl.toLowerCase())) {
        showToast('Bu liste adresi zaten ekli', '⚠');
        return;
      }
      const label = (nameEl.value || '').trim() || deriveLabelFromUrl(rawUrl);
      const id = 'url_' + Math.random().toString(16).slice(2, 12);
      cfg.custom_sources.push({ id: id, name: label, kind: 'url', url: rawUrl, file_name: '', enabled: true });
      nameEl.value = '';
      urlEl.value = '';
      saveExtraSourcesConfig(cfg, 'Liste eklendi: ' + label);
    }

    function toggleCustomExtra(id, checked) {
      const cfg = cloneExtraCfg();
      cfg.custom_sources = cfg.custom_sources.map(s => s.id === id ? Object.assign({}, s, { enabled: !!checked }) : s);
      saveExtraSourcesConfig(cfg);
    }

    async function deleteCustomExtra(id, name) {
      extraSourcesBusy = true;
      renderExtraSourcesModal();
      try {
        const res = await fetch('/api/live/extra-sources/' + encodeURIComponent(id), {
          method: 'DELETE',
          headers: authHeaders()
        });
        const data = await res.json();
        if (!res.ok) {
          showToast(data.error || 'Liste kaldırılamadı', '⚠');
          return;
        }
        extraSourcesState = {
          config: data.config || extraSourcesState.config,
          stats: data.stats || extraSourcesState.stats,
          presets: data.presets || extraSourcesState.presets
        };
        showToast('Liste kaldırıldı: ' + name);
        await loadLiveChannels(true);
      } catch (e) {
        showToast('Liste kaldırılamadı', '⚠');
      } finally {
        extraSourcesBusy = false;
        renderExtraSourcesModal();
        renderLiveSummaryBar();
      }
    }

    async function uploadCustomExtraFile(input) {
      const file = input.files && input.files[0];
      input.value = '';
      if (!file) return;
      if (file.size > 6 * 1024 * 1024) {
        showToast('Dosya 6 MB sınırından büyük', '⚠');
        return;
      }
      const text = await file.text();
      if (!/#EXTINF/i.test(text)) {
        showToast('Geçerli #EXTINF M3U kayıtları bulunamadı', '⚠');
        return;
      }
      const nameEl = document.getElementById('esCustomName');
      const label = (nameEl.value || '').trim() || file.name;
      extraSourcesBusy = true;
      renderExtraSourcesModal();
      try {
        const res = await fetch('/api/live/extra-sources/upload', {
          method: 'POST',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify({ name: label, content: text })
        });
        const data = await res.json();
        if (!res.ok) {
          showToast(data.error || 'Yükleme başarısız', '⚠');
          return;
        }
        nameEl.value = '';
        extraSourcesState = {
          config: data.config || extraSourcesState.config,
          stats: data.stats || extraSourcesState.stats,
          presets: data.presets || extraSourcesState.presets
        };
        showToast('Yüklendi: ' + (data.source ? data.source.name : label));
        await loadLiveChannels(true);
      } catch (e) {
        showToast('Dosya yüklenemedi', '⚠');
      } finally {
        extraSourcesBusy = false;
        renderExtraSourcesModal();
        renderLiveSummaryBar();
      }
    }

    async function reloadExtraPlaylistsFromWeb() {
      extraSourcesBusy = true;
      renderExtraSourcesModal();
      try {
        const res = await fetch('/api/live/reload', { method: 'POST', headers: authHeaders() });
        const data = await res.json();
        if (res.ok && data.stats) {
          extraSourcesState.stats = data.stats;
          showToast('Katalog yenilendi: +' + data.stats.extra_backups + ' yedek, +' + data.stats.extra_channels + ' kanal');
          await loadLiveChannels(true);
        }
      } catch (e) {
        showToast('Yenileme başarısız', '⚠');
      } finally {
        extraSourcesBusy = false;
        renderExtraSourcesModal();
        renderLiveSummaryBar();
      }
    }

    function renderLiveGroupChips() {
      const row = document.getElementById('liveGroupChips');
      if (!row) return;
      let html = '<button class="m3-filter-chip ' + (activeLiveGroup === 'all' ? 'active ' : '') + 'm3-ripple-container" data-group="all" onclick="filterLiveGroup(this.dataset.group, this)">' +
        '<svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>' +
        '<span>Tümü (' + liveChannels.length + ')</span></button>';
      if (livePrefsMeta.favorite_count > 0 || activeLiveGroup === '__fav__') {
        const favCount = liveChannels.filter(c => c.favorite).length;
        html += '<button class="m3-filter-chip ' + (activeLiveGroup === '__fav__' ? 'active ' : '') + 'm3-ripple-container" data-group="__fav__" onclick="filterLiveGroup(this.dataset.group, this)">' +
          '<span>★ Favoriler (' + favCount + ')</span></button>';
      }
      if (livePrefsMeta.hidden_count > 0 || showHiddenLive) {
        html += '<button class="m3-filter-chip ' + (showHiddenLive ? 'active ' : '') + 'm3-ripple-container" onclick="toggleShowHiddenLive()">' +
          '<span>👁 Gizliler (' + livePrefsMeta.hidden_count + ')</span></button>';
      }
      liveGroups.forEach(g => {
        const isActive = activeLiveGroup === g.name;
        html += '<button class="m3-filter-chip ' + (isActive ? 'active ' : '') + 'm3-ripple-container" data-group="' + escapeHtml(g.name) + '" onclick="filterLiveGroup(this.dataset.group, this)">' +
          '<svg class="m3-icon m3-chip-check" viewBox="0 0 24 24"><path d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/></svg>' +
          '<span>' + escapeHtml(g.name) + ' (' + g.count + ')</span></button>';
      });
      row.innerHTML = html;
    }

    function filterLiveGroup(groupName, btn) {
      activeLiveGroup = groupName;
      btn.parentElement.querySelectorAll('.m3-filter-chip').forEach(p => p.classList.remove('active'));
      btn.classList.add('active');
      renderLiveChannels();
    }

    function buildLiveStreamUrl(channelId, sourceName) {
      const base = getReachableBaseOrigin();
      let url = base + '/live/stream?id=' + encodeURIComponent(channelId);
      if (sourceName) url += '&source=' + encodeURIComponent(sourceName);
      return url;
    }

    function openLivePlaylistInVLC() {
      let url = getReachableBaseOrigin() + '/live.m3u';
      if (isMultiUser && authToken) url += '?token=' + encodeURIComponent(authToken);
      openInVLC(url, 'Atlas Canlı TV');
    }

    function playLiveInVLC(channelId, channelName, sourceName) {
      openInVLC(buildLiveStreamUrl(channelId, sourceName), channelName || 'Canlı TV');
    }

    function playLiveInBrowser(channelId, channelName, sourceName) {
      const modal = document.getElementById('livePlayerModal');
      const titleEl = document.getElementById('livePlayerTitle');
      const statusEl = document.getElementById('livePlayerStatus');
      const videoEl = document.getElementById('liveVideoEl');
      const streamUrl = '/live/stream?id=' + encodeURIComponent(channelId) + (sourceName ? '&source=' + encodeURIComponent(sourceName) : '');
      const fullStreamUrl = buildLiveStreamUrl(channelId, sourceName);

      titleEl.textContent = (channelName || 'Canlı Yayın') + (sourceName ? ' · ' + sourceName : '');
      statusEl.textContent = 'Yayın çözümleniyor ve bağlanılıyor...';

      document.getElementById('livePlayerVlcBtn').onclick = () => openInVLC(fullStreamUrl, channelName || 'Canlı Yayın');
      document.getElementById('livePlayerCopyBtn').onclick = () => {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(fullStreamUrl).then(() => showToast('Akış adresi kopyalandı!', '📋'));
        } else {
          prompt('Canlı Yayın Adresi:', fullStreamUrl);
        }
      };

      if (liveHlsInstance) {
        liveHlsInstance.destroy();
        liveHlsInstance = null;
      }
      videoEl.removeAttribute('src');
      videoEl.load();

      modal.classList.add('open');

      if (window.Hls && Hls.isSupported()) {
        const hls = new Hls({ enableWorker: true, lowLatencyMode: true });
        liveHlsInstance = hls;
        hls.loadSource(streamUrl);
        hls.attachMedia(videoEl);
        hls.on(Hls.Events.MANIFEST_PARSED, () => {
          statusEl.textContent = 'Canlı akış aktif.';
          videoEl.play().catch(() => {});
        });
        hls.on(Hls.Events.ERROR, (ev, data) => {
          if (data && data.fatal) {
            statusEl.textContent = 'Tarayıcı oynatıcısı bu akışı açamadı (kodek/DRM/CORS). "▶ VLC\'de Aç" butonunu kullanabilirsiniz.';
          }
        });
      } else if (videoEl.canPlayType('application/vnd.apple.mpegurl')) {
        videoEl.src = streamUrl;
        videoEl.addEventListener('loadedmetadata', () => {
          statusEl.textContent = 'Canlı akış aktif.';
          videoEl.play().catch(() => {});
        }, { once: true });
      } else {
        videoEl.src = streamUrl;
        statusEl.textContent = 'Tarayıcı HLS desteklemiyor — "▶ VLC\'de Aç" butonunu kullanın.';
      }
    }

    function closeLivePlayerModal() {
      const modal = document.getElementById('livePlayerModal');
      const videoEl = document.getElementById('liveVideoEl');
      if (liveHlsInstance) {
        liveHlsInstance.destroy();
        liveHlsInstance = null;
      }
      if (videoEl) {
        videoEl.pause();
        videoEl.removeAttribute('src');
        videoEl.load();
      }
      modal.classList.remove('open');
    }

    async function openLiveSources(channelId, channelName) {
      const modal = document.getElementById('liveSourceModal');
      const titleEl = document.getElementById('liveSourceTitle');
      const listEl = document.getElementById('liveSourceList');
      titleEl.textContent = (channelName || channelId) + ' · Canlı Kaynaklar';
      listEl.innerHTML = '<div class="m3-empty-state"><div style="font-size:24px;">⏳</div><div>Resmi, Kool.ws ve Spor kaynakları taranıyor...</div></div>';
      modal.classList.add('open');

      try {
        const res = await fetch('/api/live/sources?id=' + encodeURIComponent(channelId), { headers: authHeaders() });
        const data = await res.json();
        const sources = (data && data.sources) ? data.sources : [];
        if (sources.length === 0) {
          listEl.innerHTML = '<div class="m3-empty-state"><div>Bu kanal için aktif kaynak bulunamadı.</div></div>';
          return;
        }
        listEl.innerHTML = sources.map(s => {
          const lat = (s.latency_ms && s.latency_ms > 0) ? (' ' + s.latency_ms + 'ms') : '';
          let badge = '<span class="atlas-tag">YEDEK</span>';
          if (s.alive || s.health_status === 'ok') {
            badge = '<span class="atlas-tag ok">✓ ÇEVRİMİÇİ' + lat + '</span>';
          } else if (s.health_status === 'geo') {
            badge = '<span class="atlas-tag geo">🌐 BÖLGE KISITLI</span>';
          } else if (s.health_status === 'dead') {
            badge = '<span class="atlas-tag dead">✕ ÇEVRİMDIŞI</span>';
          }
          return '<div class="m3-source-item" style="display:flex; align-items:center; justify-content:space-between; gap:12px; padding:14px; border-radius:14px; background:var(--md-sys-color-surface-container); border:1px solid var(--md-sys-color-outline-variant); margin-bottom:10px; flex-wrap:wrap;">' +
            '<div style="min-width:0; flex:1;">' +
              '<div style="font-weight:700; font-size:14px; color:var(--md-sys-color-on-surface);">' + escapeHtml(s.name) + ' · ' + escapeHtml(s.quality) + '</div>' +
              '<div style="font-size:12px; color:var(--md-sys-color-on-surface-variant); margin-top:2px;">' + escapeHtml(s.title) + '</div>' +
            '</div>' +
            '<div style="display:flex; align-items:center; gap:8px;">' +
              badge +
              '<button class="m3-pill-btn primary" style="height:34px; padding:0 12px; font-size:12px;" data-id="' + escapeHtml(channelId) + '" data-name="' + escapeHtml(channelName) + '" data-src="' + escapeHtml(s.name) + '" onclick="closeLiveSourceModal(); playLiveInBrowser(this.dataset.id, this.dataset.name, this.dataset.src)">▶ İzle</button>' +
              '<button class="m3-pill-btn vlc" style="height:34px; padding:0 12px; font-size:12px;" data-id="' + escapeHtml(channelId) + '" data-name="' + escapeHtml(channelName) + '" data-src="' + escapeHtml(s.name) + '" onclick="playLiveInVLC(this.dataset.id, this.dataset.name, this.dataset.src)">VLC</button>' +
            '</div>' +
          '</div>';
        }).join('');
      } catch (e) {
        listEl.innerHTML = '<div style="color:var(--md-sys-color-error); padding:24px; text-align:center;">Kaynaklar alınamadı.</div>';
      }
    }

    function closeLiveSourceModal() {
      document.getElementById('liveSourceModal').classList.remove('open');
    }

    function renderLiveChannels() {
      const grid = document.getElementById('liveChannelsGrid');
      const countEl = document.getElementById('liveChannelCount');
      const q = (document.getElementById('liveSearchInput')?.value || '').trim().toLowerCase();

      const filtered = liveChannels.filter(ch => {
        if (activeLiveGroup === '__fav__' && !ch.favorite) return false;
        if (activeLiveGroup !== 'all' && activeLiveGroup !== '__fav__' && ch.clean_group !== activeLiveGroup) return false;
        if (q && !(ch.name.toLowerCase().includes(q) || ch.id.toLowerCase().includes(q) || ch.clean_group.toLowerCase().includes(q) || (ch.original_name && ch.original_name.toLowerCase().includes(q)))) return false;
        return true;
      });

      if (countEl) countEl.textContent = filtered.length + ' kanal gösteriliyor';

      if (filtered.length === 0) {
        grid.innerHTML = '<div class="m3-empty-state" style="grid-column:1/-1;"><h3 style="font-size:16px; color:var(--md-sys-color-on-surface);">Eşleşen kanal bulunamadı.</h3></div>';
        return;
      }

      grid.innerHTML = filtered.slice(0, 300).map(ch => {
        const badges = [];
        if (ch.has_kool) badges.push('Kool.ws');
        if (ch.is_sport) badges.push('Çoklu Spor');
        const extra = badges.length ? (' • ' + badges.join(' + ')) : '';
        const hInfo = liveChannelHealth[ch.id];
        let healthDot = '';
        if (hInfo && hInfo.status === 'ok') {
          const tip = 'Çevrimiçi' + (hInfo.latency_ms ? ' (' + hInfo.latency_ms + 'ms)' : '');
          healthDot = '<span class="atlas-health-dot ok" title="' + tip + '"></span>';
        } else if (hInfo && hInfo.status === 'geo') {
          healthDot = '<span class="atlas-health-dot geo" title="Bölge kısıtlı / 403"></span>';
        } else if (hInfo && hInfo.status === 'dead') {
          healthDot = '<span class="atlas-health-dot dead" title="Çevrimdışı"></span>';
        }
        return '<div class="m3-live-card" style="' + (ch.hidden ? 'opacity:0.52; border-style:dashed;' : '') + '">' +
          '<div class="m3-live-head">' +
            '<img class="m3-live-logo" src="' + escapeHtml(ch.logo || '') + '" loading="lazy" alt="' + escapeHtml(ch.name) + '" onerror="this.style.visibility=\'hidden\'">' +
            '<div class="m3-live-meta">' +
              '<div class="m3-live-name" style="display:flex; align-items:center; gap:6px;" title="' + escapeHtml(ch.name) + '">' + healthDot + (ch.favorite ? '<span style="color:var(--atlas-gold);">★</span>' : '') + '<span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">' + escapeHtml(ch.name) + '</span></div>' +
              '<div class="m3-live-group">' + escapeHtml(ch.clean_group) + escapeHtml(extra) + (ch.hidden ? ' • Gizli' : '') + '</div>' +
            '</div>' +
            '<div style="display:flex; gap:2px; flex-shrink:0;">' +
              '<button class="m3-icon-btn" style="width:28px; height:28px; font-size:13px; color:' + (ch.favorite ? 'var(--atlas-gold)' : 'var(--md-sys-color-on-surface-variant)') + ';" data-id="' + escapeHtml(ch.id) + '" onclick="quickToggleChannelPref(this.dataset.id, \'favorite\')" title="Favori">' + (ch.favorite ? '★' : '☆') + '</button>' +
              '<button class="m3-icon-btn" style="width:28px; height:28px; font-size:12px;" data-id="' + escapeHtml(ch.id) + '" onclick="openEditChannelModal(this.dataset.id)" title="Düzenle / Yeniden adlandır">✏</button>' +
              '<button class="m3-icon-btn" style="width:28px; height:28px; font-size:12px;" data-id="' + escapeHtml(ch.id) + '" onclick="quickToggleChannelPref(this.dataset.id, \'hidden\')" title="' + (ch.hidden ? 'Görünür yap' : 'Gizle') + '">' + (ch.hidden ? '👁‍🗨' : '👁') + '</button>' +
            '</div>' +
          '</div>' +
          '<div class="m3-live-actions">' +
            '<button class="m3-pill-btn primary" style="height:34px; padding:0 12px; font-size:12px;" data-id="' + escapeHtml(ch.id) + '" data-name="' + escapeHtml(ch.name) + '" onclick="playLiveInBrowser(this.dataset.id, this.dataset.name)">▶ İzle</button>' +
            '<button class="m3-pill-btn vlc" style="height:34px; padding:0 12px; font-size:12px;" data-id="' + escapeHtml(ch.id) + '" data-name="' + escapeHtml(ch.name) + '" onclick="playLiveInVLC(this.dataset.id, this.dataset.name)">🟠 VLC</button>' +
            '<button class="m3-pill-btn" style="height:34px; padding:0 12px; font-size:12px;" data-id="' + escapeHtml(ch.id) + '" data-name="' + escapeHtml(ch.name) + '" onclick="openLiveSources(this.dataset.id, this.dataset.name)">⚡ Kaynaklar</button>' +
          '</div>' +
        '</div>';
      }).join('');
    }

    // Tier 3: Web UI theme sync (Dark/Light + 4 accents) & EN/TR language toggle
    var ATLAS_UI_STORAGE_KEY = 'atlas_ui_prefs_v1';
    var atlasServerUIPrefs = { theme: 'dark', palette: 'coral', lang: 'tr' };
    var atlasActiveUIPrefs = { theme: 'dark', palette: 'coral', lang: 'tr' };
    var ATLAS_TR_TO_EN = {
      'WebDAV Çevrimiçi': 'WebDAV Online',
      'VLC & Cihazlar': 'VLC & Devices',
      'Keşfet': 'Discover',
      'Kütüphane': 'Library',
      'Kütüphanem': 'My Library',
      'Canlı TV': 'Live TV',
      'Sağlayıcılar': 'Providers',
      'Tümü': 'All',
      '🎬 Filmler': '🎬 Movies',
      '📺 Diziler': '📺 Series',
      '⛩️ Animeler': '⛩️ Anime',
      'Arama Sonuçları': 'Search Results',
      'Kütüphanemdeki İçerikler': 'My Library Items',
      'Tümünü VLC\'de Aç': 'Open All in VLC',
      'M3U Kopyala': 'Copy M3U',
      'Rehber': 'Guide',
      'VLC\'de Aç': 'Open in VLC',
      '/live.m3u Kopyala': 'Copy /live.m3u',
      '⬇ M3U İndir': '⬇ Download M3U',
      '⚙ Akış Listeleri': '⚙ Playlists & EPG',
      '🩺 Sağlık Kontrolü': '🩺 Health Check',
      'Canlı TV Kanalları': 'Live TV Channels',
      'Yükleniyor...': 'Loading...',
      'Kayıtlı 34 Sağlayıcı Motoru': 'Registered Provider Engines',
      'Atlas Akıllı Çözücü Aktif': 'Atlas Smart Resolver Active',
      'Atlas Hesabı': 'Atlas Account',
      'Akış Listeleri ve EPG': 'Playlists & EPG',
      'Kanal Düzenle': 'Edit Channel',
      'Kaydet': 'Save',
      'Kapat': 'Close',
      'İptal': 'Cancel',
      'Sıfırla': 'Reset',
      'Gizle': 'Hide',
      'Göster': 'Show',
      '▶ İzle': '▶ Watch',
      '⚡ Kaynaklar': '⚡ Sources',
      'Yedekle & Geri Yükle': 'Backup & Restore',
      'Yedeği İndir': 'Download Backup',
      'Yedekten Geri Yükle': 'Restore Backup',
      'Medya & Radyo': 'Media & Radio'
    };
    var ATLAS_PLACEHOLDER_EN = {
      'searchInput': 'Search movies, series, or anime (e.g. Solo Leveling, Inception, Breaking Bad)...',
      'liveSearchInput': 'Search channels (e.g. TRT 1, BNT 1, NTV, Sports)...'
    };

    function applyWebUIPrefs(prefs) {
      var theme = (prefs && prefs.theme === 'light') ? 'light' : 'dark';
      var palette = (prefs && ['coral','ocean','forest','violet'].indexOf(prefs.palette) >= 0) ? prefs.palette : 'coral';
      var lang = (prefs && prefs.lang === 'en') ? 'en' : 'tr';
      atlasActiveUIPrefs = { theme: theme, palette: palette, lang: lang };

      document.documentElement.setAttribute('data-theme', theme);
      document.documentElement.setAttribute('data-accent', palette);
      document.documentElement.lang = lang;
      var metaTheme = document.querySelector('meta[name="theme-color"]');
      if (metaTheme) metaTheme.setAttribute('content', theme === 'light' ? '#F3F6FA' : '#0A101D');

      var iconEl = document.getElementById('atlasThemeBadgeIcon');
      if (iconEl) iconEl.textContent = theme === 'light' ? '☀️' : '🌙';
      var langEl = document.getElementById('atlasLangBadge');
      if (langEl) langEl.textContent = lang.toUpperCase();

      var ids = [
        ['apLangTr', lang === 'tr'],
        ['apLangEn', lang === 'en'],
        ['apThemeDark', theme === 'dark'],
        ['apThemeLight', theme === 'light'],
        ['apAccentCoral', palette === 'coral'],
        ['apAccentOcean', palette === 'ocean'],
        ['apAccentForest', palette === 'forest'],
        ['apAccentViolet', palette === 'violet']
      ];
      for (var i = 0; i < ids.length; i++) {
        var el = document.getElementById(ids[i][0]);
        if (el) el.classList.toggle('active', ids[i][1]);
      }
      applyWebLanguage(lang);
    }

    function applyWebLanguage(lang) {
      var nodes = document.querySelectorAll('[data-tr][data-en]');
      for (var i = 0; i < nodes.length; i++) {
        nodes[i].textContent = lang === 'en' ? nodes[i].getAttribute('data-en') : nodes[i].getAttribute('data-tr');
      }
      var targets = document.querySelectorAll('.m3-rail-label, .m3-bottom-label, .m3-status-chip span, .m3-top-actions span, .m3-filter-chip span, .m3-section-title, .m3-section-subtitle, .m3-banner-actions span, .m3-dialog-title, .m3-live-actions button');
      for (var j = 0; j < targets.length; j++) {
        var el = targets[j];
        if (el.children && el.children.length > 0) continue;
        var orig = el.getAttribute('data-atlas-orig');
        if (!orig) {
          var cur = (el.textContent || '').trim();
          if (ATLAS_TR_TO_EN[cur]) {
            el.setAttribute('data-atlas-orig', cur);
            orig = cur;
          }
        }
        if (orig && ATLAS_TR_TO_EN[orig]) {
          el.textContent = lang === 'en' ? ATLAS_TR_TO_EN[orig] : orig;
        }
      }
      for (var id in ATLAS_PLACEHOLDER_EN) {
        var inp = document.getElementById(id);
        if (!inp) continue;
        if (!inp.getAttribute('data-atlas-ph')) {
          inp.setAttribute('data-atlas-ph', inp.getAttribute('placeholder') || '');
        }
        inp.setAttribute('placeholder', lang === 'en' ? ATLAS_PLACEHOLDER_EN[id] : inp.getAttribute('data-atlas-ph'));
      }
    }

    function initWebUIPrefs(serverPrefs) {
      if (serverPrefs) {
        atlasServerUIPrefs = {
          theme: serverPrefs.theme || 'dark',
          palette: serverPrefs.palette || 'coral',
          lang: serverPrefs.lang || 'tr'
        };
      }
      var saved = null;
      try {
        var raw = localStorage.getItem(ATLAS_UI_STORAGE_KEY);
        if (raw) saved = JSON.parse(raw);
      } catch (e) {}
      if (saved && saved.manual) {
        applyWebUIPrefs(saved);
      } else {
        applyWebUIPrefs(atlasServerUIPrefs);
      }
    }

    function toggleAppearanceMenu(ev) {
      if (ev) ev.stopPropagation();
      var menu = document.getElementById('atlasAppearanceMenu');
      if (menu) menu.classList.toggle('open');
    }

    document.addEventListener('click', function() {
      var menu = document.getElementById('atlasAppearanceMenu');
      if (menu) menu.classList.remove('open');
    });

    function setWebUIPref(key, value) {
      var next = {
        theme: atlasActiveUIPrefs.theme,
        palette: atlasActiveUIPrefs.palette,
        lang: atlasActiveUIPrefs.lang,
        manual: true
      };
      next[key] = value;
      applyWebUIPrefs(next);
      try { localStorage.setItem(ATLAS_UI_STORAGE_KEY, JSON.stringify(next)); } catch (e) {}
    }

    async function syncWebUIPrefsFromServer() {
      try { localStorage.removeItem(ATLAS_UI_STORAGE_KEY); } catch (e) {}
      try {
        var res = await fetch('/api/ui-prefs', { headers: authHeaders() });
        var data = await res.json();
        if (data && data.prefs) {
          atlasServerUIPrefs = data.prefs;
        }
      } catch (e) {}
      applyWebUIPrefs(atlasServerUIPrefs);
      var menu = document.getElementById('atlasAppearanceMenu');
      if (menu) menu.classList.remove('open');
    }

    // Re-apply active language after dynamic channel cards render
    var _origRenderLiveChannels = typeof renderLiveChannels === 'function' ? renderLiveChannels : null;
    if (_origRenderLiveChannels) {
      renderLiveChannels = function() {
        var out = _origRenderLiveChannels.apply(this, arguments);
        if (atlasActiveUIPrefs.lang === 'en') applyWebLanguage('en');
        return out;
      };
    }

    function updateAtlasAdminTokenUI() {
      var inp = document.getElementById('atlasAdminTokenInput');
      if (inp && inp.value !== atlasAdminToken) inp.value = atlasAdminToken;
      var st = document.getElementById('atlasAdminTokenState');
      if (st) {
        var isEn = atlasActiveUIPrefs.lang === 'en';
        st.textContent = atlasAdminToken
          ? (isEn ? '✓ Token saved in this browser' : '✓ Anahtar bu tarayıcıda kayıtlı')
          : (isEn ? 'Optional — only needed in read-only mode' : 'İsteğe bağlı — salt-okunur modda gerekir');
      }
    }

    function saveAtlasAdminToken() {
      var inp = document.getElementById('atlasAdminTokenInput');
      atlasAdminToken = inp ? inp.value.trim() : '';
      try {
        if (atlasAdminToken) localStorage.setItem(ATLAS_ADMIN_TOKEN_KEY, atlasAdminToken);
        else localStorage.removeItem(ATLAS_ADMIN_TOKEN_KEY);
      } catch (e) {}
      updateAtlasAdminTokenUI();
      var isEn = atlasActiveUIPrefs.lang === 'en';
      if (typeof showToast === 'function') {
        showToast(atlasAdminToken
          ? (isEn ? 'Admin token saved' : 'Yönetici anahtarı kaydedildi')
          : (isEn ? 'Admin token cleared' : 'Yönetici anahtarı temizlendi'), '🔑');
      }
    }

    var mrActiveHls = null;
    function escapeHtmlAtlas(s) {
      return String(s || '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
    }

    function formatBytesAtlas(n) {
      if (!n || n < 1024) return (n || 0) + ' B';
      if (n < 1048576) return (n / 1024).toFixed(1) + ' KB';
      if (n < 1073741824) return (n / 1048576).toFixed(1) + ' MB';
      return (n / 1073741824).toFixed(2) + ' GB';
    }

    function openMediaRadioModal(tab) {
      var modal = document.getElementById('mediaRadioModal');
      if (modal) modal.classList.add('open');
      switchMediaRadioTab(tab || 'radio');
    }

    function closeMediaRadioModal() {
      var modal = document.getElementById('mediaRadioModal');
      if (modal) modal.classList.remove('open');
    }

    function switchMediaRadioTab(tab) {
      var isRadio = tab !== 'media';
      var rPane = document.getElementById('mrPaneRadio');
      var mPane = document.getElementById('mrPaneMedia');
      var rBtn = document.getElementById('mrTabRadio');
      var mBtn = document.getElementById('mrTabMedia');
      if (rPane) rPane.style.display = isRadio ? '' : 'none';
      if (mPane) mPane.style.display = isRadio ? 'none' : '';
      if (rBtn) rBtn.classList.toggle('active', isRadio);
      if (mBtn) mBtn.classList.toggle('active', !isRadio);
      if (isRadio) loadWebRadioStations();
      else loadWebLocalMedia();
    }

    function stopMediaRadioPlayer() {
      if (mrActiveHls) {
        try { mrActiveHls.destroy(); } catch (e) {}
        mrActiveHls = null;
      }
      var a = document.getElementById('mrAudioEl');
      var v = document.getElementById('mrVideoEl');
      if (a) { a.pause(); a.removeAttribute('src'); a.load(); }
      if (v) { v.pause(); v.removeAttribute('src'); v.load(); v.style.display = 'none'; }
      var bar = document.getElementById('mrPlayerBar');
      if (bar) bar.style.display = 'none';
    }

    function playMediaRadioItem(title, url, kind) {
      stopMediaRadioPlayer();
      var bar = document.getElementById('mrPlayerBar');
      var lbl = document.getElementById('mrNowPlaying');
      var a = document.getElementById('mrAudioEl');
      var v = document.getElementById('mrVideoEl');
      if (lbl) lbl.textContent = (kind === 'video' ? '🎬 ' : '🎵 ') + title;
      if (bar) bar.style.display = '';
      var isHls = /\.m3u8(\?|$)/i.test(url);
      if (kind === 'video' && v) {
        if (a) a.style.display = 'none';
        v.style.display = '';
        v.src = url;
        v.play().catch(function() {});
        return;
      }
      if (v) v.style.display = 'none';
      if (a) {
        a.style.display = '';
        if (isHls && typeof Hls !== 'undefined' && Hls.isSupported() && !a.canPlayType('application/vnd.apple.mpegurl')) {
          mrActiveHls = new Hls();
          mrActiveHls.loadSource(url);
          mrActiveHls.attachMedia(a);
          mrActiveHls.on(Hls.Events.MANIFEST_PARSED, function() { a.play().catch(function() {}); });
        } else {
          a.src = url;
          a.play().catch(function() {});
        }
      }
    }

    async function loadWebRadioStations() {
      var listEl = document.getElementById('mrRadioList');
      if (!listEl) return;
      try {
        var res = await fetch('/api/radio', { headers: authHeaders() });
        var data = await res.json();
        var stations = (data && data.stations) ? data.stations : [];
        var isEn = atlasActiveUIPrefs.lang === 'en';
        if (!stations.length) {
          listEl.innerHTML = '<div style="padding:14px;text-align:center;color:var(--md-sys-color-on-surface-variant);font-size:12.5px;">' + (isEn ? 'No radio stations yet.' : 'Henüz radyo istasyonu yok.') + '</div>';
          return;
        }
        listEl.innerHTML = stations.map(function(st) {
          var badge = st.country ? (' <span style="opacity:0.7;font-size:11px;">· ' + escapeHtmlAtlas(st.country) + '</span>') : '';
          var delBtn = st.builtin ? '' : '<button class="atlas-ap-chip" onclick="deleteWebRadioStation(\'' + escapeHtmlAtlas(st.id) + '\')" title="Sil">✕</button>';
          var safeUrl = encodeURIComponent(st.url || '');
          var safeName = encodeURIComponent(st.name || '');
          return '<div style="display:flex;align-items:center;gap:8px;padding:8px 10px;border-radius:12px;background:var(--md-sys-color-surface-container);border:1px solid var(--md-sys-color-outline-variant);opacity:' + (st.enabled ? '1' : '0.55') + ';">'
            + '<button class="atlas-ap-chip active" onclick="playMediaRadioItem(decodeURIComponent(\'' + safeName + '\'), decodeURIComponent(\'' + safeUrl + '\'), \'audio\')">▶</button>'
            + '<div style="flex:1;min-width:0;">'
            + '<div style="font-size:13px;font-weight:600;color:var(--md-sys-color-on-surface);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">' + escapeHtmlAtlas(st.name) + badge + '</div>'
            + '<div style="font-size:11px;color:var(--md-sys-color-on-surface-variant);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">' + escapeHtmlAtlas(st.genre || '') + '</div>'
            + '</div>'
            + '<button class="atlas-ap-chip" onclick="toggleWebRadioStation(\'' + escapeHtmlAtlas(st.id) + '\',' + (!st.enabled) + ')">' + (st.enabled ? (isEn ? 'ON' : 'AÇIK') : (isEn ? 'OFF' : 'KAPALI')) + '</button>'
            + delBtn
            + '</div>';
        }).join('');
      } catch (e) {
        listEl.innerHTML = '<div style="color:#f87171;font-size:12px;">Failed to load radio stations.</div>';
      }
    }

    async function addWebRadioStation() {
      var nameEl = document.getElementById('mrRadioName');
      var urlEl = document.getElementById('mrRadioUrl');
      var genreEl = document.getElementById('mrRadioGenre');
      var name = nameEl ? nameEl.value.trim() : '';
      var url = urlEl ? urlEl.value.trim() : '';
      var genre = genreEl ? genreEl.value.trim() : '';
      if (!name || !url) return;
      var res = await fetch('/api/radio', {
        method: 'POST',
        headers: authHeaders(),
        body: JSON.stringify({ name: name, url: url, genre: genre })
      });
      if (res.ok) {
        if (nameEl) nameEl.value = '';
        if (urlEl) urlEl.value = '';
        if (genreEl) genreEl.value = '';
        loadWebRadioStations();
      }
    }

    async function toggleWebRadioStation(id, enabled) {
      var res = await fetch('/api/radio/' + encodeURIComponent(id), {
        method: 'PUT',
        headers: authHeaders(),
        body: JSON.stringify({ enabled: !!enabled })
      });
      if (res.ok) loadWebRadioStations();
    }

    async function deleteWebRadioStation(id) {
      var res = await fetch('/api/radio/' + encodeURIComponent(id), {
        method: 'DELETE',
        headers: authHeaders()
      });
      if (res.ok) loadWebRadioStations();
    }

    async function loadWebLocalMedia() {
      var listEl = document.getElementById('mrMediaList');
      var statsEl = document.getElementById('mrMediaStats');
      if (!listEl) return;
      try {
        var res = await fetch('/api/media', { headers: authHeaders() });
        var data = await res.json();
        var items = (data && data.items) ? data.items : [];
        var isEn = atlasActiveUIPrefs.lang === 'en';
        if (statsEl) {
          statsEl.textContent = (data.audio_count || 0) + ' ' + (isEn ? 'audio' : 'ses') + ' · ' + (data.video_count || 0) + ' video · ' + formatBytesAtlas(data.total_bytes || 0);
        }
        if (!items.length) {
          listEl.innerHTML = '<div style="padding:16px;text-align:center;color:var(--md-sys-color-on-surface-variant);font-size:12.5px;">'
            + (isEn ? 'No local media files yet. Upload MP3, FLAC, MP4, or MKV files above or import from the Android app.' : 'Henüz yerel medya dosyası yok. Yukarıdan MP3, FLAC, MP4 veya MKV yükleyin ya da Android uygulamasından içe aktarın.')
            + '</div>';
          return;
        }
        listEl.innerHTML = items.map(function(it) {
          var icon = it.kind === 'video' ? '🎬' : '🎵';
          var safeUrl = encodeURIComponent(it.url || ('/media/file/' + it.id));
          var safeName = encodeURIComponent(it.name || '');
          var delBtn = it.deletable ? '<button class="atlas-ap-chip" onclick="deleteWebLocalMedia(\'' + escapeHtmlAtlas(it.id) + '\')" title="Sil">✕</button>' : '';
          return '<div style="display:flex;align-items:center;gap:8px;padding:8px 10px;border-radius:12px;background:var(--md-sys-color-surface-container);border:1px solid var(--md-sys-color-outline-variant);">'
            + '<button class="atlas-ap-chip active" onclick="playMediaRadioItem(decodeURIComponent(\'' + safeName + '\'), decodeURIComponent(\'' + safeUrl + '\'), \'' + (it.kind === 'video' ? 'video' : 'audio') + '\')">▶</button>'
            + '<div style="flex:1;min-width:0;">'
            + '<div style="font-size:13px;font-weight:600;color:var(--md-sys-color-on-surface);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">' + icon + ' ' + escapeHtmlAtlas(it.name) + '</div>'
            + '<div style="font-size:11px;color:var(--md-sys-color-on-surface-variant);">' + escapeHtmlAtlas(it.folder || 'Local') + ' · ' + formatBytesAtlas(it.size_bytes) + '</div>'
            + '</div>'
            + '<a class="atlas-ap-chip" href="' + escapeHtmlAtlas(it.url || ('/media/file/' + it.id)) + '" download style="text-decoration:none;">⬇</a>'
            + delBtn
            + '</div>';
        }).join('');
      } catch (e) {
        listEl.innerHTML = '<div style="color:#f87171;font-size:12px;">Failed to load local media.</div>';
      }
    }

    async function uploadWebMediaFiles(input) {
      if (!input || !input.files || !input.files.length) return;
      var files = Array.prototype.slice.call(input.files);
      for (var i = 0; i < files.length; i++) {
        var fd = new FormData();
        fd.append('file', files[i]);
        var headers = {};
        if (authToken) headers['Authorization'] = 'Bearer ' + authToken;
        if (atlasAdminToken) headers['X-Atlas-Token'] = atlasAdminToken;
        await fetch('/api/media/upload', { method: 'POST', headers: headers, body: fd });
      }
      input.value = '';
      loadWebLocalMedia();
    }

    async function deleteWebLocalMedia(id) {
      var res = await fetch('/api/media/' + encodeURIComponent(id), {
        method: 'DELETE',
        headers: authHeaders()
      });
      if (res.ok) loadWebLocalMedia();
    }

    // Initial load sequence
    (async () => {
      updateAtlasAdminTokenUI();
      await loadServerStatus();
      await checkAuthMe();
      await loadLibrary();
      try {
        const res = await fetch('/api/providers');
        providerList = await res.json() || [];
      } catch (e) {}
    })();
  </script>
</body>
</html>`

const glassmorphismHTML = material3HTML
