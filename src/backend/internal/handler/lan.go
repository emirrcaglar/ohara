package handler

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/lansync"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
)

type LANHandler struct {
	DB             *db.DB
	Log            *logger.Logger
	OpenLANArchive func(int64) (*manga.Archive, error)
	OpenLANFile    func(int64) (*os.File, fs.FileInfo, string, error)
}

func (h *LANHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	token, err := h.DB.ReplaceLANToken(GetUser(r.Context()).ID)
	if err != nil {
		http.Error(w, "Failed to create LAN sync token", http.StatusInternalServerError)
		return
	}
	writeLANJSON(w, map[string]string{"token": token})
}

func (h *LANHandler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	if err := h.DB.RevokeLANToken(GetUser(r.Context()).ID); err != nil {
		http.Error(w, "Failed to revoke LAN sync token", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *LANHandler) tokenUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !validFingerprint(token) {
		http.Error(w, "LAN sync token required", http.StatusUnauthorized)
		return 0, false
	}
	id, err := h.DB.LANTokenUser(token)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Invalid LAN sync token", http.StatusUnauthorized)
	} else if err != nil {
		http.Error(w, "Failed to verify LAN sync token", http.StatusInternalServerError)
	}
	return id, err == nil
}

func (h *LANHandler) Account(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.tokenUser(w, r); ok {
		writeLANJSON(w, struct {
			UserID      int64 `json:"userId"`
			DisplayPage bool  `json:"displayPage"`
		}{id, true})
	}
}

func validFingerprint(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (h *LANHandler) Sync(w http.ResponseWriter, r *http.Request) {
	id, ok := h.tokenUser(w, r)
	if !ok {
		return
	}
	var chapters []db.LANChapter
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&chapters); err != nil || len(chapters) == 0 || len(chapters) > lansync.BatchSize {
		http.Error(w, "Invalid LAN sync batch", http.StatusBadRequest)
		return
	}
	now := time.Now()
	for i, chapter := range chapters {
		if !validFingerprint(chapter.Fingerprint) || chapter.PageCount < 1 || len(chapter.Filename) > 1024 ||
			strings.ContainsAny(chapter.Filename, "\\/\x00") || !manga.IsSupportedFile(chapter.Filename) ||
			(chapter.DisplayPage != nil && (*chapter.DisplayPage < 0 || (*chapter.DisplayPage >= chapter.PageCount && manga.FormatForPath(chapter.Filename) != manga.FormatEPUB))) ||
			(chapter.Progress != nil && (chapter.Progress.Page < 0 || (chapter.Progress.Page >= chapter.PageCount && manga.FormatForPath(chapter.Filename) != manga.FormatEPUB) ||
				chapter.Progress.ReadAt.IsZero())) {
			http.Error(w, "Invalid LAN chapter or reading time", http.StatusBadRequest)
			return
		}
		// Leave a clock-skewed update pending on the PC without rejecting
		// other chapters or accepting a timestamp that can mask newer reads.
		if chapter.Progress != nil && chapter.Progress.ReadAt.After(now.Add(time.Minute)) {
			chapters[i].Progress = nil
			chapters[i].DisplayPage = nil
		}
	}
	result, err := lansync.Exchange(r.Context(), h.DB, id, chapters)
	if err != nil {
		if h.Log != nil && r.Context().Err() == nil {
			h.Log.Warn("[lan] hosted sync failed user_id=%d err=%v", id, err)
		}
		http.Error(w, "Failed to sync LAN progress", http.StatusInternalServerError)
		return
	}
	writeLANJSON(w, result)
}

func (h *LANHandler) History(w http.ResponseWriter, r *http.Request) {
	history, err := h.DB.LANHistory(GetUser(r.Context()).ID)
	if err != nil {
		http.Error(w, "Failed to load LAN reading history", http.StatusInternalServerError)
		return
	}
	type entry struct {
		db.LANChapter
		SeriesTitle string         `json:"seriesTitle"`
		Metadata    manga.Metadata `json:"metadata"`
		Format      string         `json:"format"`
	}
	result := make([]entry, 0, len(history))
	for _, chapter := range history {
		series, metadata := manga.ParseSeriesMetadata(chapter.Filename)
		result = append(result, entry{chapter, series, metadata, manga.FormatForPath(chapter.Filename)})
	}
	writeLANJSON(w, result)
}

func (h *LANHandler) HideHistory(w http.ResponseWriter, r *http.Request) {
	fingerprint := r.PathValue("fingerprint")
	if !validFingerprint(fingerprint) {
		http.NotFound(w, r)
		return
	}
	if err := h.DB.HideLANHistory(GetUser(r.Context()).ID, fingerprint); err != nil {
		http.Error(w, "Failed to remove LAN chapter from Home", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *LANHandler) Resume(w http.ResponseWriter, r *http.Request) {
	fingerprint := r.PathValue("fingerprint")
	if !validFingerprint(fingerprint) {
		http.NotFound(w, r)
		return
	}
	chapter, err := h.DB.LANChapterByFingerprint(GetUser(r.Context()).ID, fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Could not look up the chapter on this PC", http.StatusInternalServerError)
		return
	}
	format := manga.FormatForPath(chapter.Path)
	page := 0
	if format == manga.FormatCBZ {
		archive, err := h.OpenLANArchive(chapter.ID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer archive.Close()
		if chapter.UpdatedAt != nil {
			page = archive.DisplayPage(chapter.Progress)
		}
	} else {
		if h.OpenLANFile != nil {
			file, _, _, err := h.OpenLANFile(chapter.ID)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			file.Close()
		}
		if chapter.UpdatedAt != nil {
			page = chapter.Progress
		}
	}
	writeLANJSON(w, struct {
		ID            int64  `json:"id"`
		Page          int    `json:"page"`
		PageCount     int    `json:"pageCount"`
		FileExtension string `json:"fileExtension,omitempty"`
		Format        string `json:"format,omitempty"`
		Location      string `json:"location,omitempty"`
	}{chapter.ID, max(0, min(page, max(1, chapter.PageCount)-1)), chapter.PageCount, filepath.Ext(chapter.Path), format, chapter.Location})
}

func writeLANJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}
