package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"anthology-dav/media"
)

// HandleMediaM3U serves /media.m3u (local audio & video files playlist).
func (h *Handler) HandleMediaM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-media.m3u"`)
	}
	kind := r.URL.Query().Get("type")
	body := media.BuildMediaM3U(h.clientBaseURL(r), kind)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}

// HandleMediaFile serves /media/file/{id}[/{filename}] with full HTTP Range seeking support.
func (h *Handler) HandleMediaFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/media/file/")
	id := rest
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		id = rest[:slash]
	}
	item, fullPath, ok := media.ResolveItem(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", item.Mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	modTime := st.ModTime()
	if modTime.IsZero() {
		modTime = time.Now()
	}
	http.ServeContent(w, r, item.Name, modTime, f)
}

// HandleRadioM3U serves /radio.m3u (enabled internet radio stations playlist).
func (h *Handler) HandleRadioM3U(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="atlas-radio.m3u"`)
	}
	body := media.BuildRadioM3U()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}

func (h *Handler) handleMediaList(w http.ResponseWriter, r *http.Request) {
	base := h.clientBaseURL(r)
	kind := r.URL.Query().Get("type")
	items := media.ListItems(kind)
	var audioCount, videoCount int
	var totalBytes int64
	for i := range items {
		items[i].URL = fmt.Sprintf("%s/media/file/%s/%s", base, items[i].ID, url.PathEscape(items[i].Name))
		if items[i].Kind == "audio" {
			audioCount++
		} else {
			videoCount++
		}
		totalBytes += items[i].SizeBytes
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items":        items,
		"count":        len(items),
		"audio_count":  audioCount,
		"video_count":  videoCount,
		"total_bytes":  totalBytes,
		"extra_dir":    media.GetExtraMediaDir(),
		"playlist_url": base + "/media.m3u",
	})
}

func (h *Handler) handleMediaUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, media.MaxUploadBytes+4*1024*1024)
	ct := strings.ToLower(r.Header.Get("Content-Type"))

	var saved media.Item
	var err error
	if strings.HasPrefix(ct, "multipart/form-data") {
		mr, mErr := r.MultipartReader()
		if mErr != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid multipart upload"})
			return
		}
		found := false
		for {
			part, pErr := mr.NextPart()
			if pErr != nil {
				break
			}
			if part.FileName() != "" {
				found = true
				saved, err = media.SaveUploadedFile(part.FileName(), part)
				_ = part.Close()
				break
			}
			_ = part.Close()
		}
		if !found {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing file field in upload"})
			return
		}
	} else {
		rawName := strings.TrimSpace(r.Header.Get("X-File-Name"))
		if rawName == "" {
			rawName = strings.TrimSpace(r.URL.Query().Get("name"))
		}
		if decoded, dErr := url.QueryUnescape(rawName); dErr == nil && decoded != "" {
			rawName = decoded
		}
		saved, err = media.SaveUploadedFile(rawName, r.Body)
	}

	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	base := h.clientBaseURL(r)
	saved.URL = fmt.Sprintf("%s/media/file/%s/%s", base, saved.ID, url.PathEscape(saved.Name))
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"item":   saved,
	})
}

func (h *Handler) handleMediaDelete(w http.ResponseWriter, _ *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing media id"})
		return
	}
	if err := media.DeleteManagedItem(id); err != nil {
		code := http.StatusBadRequest
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "deleted": id})
}

func (h *Handler) handleRadioList(w http.ResponseWriter, r *http.Request) {
	stations := media.ListRadioStations()
	enabledCount := 0
	for _, st := range stations {
		if st.Enabled {
			enabledCount++
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"stations":      stations,
		"count":         len(stations),
		"enabled_count": enabledCount,
		"playlist_url":  h.clientBaseURL(r) + "/radio.m3u",
	})
}

func (h *Handler) handleRadioAdd(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var body struct {
		Name    string `json:"name"`
		URL     string `json:"url"`
		Genre   string `json:"genre"`
		Country string `json:"country"`
		Logo    string `json:"logo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid radio station JSON"})
		return
	}
	st, err := media.AddCustomRadioStation(body.Name, body.URL, body.Genre, body.Country, body.Logo)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"station": st,
	})
}

func (h *Handler) handleRadioUpdate(w http.ResponseWriter, r *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing station id"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var body struct {
		Enabled *bool  `json:"enabled"`
		Name    string `json:"name"`
		Genre   string `json:"genre"`
		Country string `json:"country"`
		URL     string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON body"})
		return
	}
	st, err := media.UpdateRadioStation(id, body.Enabled, body.Name, body.Genre, body.Country, body.URL)
	if err != nil {
		code := http.StatusBadRequest
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"station": st,
	})
}

func (h *Handler) handleRadioDelete(w http.ResponseWriter, _ *http.Request, rawID string) {
	id, err := url.PathUnescape(strings.TrimSpace(rawID))
	if err != nil || id == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing station id"})
		return
	}
	if err := media.DeleteCustomRadioStation(id); err != nil {
		code := http.StatusBadRequest
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "deleted": id})
}
