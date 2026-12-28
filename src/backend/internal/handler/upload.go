package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
	"ohara/src/internal/scanner"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type lockEntry struct {
	mu   sync.Mutex
	refs int
}

type keyedLocker struct {
	mu    sync.Mutex
	locks map[string]*lockEntry
}

func (l *keyedLocker) lock(key string) func() {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = make(map[string]*lockEntry)
	}
	entry, ok := l.locks[key]
	if !ok {
		entry = &lockEntry{}
		l.locks[key] = entry
	}
	entry.refs++
	l.mu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		l.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(l.locks, key)
		}
		l.mu.Unlock()
	}
}

type UploadHandler struct {
	DB          *db.DB
	sc          *scanner.Scanner
	Log         *logger.Logger
	Hub         *devicesync.Hub
	dataDir     string
	uploadLocks keyedLocker
	nameLocks   keyedLocker
}

func NewUploadHandler(database *db.DB, sc *scanner.Scanner, log *logger.Logger, dataDir string) *UploadHandler {
	if database != nil {
		if err := database.ResetStaleAssemblingUploads(); err != nil && log != nil {
			log.Warn("[upload] failed to reset stale assembling uploads err=%v", err)
		}
		if err := database.CancelStaleQueuedUploads(); err != nil && log != nil {
			log.Warn("[upload] failed to cancel stale queued uploads err=%v", err)
		}
	}
	return &UploadHandler{DB: database, sc: sc, Log: log, dataDir: dataDir}
}

const (
	DefaultUploadChunkSize = 4 << 20
	MaxUploadChunkSize     = 16 << 20
	MaxUploadSize          = 5 << 30
)

type ChunkedUploadInitRequest struct {
	UploadID     string `json:"uploadId"`
	FileName     string `json:"filename"`
	Size         int64  `json:"size"`
	Profile      string `json:"profile"`
	LastModified int64  `json:"lastModified"`
	FolderID     *int64 `json:"folderId"`
}

type ChunkedUploadMetadata struct {
	ID        string    `json:"id"`
	FileName  string    `json:"filename"`
	Size      int64     `json:"size"`
	Profile   string    `json:"profile"`
	ChunkSize int64     `json:"chunkSize"`
	CreatedAt time.Time `json:"createdAt"`
}

func (h *UploadHandler) HandleUploadsList(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	sessions, err := h.DB.ListPendingUploadSessions(user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	items := make([]map[string]any, 0, len(sessions))
	for _, pending := range sessions {
		session := pending.UploadSession
		uploaded, err := h.DB.ListUploadChunkIndexes(session.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		item := map[string]any{
			"uploadId":       session.ID,
			"filename":       session.Filename,
			"profile":        session.Profile,
			"size":           session.Size,
			"lastModified":   session.LastModified,
			"chunkSize":      session.ChunkSize,
			"totalChunks":    session.TotalChunks,
			"uploadedChunks": uploaded,
			"uploadedCount":  len(uploaded),
			"status":         session.Status,
			"folderId":       session.FolderID,
			"complete":       session.Status != db.UploadStatusQueued && session.TotalChunks > 0 && int64(len(uploaded)) == session.TotalChunks,
			"createdAt":      session.CreatedAt,
			"updatedAt":      session.UpdatedAt,
		}
		if session.ErrorMessage.Valid && session.ErrorMessage.String != "" {
			item["error"] = session.ErrorMessage.String
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{"uploads": items})
}

func (h *UploadHandler) HandleUploadNameCheck(w http.ResponseWriter, r *http.Request) {
	if GetUser(r.Context()) == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		Filenames []string `json:"filenames"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid filenames", http.StatusBadRequest)
		return
	}
	names, err := h.existingUploadNames("")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	existing := make([]string, 0)
	for _, requested := range req.Filenames {
		name, err := sanitizeUploadFileName(requested)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, exists := names[strings.ToLower(name)]; exists {
			existing = append(existing, requested)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"existing": existing})
}

func (h *UploadHandler) HandleChunkedUploadInit(w http.ResponseWriter, r *http.Request) {
	var req ChunkedUploadInitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	fileName, err := sanitizeUploadFileName(req.FileName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Size <= 0 || req.Size > MaxUploadSize {
		http.Error(w, fmt.Sprintf("file size must be between 1 byte and %d bytes", MaxUploadSize), http.StatusBadRequest)
		return
	}
	if !isSupportedUploadFile(fileName) {
		http.Error(w, "Unsupported file type", http.StatusUnsupportedMediaType)
		return
	}

	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if !h.validUploadFolder(w, req.FolderID) {
		return
	}

	resumed := false
	var session *db.UploadSession
	if req.UploadID != "" {
		if !isValidUploadID(req.UploadID) {
			http.Error(w, "invalid upload id", http.StatusBadRequest)
			return
		}
		session, err = h.DB.GetUploadSession(req.UploadID, user.ID)
	} else {
		session, err = h.DB.FindResumableUploadSession(user.ID, fileName, req.Size, req.LastModified, req.Profile, req.FolderID)
		if err == nil && session == nil && strings.HasPrefix(req.Profile, "device:") {
			// Backwards compatibility with older companions that do not send uploadId:
			// claim the server-queued session or skip if the user cancelled it.
			pending, pendingErr := h.DB.FindPendingDeviceUploadSession(user.ID, req.Profile)
			if pendingErr != nil {
				err = pendingErr
			} else if pending != nil && pending.Status == db.UploadStatusPaused {
				http.Error(w, "upload paused", http.StatusConflict)
				return
			} else if pending != nil && pending.Status == db.UploadStatusQueued {
				session = pending
			} else if pending == nil {
				latestStatus, statusErr := h.DB.LatestDeviceUploadStatus(user.ID, req.Profile)
				if statusErr != nil {
					err = statusErr
				} else if latestStatus == db.UploadStatusCancelled {
					http.Error(w, "upload not found", http.StatusNotFound)
					return
				}
			}
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.UploadID != "" && (session == nil || session.Status == db.UploadStatusCancelled) {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	activatingQueued := false
	if session != nil {
		defer h.lockUpload(session.ID)()
		// Re-read after obtaining the lock: finalization or cancellation may have just finished.
		session, err = h.DB.GetUploadSession(session.ID, user.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if session == nil || session.Status == db.UploadStatusCancelled {
			http.Error(w, "upload not found", http.StatusNotFound)
			return
		}
		if strings.HasPrefix(session.Profile, "device:") && session.Status == db.UploadStatusPaused {
			http.Error(w, "upload paused", http.StatusConflict)
			return
		}
		if session.Status == db.UploadStatusQueued {
			if req.Profile != "" && session.Profile != req.Profile {
				http.Error(w, "source file or destination changed", http.StatusConflict)
				return
			}
			// A previously paused device upload returns to queued when resumed so we keep its chunks.
			if session.Size > 0 && session.Size == req.Size && session.LastModified == req.LastModified {
				activatingQueued = false
			} else {
				activatingQueued = true
			}
		} else {
			sameFolder := (session.FolderID == nil && req.FolderID == nil) ||
				(session.FolderID != nil && req.FolderID != nil && *session.FolderID == *req.FolderID)
			if session.Filename != fileName || session.Size != req.Size || session.LastModified != req.LastModified || session.Profile != req.Profile || !sameFolder {
				http.Error(w, "source file or destination changed", http.StatusConflict)
				return
			}
			if session.Status == db.UploadStatusComplete {
				writeJSON(w, http.StatusOK, map[string]any{
					"uploadId": session.ID, "status": session.Status, "folderId": session.FolderID,
					"chunkSize": session.ChunkSize, "totalChunks": session.TotalChunks,
					"uploadedChunks": []int{}, "resumed": true,
				})
				return
			}
		}
	}
	// Reserve the name under a lock before creating or activating a session. A second client
	// cannot start a conflicting upload while the first is still in progress.
	defer h.lockUploadName(fileName)()
	excludeID := ""
	if session != nil {
		excludeID = session.ID
	}
	if !h.requireAvailableUploadName(w, fileName, excludeID) {
		return
	}
	if session == nil {
		uploadID, err := newUploadID()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		session = &db.UploadSession{
			ID:           uploadID,
			UserID:       user.ID,
			Filename:     fileName,
			Size:         req.Size,
			Profile:      req.Profile,
			LastModified: req.LastModified,
			ChunkSize:    DefaultUploadChunkSize,
			TotalChunks:  totalChunksForSize(req.Size, DefaultUploadChunkSize),
			Status:       db.UploadStatusActive,
			TargetPath:   h.defaultTargetPath(fileName),
			FolderID:     req.FolderID,
		}
		if err := h.DB.CreateUploadSession(*session); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if activatingQueued {
		targetPath := h.defaultTargetPath(fileName)
		totalChunks := totalChunksForSize(req.Size, DefaultUploadChunkSize)
		destFolder := req.FolderID
		if destFolder == nil {
			destFolder = session.FolderID
		}
		if err := h.DB.ActivateQueuedUploadSession(session.ID, fileName, req.Size, req.LastModified, DefaultUploadChunkSize, totalChunks, targetPath, destFolder); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		session.Filename = fileName
		session.Size = req.Size
		session.LastModified = req.LastModified
		session.ChunkSize = DefaultUploadChunkSize
		session.TotalChunks = totalChunks
		session.TargetPath = targetPath
		session.FolderID = destFolder
		session.Status = db.UploadStatusActive
	} else {
		resumed = true
		if err := h.reconcileUploadChunks(session); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := h.DB.UpdateUploadSessionStatus(session.ID, db.UploadStatusActive); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		session.Status = db.UploadStatusActive
	}

	chunksDir := h.chunkedUploadChunksDir(session.ID)
	if err := os.MkdirAll(chunksDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	uploaded, err := h.DB.ListUploadChunkIndexes(session.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if h.Log != nil {
		h.Log.Info("[upload] chunked init id=%s name=%s resumed=%t size_mb=%.2f chunk_mb=%.2f", session.ID, fileName, resumed, float64(req.Size)/(1024*1024), float64(session.ChunkSize)/(1024*1024))
	}
	if strings.HasPrefix(session.Profile, "device:") && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"uploadId":       session.ID,
		"chunkSize":      session.ChunkSize,
		"totalChunks":    session.TotalChunks,
		"uploadedChunks": uploaded,
		"status":         session.Status,
		"folderId":       session.FolderID,
		"resumed":        resumed,
	})
}

func (h *UploadHandler) HandleChunkedUploadChunk(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}

	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	chunkIndex, err := strconv.Atoi(r.Header.Get("X-Chunk-Index"))
	if err != nil || chunkIndex < 0 {
		http.Error(w, "invalid X-Chunk-Index", http.StatusBadRequest)
		return
	}

	// Snapshot session state briefly without holding the lock across network I/O.
	unlock := h.lockUpload(uploadID)
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		unlock()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil || session.Status == db.UploadStatusCancelled || session.Status == db.UploadStatusComplete {
		unlock()
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if strings.HasPrefix(session.Profile, "device:") && session.Status == db.UploadStatusPaused {
		unlock()
		http.Error(w, "upload paused", http.StatusConflict)
		return
	}
	if int64(chunkIndex) >= session.TotalChunks {
		unlock()
		http.Error(w, "chunk index out of range", http.StatusBadRequest)
		return
	}
	expectedSize := expectedUploadChunkSize(session, chunkIndex)
	chunksDir := h.chunkedUploadChunksDir(uploadID)
	chunkPath := h.chunkedUploadChunkPath(uploadID, chunkIndex)
	unlock()

	if err := os.MkdirAll(chunksDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	dst, err := os.CreateTemp(chunksDir, fmt.Sprintf("%06d-*.tmp", chunkIndex))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tmpPath := dst.Name()
	limit := int64(MaxUploadChunkSize) + 1
	written, copyErr := io.Copy(dst, io.LimitReader(r.Body, limit))
	if copyErr == nil {
		copyErr = dst.Sync()
	}
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		if r.Context().Err() != nil {
			http.Error(w, "Chunk upload interrupted", http.StatusRequestTimeout)
			return
		}
		http.Error(w, copyErr.Error(), http.StatusInternalServerError)
		return
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		http.Error(w, closeErr.Error(), http.StatusInternalServerError)
		return
	}
	if written > MaxUploadChunkSize {
		_ = os.Remove(tmpPath)
		http.Error(w, "Chunk exceeds maximum allowed size", http.StatusRequestEntityTooLarge)
		return
	}
	if written != expectedSize {
		_ = os.Remove(tmpPath)
		http.Error(w, "Chunk size mismatch; please retry", http.StatusBadRequest)
		return
	}

	unlock = h.lockUpload(uploadID)
	session, err = h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		unlock()
		_ = os.Remove(tmpPath)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil || session.Status == db.UploadStatusCancelled {
		unlock()
		_ = os.Remove(tmpPath)
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if session.Status == db.UploadStatusComplete {
		unlock()
		_ = os.Remove(tmpPath)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if strings.HasPrefix(session.Profile, "device:") && session.Status == db.UploadStatusPaused {
		unlock()
		_ = os.Remove(tmpPath)
		http.Error(w, "upload paused", http.StatusConflict)
		return
	}
	if err := os.Rename(tmpPath, chunkPath); err != nil {
		unlock()
		_ = os.Remove(tmpPath)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.DB.UpsertUploadChunk(uploadID, chunkIndex, written, chunkPath); err != nil {
		unlock()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session.Status != db.UploadStatusPaused {
		if err := h.DB.UpdateUploadSessionStatus(uploadID, db.UploadStatusActive); err != nil {
			unlock()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	isDeviceUpload := strings.HasPrefix(session.Profile, "device:")
	unlock()

	if isDeviceUpload && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *UploadHandler) HandleChunkedUploadComplete(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}
	defer h.lockUpload(uploadID)()

	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil || session.Status == db.UploadStatusCancelled {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	// A client may lose the response after assembly succeeded. Repeating the
	// request must acknowledge that success rather than assemble deleted chunks.
	if session.Status == db.UploadStatusComplete {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true, "filename": session.Filename, "folderId": session.FolderID,
		})
		return
	}
	defer h.lockUploadName(session.Filename)()
	if !h.requireAvailableUploadName(w, session.Filename, session.ID) {
		return
	}
	if err := h.reconcileUploadChunks(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	uploaded, err := h.DB.ListUploadChunkIndexes(uploadID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if int64(len(uploaded)) != session.TotalChunks {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":          "missing chunks",
			"uploadedChunks": uploaded,
			"missingChunks":  missingChunkIndexes(uploaded, session.TotalChunks),
		})
		return
	}

	targetPath := session.TargetPath
	if targetPath == "" {
		targetPath = h.defaultTargetPath(session.Filename)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.DB.UpdateUploadSessionStatus(uploadID, db.UploadStatusAssembling); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tmpTarget := targetPath + ".upload-" + uploadID + ".tmp"
	if err := h.assembleChunkedUploadTo(session, tmpTarget); err != nil {
		_ = h.DB.FailUploadSession(uploadID, err)
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}

	f, err := os.Open(tmpTarget)
	if err != nil {
		_ = os.Remove(tmpTarget)
		_ = h.DB.FailUploadSession(uploadID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Failed to open assembled file"})
		return
	}
	info, err := manga.InspectFile(r.Context(), f, session.Filename)
	if err != nil {
		_ = os.Remove(tmpTarget)
		friendly := friendlyInspectError(session.Filename, err)
		_ = h.DB.FailUploadSession(uploadID, fmt.Errorf("%s", friendly))
		_ = h.DB.DeleteUploadChunks(uploadID)
		_ = os.RemoveAll(h.chunkedUploadDir(uploadID))
		if h.Log != nil {
			h.Log.Warn("[upload] invalid file id=%s name=%s err=%v", uploadID, session.Filename, err)
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code":  "invalid_file",
			"error": friendly,
		})
		return
	}

	if err := os.Rename(tmpTarget, targetPath); err != nil {
		_ = os.Remove(tmpTarget)
		_ = h.DB.FailUploadSession(uploadID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Failed to save uploaded file"})
		return
	}

	isDeviceUpload := strings.HasPrefix(session.Profile, "device:")
	mangaID, err := h.sc.IndexInspected(targetPath, session.FolderID, info, isDeviceUpload)
	if err != nil {
		_ = os.Remove(targetPath)
		_ = h.DB.FailUploadSession(uploadID, err)
		if h.Log != nil {
			h.Log.Error("[upload] index failed id=%s path=%s err=%v", uploadID, targetPath, err)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Failed to add file to library"})
		return
	}

	if err := h.DB.CompleteUploadSession(uploadID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = h.DB.DeleteUploadChunks(uploadID)
	_ = os.RemoveAll(h.chunkedUploadDir(uploadID))

	if h.Log != nil {
		h.Log.Info("[upload] chunked complete id=%s name=%s manga_id=%d path=%s", uploadID, session.Filename, mangaID, targetPath)
	}
	if h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "catalog"})
		if isDeviceUpload {
			h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"filename": session.Filename,
		"folderId": session.FolderID,
		"mangaId":  mangaID,
		"indexed":  true,
	})
}

func (h *UploadHandler) HandleChunkedUploadStatus(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}
	defer h.lockUpload(uploadID)()
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if err := h.reconcileUploadChunks(session); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	uploaded, err := h.DB.ListUploadChunkIndexes(uploadID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp := map[string]any{
		"uploadId":       session.ID,
		"filename":       session.Filename,
		"size":           session.Size,
		"chunkSize":      session.ChunkSize,
		"totalChunks":    session.TotalChunks,
		"uploadedChunks": uploaded,
		"uploadedCount":  len(uploaded),
		"status":         session.Status,
		"folderId":       session.FolderID,
		"complete":       int64(len(uploaded)) == session.TotalChunks,
		"missingChunks":  missingChunkIndexes(uploaded, session.TotalChunks),
	}
	if session.ErrorMessage.Valid && session.ErrorMessage.String != "" {
		resp["error"] = session.ErrorMessage.String
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *UploadHandler) HandleChunkedUploadPause(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}
	defer h.lockUpload(uploadID)()
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil || session.Status == db.UploadStatusCancelled || session.Status == db.UploadStatusComplete {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if strings.HasPrefix(session.Profile, "device:") && session.Status == db.UploadStatusPaused {
		http.Error(w, "upload paused", http.StatusConflict)
		return
	}
	if err := h.DB.UpdateUploadSessionStatus(uploadID, db.UploadStatusPaused); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if strings.HasPrefix(session.Profile, "device:") && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": db.UploadStatusPaused})
}

func (h *UploadHandler) HandleChunkedUploadCancel(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}
	defer h.lockUpload(uploadID)()
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if err := h.DB.CancelUploadSession(uploadID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.DB.DeleteUploadChunks(uploadID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.RemoveAll(h.chunkedUploadDir(uploadID)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if strings.HasPrefix(session.Profile, "device:") && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *UploadHandler) HandleChunkedUploadPauseAll(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	sessions, err := h.DB.ListPendingUploadSessions(user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	paused := 0
	touchedDevice := false
	for _, pending := range sessions {
		if pending.Status != db.UploadStatusActive && pending.Status != db.UploadStatusQueued {
			continue
		}
		unlock := h.lockUpload(pending.ID)
		current, getErr := h.DB.GetUploadSession(pending.ID, user.ID)
		if getErr == nil && current != nil && (current.Status == db.UploadStatusActive || current.Status == db.UploadStatusQueued) {
			if err := h.DB.UpdateUploadSessionStatus(current.ID, db.UploadStatusPaused); err == nil {
				paused++
				if strings.HasPrefix(current.Profile, "device:") {
					touchedDevice = true
				}
			}
		}
		unlock()
	}
	if touchedDevice && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paused": paused})
}

func (h *UploadHandler) resumeDeviceUpload(userID int64, session *db.UploadSession) (bool, error) {
	if !strings.HasPrefix(session.Profile, "device:") {
		return false, nil
	}
	if h.Hub == nil {
		return false, devicesync.ErrDeviceOffline
	}
	fingerprint := strings.TrimPrefix(session.Profile, "device:")
	deviceIDs, err := h.DB.DeviceIDsForFingerprint(userID, fingerprint)
	if err != nil {
		return false, err
	}
	var onlineID int64
	for _, devID := range deviceIDs {
		if h.Hub.IsOnline(devID) {
			onlineID = devID
			break
		}
	}
	if onlineID == 0 {
		return false, devicesync.ErrDeviceOffline
	}

	unlock := h.lockUpload(session.ID)
	current, err := h.DB.GetUploadSession(session.ID, userID)
	if err != nil {
		unlock()
		return false, err
	}
	if current == nil || (current.Status != db.UploadStatusPaused && current.Status != db.UploadStatusFailed) {
		unlock()
		return false, nil
	}
	if err := h.DB.UpdateUploadSessionStatus(current.ID, db.UploadStatusQueued); err != nil {
		unlock()
		return false, err
	}
	unlock()

	if err := h.Hub.RequestUpload(onlineID, fingerprint, current.FolderID, current.ID); err != nil {
		unlock = h.lockUpload(current.ID)
		_ = h.DB.UpdateUploadSessionStatus(current.ID, db.UploadStatusPaused)
		unlock()
		return false, err
	}
	return true, nil
}

func (h *UploadHandler) HandleChunkedUploadResume(w http.ResponseWriter, r *http.Request) {
	uploadID := r.PathValue("id")
	if !isValidUploadID(uploadID) {
		http.Error(w, "invalid upload id", http.StatusBadRequest)
		return
	}
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	session, err := h.DB.GetUploadSession(uploadID, user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if session == nil || session.Status == db.UploadStatusCancelled || session.Status == db.UploadStatusComplete {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	resumed, err := h.resumeDeviceUpload(user.ID, session)
	if err != nil {
		if err == devicesync.ErrDeviceOffline {
			http.Error(w, "Device is currently offline", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if resumed && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": db.UploadStatusQueued})
}

func (h *UploadHandler) HandleChunkedUploadResumeAll(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	sessions, err := h.DB.ListPendingUploadSessions(user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resumed := 0
	for i := range sessions {
		session := sessions[i].UploadSession
		if session.Status != db.UploadStatusPaused || !strings.HasPrefix(session.Profile, "device:") {
			continue
		}
		ok, err := h.resumeDeviceUpload(user.ID, &session)
		if err != nil {
			continue
		}
		if ok {
			resumed++
		}
	}
	if resumed > 0 && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resumed": resumed})
}

func (h *UploadHandler) HandleChunkedUploadCancelAll(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	sessions, err := h.DB.ListPendingUploadSessions(user.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	cancelled := 0
	touchedDevice := false
	for _, pending := range sessions {
		unlock := h.lockUpload(pending.ID)
		_ = h.DB.CancelUploadSession(pending.ID)
		_ = h.DB.DeleteUploadChunks(pending.ID)
		_ = os.RemoveAll(h.chunkedUploadDir(pending.ID))
		unlock()
		cancelled++
		if strings.HasPrefix(pending.Profile, "device:") {
			touchedDevice = true
		}
	}
	if touchedDevice && h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "upload"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": cancelled})
}

func (h *UploadHandler) assembleChunkedUploadTo(session *db.UploadSession, tmpTarget string) error {
	dst, err := os.Create(tmpTarget)
	if err != nil {
		return err
	}

	var assembled int64
	for i := int64(0); i < session.TotalChunks; i++ {
		chunkPath := h.chunkedUploadChunkPath(session.ID, int(i))
		src, err := os.Open(chunkPath)
		if err != nil {
			_ = dst.Close()
			_ = os.Remove(tmpTarget)
			return fmt.Errorf("missing chunk %d", i)
		}
		n, copyErr := io.Copy(dst, src)
		closeErr := src.Close()
		if copyErr != nil {
			_ = dst.Close()
			_ = os.Remove(tmpTarget)
			return copyErr
		}
		if closeErr != nil {
			_ = dst.Close()
			_ = os.Remove(tmpTarget)
			return closeErr
		}
		assembled += n
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmpTarget)
		return err
	}
	if assembled != session.Size {
		_ = os.Remove(tmpTarget)
		return fmt.Errorf("assembled size mismatch: got %d want %d", assembled, session.Size)
	}
	return nil
}

func friendlyInspectError(filename string, err error) string {
	lower := strings.ToLower(err.Error())
	switch manga.FormatForPath(filename) {
	case manga.FormatCBZ:
		if strings.Contains(lower, "no supported images") {
			return "This CBZ archive contains no supported images."
		}
		return "This CBZ archive appears to be corrupt or invalid."
	case manga.FormatEPUB:
		if strings.Contains(lower, "spine is empty") {
			return "This EPUB file contains no readable chapters."
		}
		return "This EPUB file appears to be corrupt or invalid."
	case manga.FormatPDF:
		if strings.Contains(lower, "header") {
			return "This file is not a valid PDF document."
		}
		return "This PDF file appears to be corrupt or invalid."
	default:
		return "This file could not be validated."
	}
}

func (h *UploadHandler) indexPath(targetPath string, folderID *int64) {
	if err := h.sc.IndexWithFolder(targetPath, folderID); err != nil && h.Log != nil {
		h.Log.Error("[upload] index failed path=%s err=%v", targetPath, err)
	}
}

func (h *UploadHandler) validUploadFolder(w http.ResponseWriter, folderID *int64) bool {
	if folderID == nil {
		return true
	}
	if *folderID <= 0 {
		http.Error(w, "Invalid folder id", http.StatusBadRequest)
		return false
	}
	folder, err := h.DB.GetFolderByID(*folderID)
	if err != nil {
		if h.Log != nil {
			h.Log.Error("[upload] folder lookup failed id=%d err=%v", *folderID, err)
		}
		http.Error(w, "Failed to validate folder", http.StatusInternalServerError)
		return false
	}
	if folder == nil {
		http.Error(w, "Folder not found", http.StatusBadRequest)
		return false
	}
	return true
}

func isSupportedUploadFile(fileName string) bool {
	return manga.IsSupportedFile(fileName)
}

func (h *UploadHandler) defaultTargetPath(fileName string) string {
	joined := filepath.Join(h.dataDir, "manga", fileName)
	if abs, err := filepath.Abs(joined); err == nil {
		return abs
	}
	return joined
}

func sanitizeUploadFileName(fileName string) (string, error) {
	base := filepath.Base(strings.TrimSpace(fileName))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "", fmt.Errorf("invalid filename")
	}
	if strings.Contains(base, "\x00") {
		return "", fmt.Errorf("invalid filename")
	}
	return base, nil
}

func newUploadID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func isValidUploadID(uploadID string) bool {
	if len(uploadID) != 32 {
		return false
	}
	for _, r := range uploadID {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func (h *UploadHandler) chunkedUploadsRoot() string {
	return filepath.Join(h.dataDir, "uploads")
}

func (h *UploadHandler) chunkedUploadDir(uploadID string) string {
	return filepath.Join(h.chunkedUploadsRoot(), uploadID)
}

func (h *UploadHandler) chunkedUploadChunksDir(uploadID string) string {
	return filepath.Join(h.chunkedUploadDir(uploadID), "chunks")
}

func (h *UploadHandler) chunkedUploadMetadataPath(uploadID string) string {
	return filepath.Join(h.chunkedUploadDir(uploadID), "meta.json")
}

func (h *UploadHandler) chunkedUploadChunkPath(uploadID string, chunkIndex int) string {
	return filepath.Join(h.chunkedUploadChunksDir(uploadID), fmt.Sprintf("%06d.part", chunkIndex))
}

func (h *UploadHandler) writeUploadMetadata(meta ChunkedUploadMetadata) error {
	f, err := os.Create(h.chunkedUploadMetadataPath(meta.ID))
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(meta)
}

func (h *UploadHandler) readUploadMetadata(uploadID string) (ChunkedUploadMetadata, error) {
	var meta ChunkedUploadMetadata
	f, err := os.Open(h.chunkedUploadMetadataPath(uploadID))
	if err != nil {
		return meta, err
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(&meta); err != nil {
		return meta, err
	}
	return meta, nil
}

func totalChunks(meta ChunkedUploadMetadata) int64 {
	return totalChunksForSize(meta.Size, meta.ChunkSize)
}

func totalChunksForSize(size, chunkSize int64) int64 {
	return (size + chunkSize - 1) / chunkSize
}

func (h *UploadHandler) reconcileUploadChunks(session *db.UploadSession) error {
	dbIndexes, err := h.DB.ListUploadChunkIndexes(session.ID)
	if err != nil {
		return err
	}
	inDB := make(map[int]struct{}, len(dbIndexes))
	for _, idx := range dbIndexes {
		inDB[idx] = struct{}{}
	}

	entries, err := os.ReadDir(h.chunkedUploadChunksDir(session.ID))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	onDisk := make(map[int]int64, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".part") {
			continue
		}
		numStr := strings.TrimSuffix(entry.Name(), ".part")
		idx, parseErr := strconv.Atoi(numStr)
		if parseErr != nil || idx < 0 || int64(idx) >= session.TotalChunks {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.Size() != expectedUploadChunkSize(session, idx) {
			continue
		}
		onDisk[idx] = info.Size()
	}

	for idx := range inDB {
		if _, ok := onDisk[idx]; !ok {
			if err := h.DB.DeleteUploadChunk(session.ID, idx); err != nil {
				return err
			}
		}
	}
	for idx, size := range onDisk {
		if _, ok := inDB[idx]; !ok {
			if err := h.DB.UpsertUploadChunk(session.ID, idx, size, h.chunkedUploadChunkPath(session.ID, idx)); err != nil {
				return err
			}
		}
	}
	return nil
}

func expectedUploadChunkSize(session *db.UploadSession, index int) int64 {
	remaining := session.Size - int64(index)*session.ChunkSize
	if remaining < session.ChunkSize {
		return remaining
	}
	return session.ChunkSize
}

func (h *UploadHandler) lockUpload(id string) func() {
	return h.uploadLocks.lock(id)
}

func (h *UploadHandler) lockUploadName(name string) func() {
	return h.nameLocks.lock(strings.ToLower(name))
}

func (h *UploadHandler) existingUploadNames(excludeID string) (map[string]struct{}, error) {
	paths, err := h.DB.UploadConflictPaths(excludeID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		// Imported paths may have been recorded on a different operating system.
		name := filepath.Base(strings.ReplaceAll(path, "\\", "/"))
		names[strings.ToLower(name)] = struct{}{}
	}
	return names, nil
}

func (h *UploadHandler) requireAvailableUploadName(w http.ResponseWriter, name, excludeID string) bool {
	names, err := h.existingUploadNames(excludeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return false
	}
	if _, exists := names[strings.ToLower(name)]; exists {
		writeJSON(w, http.StatusConflict, map[string]string{"code": "already_exists", "error": "Already exists"})
		return false
	}
	return true
}

func missingChunkIndexes(uploaded []int, total int64) []int {
	uploadedSet := make(map[int]struct{}, len(uploaded))
	for _, index := range uploaded {
		uploadedSet[index] = struct{}{}
	}

	missing := make([]int, 0)
	for i := int64(0); i < total; i++ {
		if _, ok := uploadedSet[int(i)]; !ok {
			missing = append(missing, int(i))
		}
	}
	return missing
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
