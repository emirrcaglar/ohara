package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/logger"
)

type DeviceHandler struct {
	DB      *db.DB
	Hub     *devicesync.Hub
	Log     *logger.Logger
	DataDir string
	Pairs   *DevicePairStore

	companionMu       sync.Mutex
	companionHashPath string
	companionHashSize int64
	companionHashMod  time.Time
	companionUpdate   devicesync.CompanionUpdate
}

type DeviceResponse struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Online       bool       `json:"online"`
	ChapterCount int        `json:"chapterCount"`
	LastSeenAt   *time.Time `json:"lastSeenAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (h *DeviceHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	devices, err := h.DB.ListUserDevices(user.ID)
	if err != nil {
		http.Error(w, "Failed to load devices", http.StatusInternalServerError)
		return
	}
	online := map[int64]bool{}
	if h.Hub != nil {
		online = h.Hub.OnlineDevices()
	}
	resp := make([]DeviceResponse, 0, len(devices))
	for _, d := range devices {
		resp = append(resp, DeviceResponse{
			ID:           d.ID,
			Name:         d.Name,
			Online:       online[d.ID],
			ChapterCount: d.ChapterCount,
			LastSeenAt:   d.LastSeenAt,
			CreatedAt:    d.CreatedAt,
		})
	}
	writeLANJSON(w, resp)
}

func (h *DeviceHandler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		http.Error(w, "Device name must be between 1 and 80 characters", http.StatusBadRequest)
		return
	}
	device, token, err := h.DB.CreateDevice(user.ID, name)
	if err != nil {
		http.Error(w, "Failed to register device", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(struct {
		Device DeviceResponse `json:"device"`
		Token  string         `json:"token"`
	}{
		Device: DeviceResponse{
			ID:           device.ID,
			Name:         device.Name,
			Online:       false,
			ChapterCount: 0,
			LastSeenAt:   device.LastSeenAt,
			CreatedAt:    device.CreatedAt,
		},
		Token: token,
	})
}

func (h *DeviceHandler) HandleRename(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		http.Error(w, "Device name must be between 1 and 80 characters", http.StatusBadRequest)
		return
	}
	ok, err := h.DB.RenameDevice(user.ID, id, name)
	if err != nil {
		http.Error(w, "Failed to rename device", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if h.Hub != nil {
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "renamed", DeviceID: id})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DeviceHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	user := GetUser(r.Context())
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	ok, err := h.DB.DeleteDevice(user.ID, id)
	if err != nil {
		http.Error(w, "Failed to delete device", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if h.Hub != nil {
		h.Hub.Disconnect(id)
		h.Hub.Publish(user.ID, devicesync.DeviceEvent{Type: "deleted", DeviceID: id})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DeviceHandler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	if h.Hub == nil {
		http.Error(w, "Device sync not enabled", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	user := GetUser(r.Context())
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	ch := h.Hub.Subscribe(user.ID)
	defer h.Hub.Unsubscribe(user.ID, ch)

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case event := <-ch:
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-r.Context().Done():
			return
		case <-ticker.C:
			fmt.Fprintf(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func (h *DeviceHandler) HandleConnect(w http.ResponseWriter, r *http.Request) {
	if h.Hub == nil {
		http.Error(w, "Device sync not enabled", http.StatusServiceUnavailable)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !validFingerprint(token) {
		http.Error(w, "Device token required", http.StatusUnauthorized)
		return
	}
	device, err := h.DB.AuthenticateDeviceToken(token)
	if err != nil {
		http.Error(w, "Failed to verify device token", http.StatusInternalServerError)
		return
	}
	if device == nil {
		http.Error(w, "Invalid device token", http.StatusUnauthorized)
		return
	}
	ws, err := devicesync.Upgrade(w, r)
	if err != nil {
		return
	}
	h.Hub.ServeDevice(device, ws, h.DB, h.Log)
}
