package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ohara/src/internal/devicesync"
)

const (
	pairCodeAlphabet   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	pairTTL            = 10 * time.Minute
	maxPendingPairings = 64

	// CompanionOriginTrailerSize is appended to browser-downloaded companion binaries
	// so first launch auto-fills the server URL without hardcoding build-time origins.
	CompanionOriginTrailerSize  = 256
	CompanionOriginTrailerMagic = "OHARA_ORIGIN_V1\x00"
)

type pendingPairing struct {
	Code       string
	PollSecret string
	Name       string
	Status     string // "pending" or "approved"
	Token      string
	Device     *DeviceResponse
	ExpiresAt  time.Time
}

type DevicePairStore struct {
	mu    sync.Mutex
	items map[string]*pendingPairing
}

func NewDevicePairStore() *DevicePairStore {
	return &DevicePairStore{items: make(map[string]*pendingPairing)}
}

func normalizePairCode(raw string) string {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(cleaned) != 8 {
		return ""
	}
	return cleaned[:4] + "-" + cleaned[4:]
}

func randomPairCode() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	out := make([]byte, 9)
	for i := range 8 {
		dst := i
		if i >= 4 {
			dst = i + 1
		}
		out[dst] = pairCodeAlphabet[int(buf[i])%len(pairCodeAlphabet)]
	}
	out[4] = '-'
	return string(out), nil
}

func randomPollSecret() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func (s *DevicePairStore) pruneLocked(now time.Time) {
	for code, item := range s.items {
		if now.After(item.ExpiresAt) {
			delete(s.items, code)
		}
	}
}

func (h *DeviceHandler) ensurePairs() *DevicePairStore {
	if h.Pairs == nil {
		h.Pairs = NewDevicePairStore()
	}
	return h.Pairs
}

// HandlePairStart creates a short-lived device pairing code for a companion app.
func (h *DeviceHandler) HandlePairStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "My PC"
	}
	if len(name) > 80 {
		name = name[:80]
	}

	store := h.ensurePairs()
	now := time.Now().UTC()

	store.mu.Lock()
	store.pruneLocked(now)
	if len(store.items) >= maxPendingPairings {
		store.mu.Unlock()
		http.Error(w, "Too many pending pairing requests; try again shortly", http.StatusTooManyRequests)
		return
	}
	var code string
	var err error
	for range 5 {
		code, err = randomPairCode()
		if err != nil {
			store.mu.Unlock()
			http.Error(w, "Failed to generate pairing code", http.StatusInternalServerError)
			return
		}
		if _, exists := store.items[code]; !exists {
			break
		}
	}
	secret, err := randomPollSecret()
	if err != nil {
		store.mu.Unlock()
		http.Error(w, "Failed to generate pairing secret", http.StatusInternalServerError)
		return
	}
	store.items[code] = &pendingPairing{
		Code:       code,
		PollSecret: secret,
		Name:       name,
		Status:     "pending",
		ExpiresAt:  now.Add(pairTTL),
	}
	store.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{
		"code":       code,
		"pollSecret": secret,
		"expiresIn":  int(pairTTL.Seconds()),
	})
}

// HandlePairPoll lets the companion poll for approval using its one-time poll secret.
func (h *DeviceHandler) HandlePairPoll(w http.ResponseWriter, r *http.Request) {
	code := normalizePairCode(r.PathValue("code"))
	secret := strings.TrimSpace(r.URL.Query().Get("secret"))
	if code == "" || len(secret) != 32 {
		http.NotFound(w, r)
		return
	}

	store := h.ensurePairs()
	now := time.Now().UTC()

	store.mu.Lock()
	store.pruneLocked(now)
	item, ok := store.items[code]
	if !ok || subtle.ConstantTimeCompare([]byte(item.PollSecret), []byte(secret)) != 1 {
		store.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if item.Status != "approved" {
		store.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"status": "pending"})
		return
	}
	resp := map[string]any{
		"status": "approved",
		"device": item.Device,
		"token":  item.Token,
	}
	delete(store.items, code)
	store.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

// HandlePairInfo returns the pending pairing request metadata for an authenticated user to review.
func (h *DeviceHandler) HandlePairInfo(w http.ResponseWriter, r *http.Request) {
	code := normalizePairCode(r.PathValue("code"))
	if code == "" {
		http.NotFound(w, r)
		return
	}

	store := h.ensurePairs()
	store.mu.Lock()
	store.pruneLocked(time.Now().UTC())
	item, ok := store.items[code]
	if !ok {
		store.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	resp := map[string]any{
		"code":   item.Code,
		"name":   item.Name,
		"status": item.Status,
	}
	store.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

// HandlePairApprove approves a pending device pairing code under the logged-in user's account.
func (h *DeviceHandler) HandlePairApprove(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	code := normalizePairCode(r.PathValue("code"))
	if code == "" {
		http.NotFound(w, r)
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	}

	store := h.ensurePairs()
	store.mu.Lock()
	store.pruneLocked(time.Now().UTC())
	item, ok := store.items[code]
	if !ok || item.Status != "pending" {
		store.mu.Unlock()
		http.Error(w, "Pairing code expired or already used", http.StatusNotFound)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = item.Name
	}
	if len(name) > 80 {
		name = name[:80]
	}
	store.mu.Unlock()

	device, token, err := h.DB.CreateDevice(user.ID, name)
	if err != nil {
		http.Error(w, "Failed to register device", http.StatusInternalServerError)
		return
	}
	devResp := DeviceResponse{
		ID:           device.ID,
		Name:         device.Name,
		Online:       false,
		ChapterCount: 0,
		LastSeenAt:   device.LastSeenAt,
		CreatedAt:    device.CreatedAt,
	}

	store.mu.Lock()
	if current, exists := store.items[code]; exists && current.Status == "pending" {
		current.Name = device.Name
		current.Status = "approved"
		current.Token = token
		current.Device = &devResp
	}
	store.mu.Unlock()

	if h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "paired", DeviceID: device.ID})
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"device": devResp})
}

// HandlePairDeny rejects and removes a pending device pairing code.
func (h *DeviceHandler) HandlePairDeny(w http.ResponseWriter, r *http.Request) {
	code := normalizePairCode(r.PathValue("code"))
	if code == "" {
		http.NotFound(w, r)
		return
	}
	store := h.ensurePairs()
	store.mu.Lock()
	delete(store.items, code)
	store.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (h *DeviceHandler) companionBinaryPath() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "downloads", "ohara-companion.exe"))
	}
	if h.DataDir != "" {
		candidates = append(candidates, filepath.Join(h.DataDir, "downloads", "ohara-companion.exe"))
	}
	candidates = append(candidates, filepath.Join("dist", "ohara-companion.exe"))
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return p
		}
	}
	return ""
}

func (h *DeviceHandler) companionMetadata(path string) (devicesync.CompanionUpdate, error) {
	info, err := os.Stat(path)
	if err != nil {
		return devicesync.CompanionUpdate{}, err
	}
	h.companionMu.Lock()
	if h.companionHashPath == path && h.companionHashSize == info.Size() && h.companionHashMod.Equal(info.ModTime()) && h.companionUpdate.SHA256 != "" {
		update := h.companionUpdate
		h.companionMu.Unlock()
		return update, nil
	}
	h.companionMu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return devicesync.CompanionUpdate{}, err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return devicesync.CompanionUpdate{}, err
	}
	build, _ := buildinfo.Read(f)
	update := devicesync.CompanionUpdate{
		SHA256:      hex.EncodeToString(sum.Sum(nil)),
		Size:        info.Size(),
		DownloadURL: "/downloads/ohara-companion.exe?raw=1",
		Build:       devicesync.CompanionBuildInfo(build),
	}

	h.companionMu.Lock()
	h.companionHashPath = path
	h.companionHashSize = info.Size()
	h.companionHashMod = info.ModTime()
	h.companionUpdate = update
	h.companionMu.Unlock()
	return update, nil
}

// HandleCompanionLatest returns the SHA-256 hash and raw download URL of the latest companion binary.
func (h *DeviceHandler) HandleCompanionLatest(w http.ResponseWriter, r *http.Request) {
	binPath := h.companionBinaryPath()
	if binPath == "" {
		http.NotFound(w, r)
		return
	}
	update, err := h.companionMetadata(binPath)
	if err != nil {
		http.Error(w, "Failed to inspect companion binary", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, update)
}

// HandleCompanionDownload serves the Windows companion executable, optionally appending
// a 256-byte origin trailer so newly downloaded copies know this server's URL automatically.
func (h *DeviceHandler) HandleCompanionDownload(w http.ResponseWriter, r *http.Request) {
	binPath := h.companionBinaryPath()
	if binPath == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(binPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var trailer []byte
	if r.URL.Query().Get("raw") != "1" {
		if origin := requestPublicOrigin(r); origin != "" && len(CompanionOriginTrailerMagic)+len(origin) < CompanionOriginTrailerSize {
			trailer = make([]byte, CompanionOriginTrailerSize)
			copy(trailer, CompanionOriginTrailerMagic)
			copy(trailer[len(CompanionOriginTrailerMagic):], origin)
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="ohara-companion.exe"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size()+int64(len(trailer)), 10))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, f)
	if len(trailer) > 0 {
		_, _ = w.Write(trailer)
	}
}

func requestPublicOrigin(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" || strings.ContainsAny(host, "/\\ \t\r\n") {
		return ""
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	return scheme + "://" + host
}
