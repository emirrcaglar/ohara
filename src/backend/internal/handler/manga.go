package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ohara/src/internal/covers"
	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
)

type MangaHandler struct {
	DB             *db.DB
	Log            *logger.Logger
	Covers         *covers.Cache
	Hub            *devicesync.Hub
	OpenLANArchive func(int64) (*manga.Archive, error)
	OpenLANFile    func(int64) (*os.File, fs.FileInfo, string, error)
}

type MangaSource struct {
	Type       string `json:"type"`
	DeviceID   *int64 `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
	Online     bool   `json:"online"`
}

func (h *MangaHandler) mangaByID(idStr string) (*db.MangaRow, int, error) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return nil, http.StatusBadRequest, fmt.Errorf("invalid id")
	}
	m, err := h.DB.GetMangaByID(id)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if m == nil {
		return nil, http.StatusNotFound, fmt.Errorf("manga not found")
	}
	return m, 0, nil
}

func (h *MangaHandler) HandleMangaList(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	records, err := h.DB.ListManga(user.ID)
	if err != nil {
		http.Error(w, "Failed to load library", http.StatusInternalServerError)
		return
	}

	items := make([]MangaResponse, 0, len(records))
	var hostedByFP map[string]int
	if h.Hub != nil {
		hostedByFP = make(map[string]int)
	}
	hostedFPs, _ := h.DB.HostedFingerprints()

	for _, m := range records {
		page := 0
		if m.UpdatedAt != nil {
			page = h.displayPage(&m, m.Progress)
		}
		onlineTrue := true
		item := MangaResponse{
			ID:             m.ID,
			FolderID:       m.FolderID,
			Title:          m.Title,
			SeriesTitle:    m.SeriesTitle,
			FileName:       filepath.Base(m.Path),
			Metadata:       m.Metadata,
			ParserVersion:  m.ParserVersion,
			PageCount:      m.PageCount,
			CurrentPage:    page,
			Location:       m.Location,
			UpdatedAt:      m.UpdatedAt,
			HiddenFromHome: m.HiddenFromHome,
			FileExtension:  filepath.Ext(m.Path),
			Format:         manga.FormatForPath(m.Path),
		}
		if h.Hub != nil {
			item.Online = &onlineTrue
			item.Sources = []MangaSource{{Type: "server", Online: true}}
			if fp := hostedFPs[m.ID]; fp != "" {
				item.Fingerprint = fp
				hostedByFP[fp] = len(items)
			}
		}
		items = append(items, item)
	}

	if h.Hub != nil {
		deviceRows, err := h.DB.ListUserDeviceManga(user.ID)
		if err != nil {
			http.Error(w, "Failed to load device library", http.StatusInternalServerError)
			return
		}
		if len(deviceRows) > 0 {
			onlineDevices := h.Hub.OnlineDevices()
			rootFolders, _ := h.DB.ListFolderChildren(nil)
			rootByName := make(map[string]int64, len(rootFolders))
			for _, f := range rootFolders {
				rootByName[strings.ToLower(strings.TrimSpace(f.Name))] = f.ID
			}

			type group struct {
				rows []db.DeviceMangaRow
			}
			var fpOrder []string
			groups := make(map[string]*group)
			for _, dm := range deviceRows {
				g, ok := groups[dm.Fingerprint]
				if !ok {
					g = &group{}
					groups[dm.Fingerprint] = g
					fpOrder = append(fpOrder, dm.Fingerprint)
				}
				g.rows = append(g.rows, dm)
			}

			for _, fp := range fpOrder {
				g := groups[fp]
				if idx, exists := hostedByFP[fp]; exists {
					for _, dm := range g.rows {
						devID := dm.DeviceID
						items[idx].Sources = append(items[idx].Sources, MangaSource{
							Type:       "device",
							DeviceID:   &devID,
							DeviceName: dm.DeviceName,
							Online:     onlineDevices[dm.DeviceID],
						})
					}
					continue
				}

				best := g.rows[0]
				anyOnline := onlineDevices[best.DeviceID]
				sources := make([]MangaSource, 0, len(g.rows))
				for _, dm := range g.rows {
					isOn := onlineDevices[dm.DeviceID]
					if isOn && !anyOnline {
						best = dm
						anyOnline = true
					}
					devID := dm.DeviceID
					sources = append(sources, MangaSource{
						Type:       "device",
						DeviceID:   &devID,
						DeviceName: dm.DeviceName,
						Online:     isOn,
					})
				}

				var folderID *int64
				if trimmed := strings.TrimSpace(best.SeriesTitle); trimmed != "" {
					if existingID, ok := rootByName[strings.ToLower(trimmed)]; ok {
						id := existingID
						folderID = &id
					} else {
						vid := db.VirtualFolderID(trimmed)
						folderID = &vid
					}
				}

				page := 0
				if best.UpdatedAt != nil {
					if best.DisplayPage != nil {
						page = *best.DisplayPage
					} else {
						page = best.Progress
					}
				}
				devID := best.DeviceID
				isOnline := anyOnline
				items = append(items, MangaResponse{
					ID:             -best.ID,
					FolderID:       folderID,
					Title:          best.Title,
					SeriesTitle:    best.SeriesTitle,
					FileName:       best.Filename,
					Metadata:       best.Metadata,
					ParserVersion:  best.ParserVersion,
					PageCount:      best.PageCount,
					CurrentPage:    page,
					Location:       best.Location,
					UpdatedAt:      best.UpdatedAt,
					HiddenFromHome: best.HiddenFromHome,
					FileExtension:  filepath.Ext(best.Filename),
					Format:         manga.FormatForPath(best.Filename),
					DeviceID:       &devID,
					DeviceName:     best.DeviceName,
					Online:         &isOnline,
					Fingerprint:    best.Fingerprint,
					Sources:        sources,
				})
			}
		}
	}

	response := MangaLibraryResponse{
		Items: items,
		Total: len(items),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

type MangaResponse struct {
	SeriesTitle    string          `json:"seriesTitle"`
	FileName       string          `json:"fileName"`
	Metadata       *manga.Metadata `json:"metadata"`
	ParserVersion  string          `json:"parserVersion"`
	ID             int64           `json:"id"`
	FolderID       *int64          `json:"folderId"`
	Title          string          `json:"title"`
	PageCount      int             `json:"pageCount"`
	CurrentPage    int             `json:"currentPage"`
	Location       string          `json:"location,omitempty"`
	FileExtension  string          `json:"fileExtension"`
	Format         string          `json:"format"`
	UpdatedAt      *time.Time      `json:"updatedAt"`
	HiddenFromHome bool            `json:"hiddenFromHome,omitempty"`
	DeviceID       *int64          `json:"deviceId,omitempty"`
	DeviceName     string          `json:"deviceName,omitempty"`
	Online         *bool           `json:"online,omitempty"`
	Fingerprint    string          `json:"fingerprint,omitempty"`
	Sources        []MangaSource   `json:"sources,omitempty"`
}

type MangaLibraryResponse struct {
	Items []MangaResponse `json:"items"`
	Total int             `json:"total"`
}

type MediaFolderUpdateRequest struct {
	FolderID *int64 `json:"folderId"`
}

func (h *MangaHandler) deviceMangaByID(r *http.Request, id int64) (*db.DeviceMangaRow, int, error) {
	if h.Hub == nil || id >= 0 {
		return nil, http.StatusNotFound, fmt.Errorf("manga not found")
	}
	user := GetUser(r.Context())
	if user == nil {
		return nil, http.StatusUnauthorized, fmt.Errorf("unauthorized")
	}
	dm, err := h.DB.GetUserDeviceMangaByID(user.ID, -id)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if dm == nil {
		return nil, http.StatusNotFound, fmt.Errorf("manga not found")
	}
	return dm, 0, nil
}

func (h *MangaHandler) fetchDevicePage(ctx context.Context, userID int64, dm *db.DeviceMangaRow, page int) (devicesync.PageResult, int, error) {
	if h.Hub == nil {
		return devicesync.PageResult{}, http.StatusServiceUnavailable, devicesync.ErrDeviceOffline
	}
	candidates := []int64{dm.DeviceID}
	if others, err := h.DB.DeviceIDsForFingerprint(userID, dm.Fingerprint); err == nil {
		for _, id := range others {
			if id != dm.DeviceID {
				candidates = append(candidates, id)
			}
		}
	}
	var lastErr error
	for _, devID := range candidates {
		if !h.Hub.IsOnline(devID) {
			continue
		}
		res, err := h.Hub.FetchPage(ctx, devID, dm.Fingerprint, page)
		if err != nil {
			lastErr = err
			if errors.Is(err, devicesync.ErrDeviceOffline) {
				continue
			}
			if errors.Is(err, devicesync.ErrRequestTimedOut) {
				return devicesync.PageResult{}, http.StatusGatewayTimeout, err
			}
			return devicesync.PageResult{}, http.StatusBadGateway, err
		}
		if res.Status != http.StatusOK {
			if res.Status == http.StatusNotFound && len(candidates) > 1 {
				lastErr = fmt.Errorf("%s", res.Error)
				continue
			}
			return res, res.Status, fmt.Errorf("%s", res.Error)
		}
		return res, http.StatusOK, nil
	}
	if lastErr != nil {
		return devicesync.PageResult{}, http.StatusServiceUnavailable, lastErr
	}
	return devicesync.PageResult{}, http.StatusServiceUnavailable, devicesync.ErrDeviceOffline
}

func (h *MangaHandler) HandleMangaPage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	pageIndex, err := strconv.Atoi(r.PathValue("page"))
	if err != nil || pageIndex < 0 {
		http.Error(w, "Invalid page number", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if pageIndex >= dm.PageCount {
			http.Error(w, "Page not found", http.StatusNotFound)
			return
		}
		user := GetUser(r.Context())
		res, status, err := h.fetchDevicePage(r.Context(), user.ID, dm, pageIndex)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", res.ContentType)
		w.Header().Set("Cache-Control", "private, no-transform")
		w.Header().Set("X-Ohara-Representation", "original")
		w.Header().Set("Content-Length", strconv.Itoa(len(res.Data)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(res.Data)
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	h.serveMangaPage(w, r, m, pageIndex, "private, no-transform")
}

func (h *MangaHandler) HandleMangaCover(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if h.Covers != nil {
			if file, err := h.Covers.OpenDeviceCover(dm.Fingerprint); err == nil {
				defer file.Close()
				if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
					w.Header().Set("Content-Type", "image/jpeg")
					w.Header().Set("Cache-Control", "private, no-cache, no-transform")
					w.Header().Set("ETag", strconv.Quote(info.Name()))
					w.Header().Set("X-Ohara-Representation", "compressed")
					w.Header().Set("X-Content-Type-Options", "nosniff")
					http.ServeContent(w, r, info.Name(), info.ModTime(), file)
					return
				}
			}
		}
		user := GetUser(r.Context())
		res, status, err := h.fetchDevicePage(r.Context(), user.ID, dm, 0)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if h.Covers != nil {
			if thumb, err := h.Covers.SaveDeviceCover(dm.Fingerprint, res.Data); err == nil {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Cache-Control", "private, no-cache, no-transform")
				w.Header().Set("X-Ohara-Representation", "compressed")
				w.Header().Set("Content-Length", strconv.Itoa(len(thumb)))
				w.Header().Set("X-Content-Type-Options", "nosniff")
				if r.Method != http.MethodHead {
					_, _ = w.Write(thumb)
				}
				return
			}
		}
		w.Header().Set("Content-Type", res.ContentType)
		w.Header().Set("Cache-Control", "private, no-store, no-transform")
		w.Header().Set("X-Ohara-Representation", "original")
		w.Header().Set("Content-Length", strconv.Itoa(len(res.Data)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodHead {
			_, _ = w.Write(res.Data)
		}
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if h.Covers != nil {
		if file, err := h.Covers.Open(m.Path); err == nil {
			defer file.Close()
			if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Cache-Control", "private, no-cache, no-transform")
				w.Header().Set("ETag", strconv.Quote(info.Name()))
				w.Header().Set("X-Ohara-Representation", "compressed")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				http.ServeContent(w, r, info.Name(), info.ModTime(), file)
				return
			}
		}
	}
	format := manga.FormatForPath(m.Path)
	switch format {
	case manga.FormatCBZ:
		h.serveMangaPage(w, r, m, 0, "private, no-store, no-transform")
	case manga.FormatEPUB:
		var (
			raw         []byte
			contentType string
			err         error
		)
		if h.OpenLANFile != nil {
			file, _, _, openErr := h.OpenLANFile(m.ID)
			if openErr != nil {
				http.Error(w, "Cover not found", http.StatusNotFound)
				return
			}
			raw, contentType, err = manga.ExtractEPUBCoverFile(file)
		} else {
			raw, contentType, err = manga.ExtractEPUBCover(m.Path)
		}
		if err != nil {
			http.Error(w, "Cover not found", http.StatusNotFound)
			return
		}
		if h.Covers != nil {
			if thumb, saveErr := h.Covers.SaveCover(m.Path, raw); saveErr == nil {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Cache-Control", "private, no-cache, no-transform")
				w.Header().Set("X-Ohara-Representation", "compressed")
				w.Header().Set("Content-Length", strconv.Itoa(len(thumb)))
				w.Header().Set("X-Content-Type-Options", "nosniff")
				if r.Method != http.MethodHead {
					_, _ = w.Write(thumb)
				}
				return
			}
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, no-store, no-transform")
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodHead {
			_, _ = w.Write(raw)
		}
	default:
		// PDFs show a typographic cover until pdf.js uploads page 1 via PUT /api/manga/{id}/cover.
		http.Error(w, "Cover not found", http.StatusNotFound)
	}
}

func (h *MangaHandler) HandleMangaCoverUpload(w http.ResponseWriter, r *http.Request) {
	if h.Covers == nil {
		http.Error(w, "Cover cache unavailable", http.StatusServiceUnavailable)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	const maxCoverUploadBytes = 2 << 20
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCoverUploadBytes))
	if err != nil || len(raw) == 0 {
		http.Error(w, "Invalid cover image", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if _, err := h.Covers.SaveDeviceCover(dm.Fingerprint, raw); err != nil {
			http.Error(w, "Invalid cover image", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if _, err := h.Covers.SaveCover(m.Path, raw); err != nil {
		http.Error(w, "Invalid cover image", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MangaHandler) fetchDeviceFileRange(ctx context.Context, userID int64, dm *db.DeviceMangaRow, offset, length int64) (devicesync.FileRangeResult, int, error) {
	if h.Hub == nil {
		return devicesync.FileRangeResult{}, http.StatusServiceUnavailable, devicesync.ErrDeviceOffline
	}
	candidates := []int64{dm.DeviceID}
	if others, err := h.DB.DeviceIDsForFingerprint(userID, dm.Fingerprint); err == nil {
		for _, id := range others {
			if id != dm.DeviceID {
				candidates = append(candidates, id)
			}
		}
	}
	var lastErr error
	for _, devID := range candidates {
		if !h.Hub.IsOnline(devID) {
			continue
		}
		res, err := h.Hub.FetchFileRange(ctx, devID, dm.Fingerprint, offset, length)
		if err != nil {
			lastErr = err
			if errors.Is(err, devicesync.ErrDeviceOffline) {
				continue
			}
			if errors.Is(err, devicesync.ErrRequestTimedOut) {
				return devicesync.FileRangeResult{}, http.StatusGatewayTimeout, err
			}
			return devicesync.FileRangeResult{}, http.StatusBadGateway, err
		}
		if res.Status != http.StatusOK {
			if res.Status == http.StatusNotFound && len(candidates) > 1 {
				lastErr = fmt.Errorf("%s", res.Error)
				continue
			}
			return res, res.Status, fmt.Errorf("%s", res.Error)
		}
		return res, http.StatusOK, nil
	}
	if lastErr != nil {
		return devicesync.FileRangeResult{}, http.StatusServiceUnavailable, lastErr
	}
	return devicesync.FileRangeResult{}, http.StatusServiceUnavailable, devicesync.ErrDeviceOffline
}

func parseByteRange(header string, totalSize int64) (start, end int64, hasRange bool, err error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0, totalSize - 1, false, nil
	}
	spec, ok := strings.CutPrefix(header, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return 0, 0, false, fmt.Errorf("unsupported range")
	}
	startStr, endStr, found := strings.Cut(strings.TrimSpace(spec), "-")
	if !found {
		return 0, 0, false, fmt.Errorf("invalid range")
	}
	if startStr == "" {
		suffix, parseErr := strconv.ParseInt(endStr, 10, 64)
		if parseErr != nil || suffix <= 0 {
			return 0, 0, false, fmt.Errorf("invalid suffix range")
		}
		if suffix > totalSize {
			suffix = totalSize
		}
		return totalSize - suffix, totalSize - 1, true, nil
	}
	s, parseErr := strconv.ParseInt(startStr, 10, 64)
	if parseErr != nil || s < 0 || s >= totalSize {
		return 0, 0, false, fmt.Errorf("range start out of bounds")
	}
	e := totalSize - 1
	if endStr != "" {
		parsedEnd, endErr := strconv.ParseInt(endStr, 10, 64)
		if endErr != nil || parsedEnd < s {
			return 0, 0, false, fmt.Errorf("invalid range end")
		}
		if parsedEnd < e {
			e = parsedEnd
		}
	}
	return s, e, true, nil
}

func (h *MangaHandler) HandleMangaFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		user := GetUser(r.Context())
		meta, status, err := h.fetchDeviceFileRange(r.Context(), user.ID, dm, 0, 0)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			http.Error(w, err.Error(), status)
			return
		}
		totalSize := meta.TotalSize
		contentType := meta.ContentType
		if contentType == "" {
			contentType = manga.ContentTypeForFormat(manga.FormatForPath(dm.Filename))
		}

		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "private, no-transform")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", "inline")

		rangeHeader := r.Header.Get("Range")
		if r.Method == http.MethodHead && rangeHeader == "" {
			w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
			return
		}
		if totalSize == 0 {
			w.Header().Set("Content-Length", "0")
			return
		}
		start, end, hasRange, rangeErr := parseByteRange(rangeHeader, totalSize)
		if rangeErr != nil {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			http.Error(w, "Requested Range Not Satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		length := end - start + 1
		w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		if hasRange {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
			w.WriteHeader(http.StatusPartialContent)
		}
		if r.Method == http.MethodHead {
			return
		}

		flusher, canFlush := w.(http.Flusher)
		maxChunk := devicesync.MaxFileChunkBytes()
		pos := start
		remaining := length
		for remaining > 0 {
			if r.Context().Err() != nil {
				return
			}
			want := min(remaining, maxChunk)
			chunk, _, err := h.fetchDeviceFileRange(r.Context(), user.ID, dm, pos, want)
			if err != nil {
				return
			}
			if len(chunk.Data) == 0 {
				return
			}
			if _, err := w.Write(chunk.Data); err != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
			pos += int64(len(chunk.Data))
			remaining -= int64(len(chunk.Data))
		}
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	var (
		file *os.File
		info fs.FileInfo
		name string
	)
	if h.OpenLANFile != nil {
		file, info, name, err = h.OpenLANFile(m.ID)
	} else {
		file, err = os.Open(m.Path)
		if err == nil {
			info, err = file.Stat()
			name = filepath.Base(m.Path)
		}
	}
	if err != nil {
		if file != nil {
			file.Close()
		}
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	defer file.Close()
	if !info.Mode().IsRegular() {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	format := manga.FormatForPath(name)
	w.Header().Set("Content-Type", manga.ContentTypeForFormat(format))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-transform")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func (h *MangaHandler) openArchive(m *db.MangaRow) (*manga.Archive, error) {
	if h.OpenLANArchive != nil {
		return h.OpenLANArchive(m.ID)
	}
	return manga.Open(m.Path)
}

func (h *MangaHandler) displayPage(m *db.MangaRow, storedPage int) int {
	if manga.FormatForPath(m.Path) != manga.FormatCBZ {
		return storedPage
	}
	archive, err := h.openArchive(m)
	if err != nil {
		return storedPage
	}
	defer archive.Close()
	return archive.DisplayPage(storedPage)
}

func (h *MangaHandler) serveMangaPage(w http.ResponseWriter, r *http.Request, m *db.MangaRow, pageIndex int, cacheControl string) {
	archive, err := h.openArchive(m)
	if err != nil {
		http.Error(w, "Page not found", http.StatusNotFound)
		return
	}
	defer archive.Close()
	if pageIndex >= len(archive.Pages) {
		http.Error(w, "Page not found", http.StatusNotFound)
		return
	}
	rc, err := archive.OpenPage(pageIndex)
	if err != nil {
		http.Error(w, "Page not found", http.StatusNotFound)
		return
	}
	defer rc.Close()

	// Sniff a bounded prefix without decoding image pixels or buffering the
	// whole entry. Peek leaves these bytes available for the subsequent copy.
	reader := bufio.NewReader(rc)
	prefix, err := reader.Peek(512)
	if err != nil && err != io.EOF {
		http.Error(w, "Failed to read page", http.StatusInternalServerError)
		return
	}
	contentType := http.DetectContentType(prefix)
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp" {
		http.Error(w, "Unsupported page image", http.StatusUnsupportedMediaType)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Ohara-Representation", "original")
	w.Header().Set("Content-Length", strconv.FormatUint(archive.Pages[pageIndex].Size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead || r.Context().Err() != nil {
		return
	}
	if _, err := io.Copy(w, reader); err != nil && r.Context().Err() == nil && h.Log != nil {
		h.Log.Error("[manga] original page stream failed manga=%d page=%d err=%v", m.ID, pageIndex, err)
	}
}

func (h *MangaHandler) HandleMangaDelete(w http.ResponseWriter, r *http.Request) {
	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	if err := h.DB.DeleteManga(m.ID); err != nil {
		if h.Log != nil {
			h.Log.Error("[manga] delete failed manga=%d err=%v", m.ID, err)
		}
		http.Error(w, "Failed to delete manga", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MangaHandler) HandleMangaUpload(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id >= 0 {
		http.Error(w, "Only locally streamed device chapters can be uploaded", http.StatusBadRequest)
		return
	}
	dm, status, err := h.deviceMangaByID(r, id)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if hostedFPs, err := h.DB.HostedFingerprints(); err == nil {
		for _, fp := range hostedFPs {
			if fp == dm.Fingerprint {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "Already hosted on server", "code": "already_exists"})
				return
			}
		}
	}
	var req struct {
		FolderID *int64 `json:"folderId"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
	}
	var folderID *int64
	if req.FolderID != nil && *req.FolderID > 0 {
		if !validMediaFolder(w, h.DB, req.FolderID) {
			return
		}
		folderID = req.FolderID
	}

	user := GetUser(r.Context())
	fileName, err := sanitizeUploadFileName(dm.Filename)
	if err != nil {
		http.Error(w, "Invalid filename", http.StatusBadRequest)
		return
	}
	profile := "device:" + dm.Fingerprint
	if existing, err := h.DB.FindPendingDeviceUploadSession(user.ID, profile); err == nil && existing != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":          true,
			"uploadId":    existing.ID,
			"fingerprint": dm.Fingerprint,
			"filename":    existing.Filename,
			"status":      existing.Status,
			"folderId":    existing.FolderID,
		})
		return
	}

	candidates := []int64{dm.DeviceID}
	if others, err := h.DB.DeviceIDsForFingerprint(user.ID, dm.Fingerprint); err == nil {
		for _, devID := range others {
			if devID != dm.DeviceID {
				candidates = append(candidates, devID)
			}
		}
	}
	onlineCandidates := make([]int64, 0, len(candidates))
	for _, devID := range candidates {
		if h.Hub.IsOnline(devID) {
			onlineCandidates = append(onlineCandidates, devID)
		}
	}
	if len(onlineCandidates) == 0 {
		http.Error(w, fmt.Sprintf("%s is currently offline", dm.DeviceName), http.StatusServiceUnavailable)
		return
	}

	uploadID, err := newUploadID()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.DB.CreateUploadSession(db.UploadSession{
		ID:          uploadID,
		UserID:      user.ID,
		Filename:    fileName,
		Size:        0,
		Profile:     profile,
		ChunkSize:   DefaultUploadChunkSize,
		TotalChunks: 0,
		Status:      db.UploadStatusQueued,
		FolderID:    folderID,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	for _, devID := range onlineCandidates {
		if err := h.Hub.RequestUpload(devID, dm.Fingerprint, folderID, uploadID); err == nil {
			h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
			writeJSON(w, http.StatusAccepted, map[string]any{
				"ok":          true,
				"uploadId":    uploadID,
				"fingerprint": dm.Fingerprint,
				"filename":    fileName,
				"status":      db.UploadStatusQueued,
				"folderId":    folderID,
			})
			return
		}
	}
	_ = h.DB.CancelUploadSession(uploadID)
	http.Error(w, fmt.Sprintf("%s is currently offline", dm.DeviceName), http.StatusServiceUnavailable)
}

func (h *MangaHandler) HandleMangaFolderUpdate(w http.ResponseWriter, r *http.Request) {
	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	var req MediaFolderUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if !validMediaFolder(w, h.DB, req.FolderID) {
		return
	}

	if err := h.DB.UpdateMangaFolder(m.ID, req.FolderID); err != nil {
		if h.Log != nil {
			h.Log.Error("[manga] folder update failed manga=%d folder=%v err=%v", m.ID, req.FolderID, err)
		}
		http.Error(w, "Failed to move manga", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MangaHandler) HandleMangaProgress(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	pageIndex, err := strconv.Atoi(r.PathValue("page"))
	if err != nil || pageIndex < 0 {
		http.Error(w, "Invalid page number", http.StatusBadRequest)
		return
	}

	var body struct {
		Location  string `json:"location"`
		PageCount int    `json:"pageCount"`
	}
	if r.Body != nil {
		if decErr := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); decErr != nil && !errors.Is(decErr, io.EOF) {
			http.Error(w, "Invalid progress payload", http.StatusBadRequest)
			return
		}
	}
	location := strings.TrimSpace(body.Location)

	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		format := manga.FormatForPath(dm.Filename)
		effectivePageCount := dm.PageCount
		if body.PageCount > 0 && format == manga.FormatPDF && body.PageCount != dm.PageCount {
			if err := h.DB.UpdateDeviceMangaPageCount(dm.Fingerprint, body.PageCount); err == nil {
				dm.PageCount = body.PageCount
				effectivePageCount = body.PageCount
			}
		}
		if pageIndex >= effectivePageCount && !(format == manga.FormatEPUB && pageIndex <= 100) {
			http.Error(w, "Invalid page number", http.StatusBadRequest)
			return
		}
		user := GetUser(r.Context())
		if err := h.DB.UpsertDeviceMangaProgressWithLocation(user.ID, dm, pageIndex, location); err != nil {
			http.Error(w, "Failed to save progress", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	format := manga.FormatForPath(m.Path)
	effectivePageCount := m.PageCount
	if body.PageCount > 0 && format == manga.FormatPDF && body.PageCount != m.PageCount {
		if err := h.DB.UpdateMangaPageCount(m.ID, body.PageCount); err == nil {
			m.PageCount = body.PageCount
			effectivePageCount = body.PageCount
		}
	}
	if h.OpenLANArchive != nil && pageIndex >= effectivePageCount && !(format == manga.FormatEPUB && pageIndex <= 100) {
		http.Error(w, "Invalid page number", http.StatusBadRequest)
		return
	}

	user := GetUser(r.Context())
	storedPage := pageIndex
	if format == manga.FormatCBZ {
		if archive, err := h.openArchive(m); err == nil {
			storedPage = archive.StoredPage(pageIndex)
			archive.Close()
		} else if h.OpenLANArchive != nil {
			http.NotFound(w, r)
			return
		}
	}
	if err := h.DB.UpsertMangaProgressWithLocation(user.ID, m.ID, storedPage, location); err != nil {
		if h.Log != nil {
			h.Log.Error("[manga] progress save failed manga=%d page=%d err=%v", m.ID, pageIndex, err)
		}
		http.Error(w, "Failed to save progress", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MangaHandler) HandleHideMangaFromHome(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		http.NotFound(w, r)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if err := h.DB.HideLANHistory(GetUser(r.Context()).ID, dm.Fingerprint); err != nil {
			http.Error(w, "Failed to remove chapter from Home", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.DB.HideMangaFromHome(GetUser(r.Context()).ID, id); err != nil {
		http.Error(w, "Failed to remove chapter from Home", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MangaHandler) HandleMangaInfo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		user := GetUser(r.Context())
		chapters := h.seriesChaptersForDevice(user.ID, dm)
		page := 0
		if dm.UpdatedAt != nil {
			if dm.DisplayPage != nil {
				page = *dm.DisplayPage
			} else {
				page = dm.Progress
			}
		}
		online := false
		if ids, err := h.DB.DeviceIDsForFingerprint(user.ID, dm.Fingerprint); err == nil {
			for _, devID := range ids {
				if h.Hub.IsOnline(devID) {
					online = true
					break
				}
			}
		}
		var folderID *int64
		if trimmed := strings.TrimSpace(dm.SeriesTitle); trimmed != "" {
			if roots, err := h.DB.ListFolderChildren(nil); err == nil {
				for _, f := range roots {
					if strings.EqualFold(strings.TrimSpace(f.Name), trimmed) {
						fid := f.ID
						folderID = &fid
						break
					}
				}
			}
			if folderID == nil {
				vid := db.VirtualFolderID(trimmed)
				folderID = &vid
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(MangaDetailResponse{
			Chapters:      chapters,
			ID:            -dm.ID,
			FolderID:      folderID,
			Title:         dm.Title,
			SeriesTitle:   dm.SeriesTitle,
			FileName:      dm.Filename,
			FileExtension: filepath.Ext(dm.Filename),
			Format:        manga.FormatForPath(dm.Filename),
			Metadata:      dm.Metadata,
			ParserVersion: dm.ParserVersion,
			Path:          dm.Filename,
			PageCount:     dm.PageCount,
			CurrentPage:   page,
			Location:      dm.Location,
			DeviceName:    dm.DeviceName,
			Online:        &online,
			Fingerprint:   dm.Fingerprint,
		})
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	chapters, err := h.DB.MangaChapters(m)
	if err != nil {
		http.Error(w, "Failed to load chapters", http.StatusInternalServerError)
		return
	}
	page := 0
	location := ""
	if user := GetUser(r.Context()); user != nil {
		page, location, err = h.readingState(user.ID, m)
		if err != nil {
			http.Error(w, "Failed to fetch progress", http.StatusInternalServerError)
			return
		}
	}
	hostedFP := ""
	if fps, err := h.DB.HostedFingerprints(); err == nil {
		hostedFP = fps[m.ID]
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(MangaDetailResponse{
		Chapters:      chapters,
		ID:            m.ID,
		FolderID:      m.FolderID,
		Title:         m.Title,
		SeriesTitle:   m.SeriesTitle,
		FileName:      filepath.Base(m.Path),
		FileExtension: filepath.Ext(m.Path),
		Format:        manga.FormatForPath(m.Path),
		Metadata:      m.Metadata,
		ParserVersion: m.ParserVersion,
		Path:          m.Path,
		PageCount:     m.PageCount,
		CurrentPage:   page,
		Location:      location,
		Fingerprint:   hostedFP,
	})
}

func (h *MangaHandler) seriesChaptersForDevice(userID int64, current *db.DeviceMangaRow) []db.ChapterSummary {
	series := strings.TrimSpace(current.SeriesTitle)
	if series == "" {
		return []db.ChapterSummary{{
			ID:        -current.ID,
			Title:     current.Title,
			FileName:  current.Filename,
			Metadata:  current.Metadata,
			PageCount: current.PageCount,
		}}
	}
	all, err := h.DB.ListUserDeviceManga(userID)
	if err != nil {
		return []db.ChapterSummary{}
	}
	onlineDevices := h.Hub.OnlineDevices()
	seen := make(map[string]db.ChapterSummary)
	var order []string
	for _, row := range all {
		if !strings.EqualFold(strings.TrimSpace(row.SeriesTitle), series) || row.PageCount <= 0 {
			continue
		}
		if _, ok := seen[row.Fingerprint]; !ok {
			order = append(order, row.Fingerprint)
			seen[row.Fingerprint] = db.ChapterSummary{
				ID:        -row.ID,
				Title:     row.Title,
				FileName:  row.Filename,
				Metadata:  row.Metadata,
				PageCount: row.PageCount,
			}
		} else if onlineDevices[row.DeviceID] {
			seen[row.Fingerprint] = db.ChapterSummary{
				ID:        -row.ID,
				Title:     row.Title,
				FileName:  row.Filename,
				Metadata:  row.Metadata,
				PageCount: row.PageCount,
			}
		}
	}
	result := make([]db.ChapterSummary, 0, len(order))
	for _, fp := range order {
		result = append(result, seen[fp])
	}
	return result
}

type MangaDetailResponse struct {
	Chapters      []db.ChapterSummary `json:"chapters"`
	SeriesTitle   string              `json:"seriesTitle"`
	FileName      string              `json:"fileName"`
	FileExtension string              `json:"fileExtension"`
	Format        string              `json:"format"`
	Metadata      *manga.Metadata     `json:"metadata"`
	ParserVersion string              `json:"parserVersion"`
	ID            int64               `json:"id"`
	FolderID      *int64              `json:"folderId"`
	Title         string              `json:"title"`
	Path          string              `json:"path"`
	PageCount     int                 `json:"pageCount"`
	CurrentPage   int                 `json:"currentPage"`
	Location      string              `json:"location,omitempty"`
	DeviceName    string              `json:"deviceName,omitempty"`
	Online        *bool               `json:"online,omitempty"`
	Fingerprint   string              `json:"fingerprint,omitempty"`
}

func (h *MangaHandler) HandleMangaResume(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if id < 0 {
		dm, status, err := h.deviceMangaByID(r, id)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		page := 0
		if dm.UpdatedAt != nil {
			if dm.DisplayPage != nil {
				page = *dm.DisplayPage
			} else {
				page = dm.Progress
			}
		}
		http.Redirect(w, r, fmt.Sprintf("/reader?manga=%d&page=%d&total=%d", -dm.ID, page, dm.PageCount), http.StatusFound)
		return
	}

	m, status, err := h.mangaByID(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	user := GetUser(r.Context())
	page, err := h.readingPage(user.ID, m)
	if err != nil {
		http.Error(w, "Failed to fetch progress", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/reader?manga=%d&page=%d&total=%d", m.ID, page, m.PageCount), http.StatusFound)
}

func (h *MangaHandler) readingState(userID int64, m *db.MangaRow) (int, string, error) {
	progress, err := h.DB.GetMangaReadingProgress(userID, m.ID)
	if err != nil || progress == nil {
		return 0, "", err
	}
	return h.displayPage(m, progress.Page), progress.Location, nil
}

func (h *MangaHandler) readingPage(userID int64, m *db.MangaRow) (int, error) {
	page, _, err := h.readingState(userID, m)
	return page, err
}
