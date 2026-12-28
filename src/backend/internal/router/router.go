package router

import (
	"context"
	"net/http"
	"strings"
	"time"

	"ohara/src/internal/covers"
	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/handler"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/logger"
	"ohara/src/internal/scanner"
	"ohara/src/ui"

	_ "net/http/pprof"
)

func WithAuth(database *db.DB, log *logger.Logger, next http.HandlerFunc) http.HandlerFunc {
	return withSessionCookie(database, log, "session", next)
}

func withSessionOrDevice(database *db.DB, log *logger.Logger, next http.HandlerFunc) http.HandlerFunc {
	sessionAuth := WithAuth(database, log, next)
	return func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && len(token) == 64 {
			device, err := database.AuthenticateDeviceToken(token)
			if err != nil || device == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			user, err := database.GetUserByID(device.UserID)
			if err != nil || user == nil || !user.IsApproved {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), handler.UserKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		sessionAuth.ServeHTTP(w, r)
	}
}

func withSessionCookie(database *db.DB, log *logger.Logger, cookieName string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			if log != nil {
				log.Warn("[http] unauthorized path=%s reason=missing_session_cookie", r.URL.Path)
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		user, err := database.SessionUser(cookie.Value)
		if err != nil {
			if log != nil {
				log.Warn("[http] unauthorized path=%s reason=invalid_session", r.URL.Path)
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), handler.UserKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func WithRole(role string, log *logger.Logger, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := handler.GetUser(r.Context())
		if user == nil || user.Role != role {
			if log != nil {
				username := "unknown"
				if user != nil {
					username = user.Username
				}
				log.Warn("[http] forbidden path=%s required_role=%s username=%s", r.URL.Path, role, username)
			}
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	}
}

func SetupRoutes(database *db.DB, dataDir string, log *logger.Logger) http.Handler {
	mux := http.DefaultServeMux

	hub := devicesync.NewHub()
	mangaHandler := &handler.MangaHandler{DB: database, Log: log, Covers: covers.New(dataDir), Hub: hub}
	deviceHandler := &handler.DeviceHandler{DB: database, Hub: hub, Log: log, DataDir: dataDir, Pairs: handler.NewDevicePairStore()}
	logHandler := &handler.LogHandler{Logger: log}
	authHandler := &handler.AuthHandler{DB: database, Log: log}
	adminHandler := &handler.AdminHandler{DB: database, Log: log}
	preferencesHandler := &handler.PreferencesHandler{DB: database, Log: log}
	deploymentHandler := &handler.DeploymentHandler{DB: database, Log: log}
	folderHandler := &handler.FolderHandler{DB: database, Log: log}

	mediaScanner := scanner.NewScanner(database, log)
	uploadHandler := handler.NewUploadHandler(database, mediaScanner, log, dataDir)
	uploadHandler.Hub = hub
	lanHandler := &handler.LANHandler{DB: database, Log: log}

	setupReadingRoutes(mux, database, log, authHandler, mangaHandler, folderHandler, preferencesHandler)
	mux.HandleFunc("POST /api/lan/token", WithAuth(database, log, lanHandler.CreateToken))
	mux.HandleFunc("DELETE /api/lan/token", WithAuth(database, log, lanHandler.RevokeToken))
	mux.HandleFunc("GET /api/lan/history", WithAuth(database, log, lanHandler.History))
	mux.HandleFunc("DELETE /api/lan/history/{fingerprint}", WithAuth(database, log, lanHandler.HideHistory))
	mux.HandleFunc("GET /api/lan/account", lanHandler.Account)
	mux.HandleFunc("POST /api/lan/sync", lanHandler.Sync)

	mux.HandleFunc("GET /api/devices", WithAuth(database, log, deviceHandler.HandleList))
	mux.HandleFunc("POST /api/devices", WithAuth(database, log, deviceHandler.HandleCreate))
	mux.HandleFunc("PATCH /api/devices/{id}", WithAuth(database, log, deviceHandler.HandleRename))
	mux.HandleFunc("DELETE /api/devices/{id}", WithAuth(database, log, deviceHandler.HandleDelete))
	mux.HandleFunc("GET /api/devices/events", WithAuth(database, log, deviceHandler.HandleEvents))
	mux.HandleFunc("GET /api/devices/connect", deviceHandler.HandleConnect)
	mux.HandleFunc("POST /api/devices/pair", deviceHandler.HandlePairStart)
	mux.HandleFunc("GET /api/devices/pair/{code}", deviceHandler.HandlePairPoll)
	mux.HandleFunc("GET /api/devices/pair/{code}/info", WithAuth(database, log, deviceHandler.HandlePairInfo))
	mux.HandleFunc("POST /api/devices/pair/{code}/approve", WithAuth(database, log, deviceHandler.HandlePairApprove))
	mux.HandleFunc("POST /api/devices/pair/{code}/deny", WithAuth(database, log, deviceHandler.HandlePairDeny))
	mux.HandleFunc("GET /api/companion/latest", deviceHandler.HandleCompanionLatest)
	mux.HandleFunc("GET /downloads/ohara-companion.exe", deviceHandler.HandleCompanionDownload)
	mux.HandleFunc("GET /downloads/ohara-lan.exe", deviceHandler.HandleCompanionDownload)

	mux.HandleFunc("POST /api/auth/register", authHandler.HandleRegister)
	mux.HandleFunc("PUT /api/auth/password", WithAuth(database, log, authHandler.HandleUpdatePassword))

	// Admin routes
	mux.HandleFunc("GET /api/admin/users/pending", WithAuth(database, log, WithRole("admin", log, adminHandler.HandleListPendingUsers)))
	mux.HandleFunc("POST /api/admin/users/{id}/approve", WithAuth(database, log, WithRole("admin", log, adminHandler.HandleApproveUser)))
	mux.HandleFunc("POST /api/admin/users/{id}/reject", WithAuth(database, log, WithRole("admin", log, adminHandler.HandleRejectUser)))

	mux.HandleFunc("POST /api/folder", WithAuth(database, log, folderHandler.HandleFolderCreate))
	mux.HandleFunc("PUT /api/folder/{id}", WithAuth(database, log, folderHandler.HandleFolderUpdate))
	mux.HandleFunc("DELETE /api/folder/{id}", WithAuth(database, log, folderHandler.HandleFolderDelete))

	mux.HandleFunc("PUT /api/manga/{id}/folder", WithAuth(database, log, mangaHandler.HandleMangaFolderUpdate))
	mux.HandleFunc("POST /api/manga/{id}/upload", WithAuth(database, log, mangaHandler.HandleMangaUpload))
	mux.HandleFunc("DELETE /api/manga/{id}", WithAuth(database, log, mangaHandler.HandleMangaDelete))

	mux.HandleFunc("GET /api/uploads", WithAuth(database, log, uploadHandler.HandleUploadsList))
	mux.HandleFunc("DELETE /api/uploads", WithAuth(database, log, uploadHandler.HandleChunkedUploadCancelAll))
	mux.HandleFunc("POST /api/uploads/pause-all", WithAuth(database, log, uploadHandler.HandleChunkedUploadPauseAll))
	mux.HandleFunc("POST /api/uploads/resume-all", WithAuth(database, log, uploadHandler.HandleChunkedUploadResumeAll))
	mux.HandleFunc("POST /api/uploads/check", WithAuth(database, log, uploadHandler.HandleUploadNameCheck))
	mux.HandleFunc("POST /api/uploads/init", withSessionOrDevice(database, log, uploadHandler.HandleChunkedUploadInit))
	mux.HandleFunc("PUT /api/uploads/{id}/chunk", withSessionOrDevice(database, log, uploadHandler.HandleChunkedUploadChunk))
	mux.HandleFunc("POST /api/uploads/{id}/complete", withSessionOrDevice(database, log, uploadHandler.HandleChunkedUploadComplete))
	mux.HandleFunc("GET /api/uploads/{id}/status", withSessionOrDevice(database, log, uploadHandler.HandleChunkedUploadStatus))
	mux.HandleFunc("POST /api/uploads/{id}/pause", WithAuth(database, log, uploadHandler.HandleChunkedUploadPause))
	mux.HandleFunc("POST /api/uploads/{id}/resume", WithAuth(database, log, uploadHandler.HandleChunkedUploadResume))
	mux.HandleFunc("DELETE /api/uploads/{id}", WithAuth(database, log, uploadHandler.HandleChunkedUploadCancel))

	mux.HandleFunc("GET /api/logs", WithAuth(database, log, logHandler.HandleSnapshot))
	mux.HandleFunc("GET /api/logs/stream", WithAuth(database, log, logHandler.HandleStream))
	mux.HandleFunc("GET /api/deployments/latest", WithAuth(database, log, deploymentHandler.HandleLatest))

	// Keep removed media endpoints out of the SPA fallback.
	for _, path := range []string{"/api/audio", "/api/video", "/audio", "/video"} {
		mux.HandleFunc(path, http.NotFound)
		mux.HandleFunc(path+"/", http.NotFound)
	}

	if spaHandler, err := ui.SPAHandler(); err == nil {
		mux.Handle("/", spaHandler)
	}

	return withRequestLogging(log, mux)
}

func SetupLANRoutes(database *db.DB, log *logger.Logger, library *lanlibrary.Library) http.Handler {
	mux := http.NewServeMux()
	auth := &handler.AuthHandler{DB: database, Log: log, LAN: true}
	lan := &handler.LANHandler{DB: database, Log: log, OpenLANArchive: library.Open, OpenLANFile: library.OpenFile}
	setupReadingRoutes(mux, database, log,
		auth,
		&handler.MangaHandler{DB: database, Log: log, OpenLANArchive: library.Open, OpenLANFile: library.OpenFile},
		&handler.FolderHandler{DB: database, Log: log, LAN: true},
		&handler.PreferencesHandler{DB: database, Log: log},
	)
	mux.HandleFunc("GET /api/lan/resume/{fingerprint}",
		withSessionCookie(database, log, auth.CookieName(), lan.Resume))
	mux.HandleFunc("/api/", http.NotFound)
	if spa, err := ui.SPAHandler(); err == nil {
		mux.Handle("/", spa)
	}
	return withRequestLogging(log, mux)
}

func setupReadingRoutes(mux *http.ServeMux, database *db.DB, log *logger.Logger, auth *handler.AuthHandler,
	manga *handler.MangaHandler, folder *handler.FolderHandler, preferences *handler.PreferencesHandler) {
	requireUser := func(next http.HandlerFunc) http.HandlerFunc {
		return withSessionCookie(database, log, auth.CookieName(), next)
	}
	mux.HandleFunc("POST /api/auth/login", auth.HandleLogin)
	mux.HandleFunc("POST /api/auth/logout", auth.HandleLogout)
	mux.HandleFunc("GET /api/auth/me", auth.HandleMe)
	mux.HandleFunc("PUT /api/auth/pfp", requireUser(auth.HandleUpdatePFP))
	mux.HandleFunc("GET /api/manga", requireUser(manga.HandleMangaList))
	mux.HandleFunc("GET /api/manga/{id}/resume", requireUser(manga.HandleMangaResume))
	mux.HandleFunc("GET /api/manga/{id}/page/{page}", requireUser(manga.HandleMangaPage))
	mux.HandleFunc("GET /api/manga/{id}/file", requireUser(manga.HandleMangaFile))
	mux.HandleFunc("GET /api/manga/{id}/cover", requireUser(manga.HandleMangaCover))
	mux.HandleFunc("PUT /api/manga/{id}/cover", requireUser(manga.HandleMangaCoverUpload))
	mux.HandleFunc("POST /api/manga/{id}/progress/{page}", requireUser(manga.HandleMangaProgress))
	mux.HandleFunc("DELETE /api/manga/{id}/history", requireUser(manga.HandleHideMangaFromHome))
	mux.HandleFunc("GET /api/manga/{id}/info", requireUser(manga.HandleMangaInfo))
	mux.HandleFunc("GET /api/folder", requireUser(folder.HandleFolderList))
	mux.HandleFunc("GET /api/folder/all", requireUser(folder.HandleFolderAll))
	mux.HandleFunc("GET /api/folder/{id}", requireUser(folder.HandleFolderGet))
	mux.HandleFunc("GET /api/preferences", requireUser(preferences.HandlePreferencesList))
	mux.HandleFunc("GET /api/preferences/{key}", requireUser(preferences.HandlePreferenceGet))
	mux.HandleFunc("PUT /api/preferences/{key}", requireUser(preferences.HandlePreferenceUpsert))
	mux.HandleFunc("DELETE /api/preferences/{key}", requireUser(preferences.HandlePreferenceDelete))
}

func withRequestLogging(log *logger.Logger, next http.Handler) http.Handler {
	if log == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(recorder, r)
		log.Info("[http] %s %s status=%d duration=%s", r.Method, r.URL.Path, recorder.status, time.Since(start))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
