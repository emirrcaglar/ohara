package devicesync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/logger"
)

var (
	ErrDeviceOffline   = errors.New("device is offline")
	ErrRequestTimedOut = errors.New("device request timed out")
)

type PageResult struct {
	ContentType string
	Data        []byte
	TotalSize   int64
	Offset      int64
	Status      int
	Error       string
}

// FileRangeResult holds the response for a byte-range file read from a connected device.
type FileRangeResult struct {
	ContentType string
	TotalSize   int64
	Offset      int64
	Data        []byte
	Status      int
	Error       string
}

// MaxFileChunkBytes returns the maximum payload size per remote byte-range RPC.
func MaxFileChunkBytes() int64 {
	return maxFileChunkBytes
}

type deviceConn struct {
	device  *db.DeviceRow
	ws      *WSConn
	mu      sync.Mutex
	pending map[string]chan PageResult
	closed  chan struct{}
	once    sync.Once
}

func (dc *deviceConn) close() {
	dc.once.Do(func() {
		close(dc.closed)
		_ = dc.ws.Close()
		dc.mu.Lock()
		for id, ch := range dc.pending {
			delete(dc.pending, id)
			close(ch)
		}
		dc.mu.Unlock()
	})
}

// DeviceEvent notifies a user's open browser tabs about device or catalog updates.
type DeviceEvent struct {
	Type     string `json:"type"`
	DeviceID int64  `json:"deviceId,omitempty"`
}

// Hub manages live WebSocket tunnels from connected user devices on the VPS.
type Hub struct {
	mu    sync.RWMutex
	conns map[int64]*deviceConn
	subs  map[int64]map[chan DeviceEvent]struct{}
}

func NewHub() *Hub {
	return &Hub{
		conns: make(map[int64]*deviceConn),
		subs:  make(map[int64]map[chan DeviceEvent]struct{}),
	}
}

func (h *Hub) Subscribe(userID int64) chan DeviceEvent {
	ch := make(chan DeviceEvent, 8)
	h.mu.Lock()
	if h.subs[userID] == nil {
		h.subs[userID] = make(map[chan DeviceEvent]struct{})
	}
	h.subs[userID][ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) Unsubscribe(userID int64, ch chan DeviceEvent) {
	h.mu.Lock()
	if userSubs := h.subs[userID]; userSubs != nil {
		delete(userSubs, ch)
		if len(userSubs) == 0 {
			delete(h.subs, userID)
		}
	}
	h.mu.Unlock()
}

func (h *Hub) Publish(userID int64, event DeviceEvent) {
	h.mu.RLock()
	userSubs := h.subs[userID]
	for ch := range userSubs {
		select {
		case ch <- event:
		default:
		}
	}
	h.mu.RUnlock()
}

func (h *Hub) IsOnline(deviceID int64) bool {
	h.mu.RLock()
	_, ok := h.conns[deviceID]
	h.mu.RUnlock()
	return ok
}

func (h *Hub) OnlineDevices() map[int64]bool {
	h.mu.RLock()
	result := make(map[int64]bool, len(h.conns))
	for id := range h.conns {
		result[id] = true
	}
	h.mu.RUnlock()
	return result
}

func (h *Hub) Disconnect(deviceID int64) {
	h.mu.Lock()
	dc := h.conns[deviceID]
	delete(h.conns, deviceID)
	h.mu.Unlock()
	if dc != nil {
		dc.close()
	}
}

// ServeDevice registers an upgraded device WebSocket connection and blocks until it disconnects.
func (h *Hub) ServeDevice(device *db.DeviceRow, ws *WSConn, database *db.DB, log *logger.Logger) {
	dc := &deviceConn{
		device:  device,
		ws:      ws,
		pending: make(map[string]chan PageResult),
		closed:  make(chan struct{}),
	}

	h.mu.Lock()
	previous := h.conns[device.ID]
	h.conns[device.ID] = dc
	h.mu.Unlock()
	if previous != nil {
		previous.close()
	}

	_ = database.TouchDeviceLastSeen(device.ID)
	h.Publish(device.UserID, DeviceEvent{Type: "connected", DeviceID: device.ID})
	if log != nil {
		log.Info("[devices] connected device_id=%d user_id=%d name=%q", device.ID, device.UserID, device.Name)
	}

	defer func() {
		dc.close()
		h.mu.Lock()
		if h.conns[device.ID] == dc {
			delete(h.conns, device.ID)
		}
		h.mu.Unlock()
		_ = database.TouchDeviceLastSeen(device.ID)
		h.Publish(device.UserID, DeviceEvent{Type: "disconnected", DeviceID: device.ID})
		if log != nil {
			log.Info("[devices] disconnected device_id=%d user_id=%d name=%q", device.ID, device.UserID, device.Name)
		}
	}()

	const pongWait = 70 * time.Second
	const pingPeriod = 25 * time.Second

	_ = ws.SetReadDeadline(time.Now().Add(pongWait))
	ws.onPong = func() {
		_ = ws.SetReadDeadline(time.Now().Add(pongWait))
	}

	go func() {
		ticker := time.NewTicker(pingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-dc.closed:
				return
			case <-ticker.C:
				if err := ws.WritePing(); err != nil {
					dc.close()
					return
				}
			}
		}
	}()

	for {
		op, payload, err := ws.ReadMessage()
		if err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(pongWait))

		switch op {
		case opText:
			var msg ControlMessage
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "catalog":
				if err := database.SyncDeviceCatalog(device.ID, msg.Chapters); err != nil {
					if log != nil {
						log.Warn("[devices] catalog sync failed device_id=%d err=%v", device.ID, err)
					}
					continue
				}
				h.Publish(device.UserID, DeviceEvent{Type: "catalog", DeviceID: device.ID})
				ack, _ := json.Marshal(ControlMessage{Type: "catalog_ack", Count: len(msg.Chapters)})
				_ = ws.WriteText(ack)
			case "page_err":
				dc.deliver(msg.ReqID, PageResult{
					Status: msg.Status,
					Error:  msg.Error,
				})
			}
		case opBinary:
			header, data, err := decodeBinaryPage(payload)
			if err != nil {
				continue
			}
			dc.deliver(header.ReqID, PageResult{
				ContentType: header.ContentType,
				Data:        data,
				TotalSize:   header.TotalSize,
				Offset:      header.Offset,
				Status:      http.StatusOK,
			})
		}
	}
}

func (dc *deviceConn) deliver(reqID string, res PageResult) {
	dc.mu.Lock()
	ch, ok := dc.pending[reqID]
	if ok {
		delete(dc.pending, reqID)
	}
	dc.mu.Unlock()
	if ok {
		select {
		case ch <- res:
		default:
		}
	}
}

// RequestUpload instructs an online device to upload a local media file through the standard chunked upload API.
func (h *Hub) RequestUpload(deviceID int64, fingerprint string, folderID *int64, uploadID string) error {
	h.mu.RLock()
	dc := h.conns[deviceID]
	h.mu.RUnlock()
	if dc == nil {
		return ErrDeviceOffline
	}
	payload, err := json.Marshal(ControlMessage{
		Type:        "upload_req",
		UploadID:    uploadID,
		Fingerprint: fingerprint,
		FolderID:    folderID,
	})
	if err != nil {
		return err
	}
	if err := dc.ws.WriteText(payload); err != nil {
		dc.close()
		return ErrDeviceOffline
	}
	return nil
}

// FetchPage requests a specific page image from an online device over its WebSocket tunnel.
func (h *Hub) FetchPage(ctx context.Context, deviceID int64, fingerprint string, page int) (PageResult, error) {
	return h.sendDeviceRequest(ctx, deviceID, ControlMessage{
		Type:        "page_req",
		Fingerprint: fingerprint,
		Page:        page,
	})
}

// FetchFileRange requests a byte range (or metadata when length == 0) from an online device.
func (h *Hub) FetchFileRange(ctx context.Context, deviceID int64, fingerprint string, offset, length int64) (FileRangeResult, error) {
	if length < 0 {
		length = 0
	}
	if length > maxFileChunkBytes {
		length = maxFileChunkBytes
	}
	res, err := h.sendDeviceRequest(ctx, deviceID, ControlMessage{
		Type:        "file_req",
		Fingerprint: fingerprint,
		Offset:      offset,
		Length:      length,
	})
	if err != nil {
		return FileRangeResult{}, err
	}
	return FileRangeResult{
		ContentType: res.ContentType,
		TotalSize:   res.TotalSize,
		Offset:      res.Offset,
		Data:        res.Data,
		Status:      res.Status,
		Error:       res.Error,
	}, nil
}

func (h *Hub) sendDeviceRequest(ctx context.Context, deviceID int64, msg ControlMessage) (PageResult, error) {
	h.mu.RLock()
	dc := h.conns[deviceID]
	h.mu.RUnlock()
	if dc == nil {
		return PageResult{}, ErrDeviceOffline
	}

	var idBytes [12]byte
	_, _ = rand.Read(idBytes[:])
	reqID := hex.EncodeToString(idBytes[:])
	msg.ReqID = reqID

	ch := make(chan PageResult, 1)
	dc.mu.Lock()
	select {
	case <-dc.closed:
		dc.mu.Unlock()
		return PageResult{}, ErrDeviceOffline
	default:
		dc.pending[reqID] = ch
	}
	dc.mu.Unlock()

	defer func() {
		dc.mu.Lock()
		delete(dc.pending, reqID)
		dc.mu.Unlock()
	}()

	reqBytes, err := json.Marshal(msg)
	if err != nil {
		return PageResult{}, err
	}
	if err := dc.ws.WriteText(reqBytes); err != nil {
		dc.close()
		return PageResult{}, ErrDeviceOffline
	}

	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()

	cancelOnDevice := func() {
		cancelBytes, err := json.Marshal(ControlMessage{
			Type:  "page_cancel",
			ReqID: reqID,
		})
		if err == nil {
			_ = dc.ws.WriteText(cancelBytes)
		}
	}

	select {
	case res, ok := <-ch:
		if !ok {
			return PageResult{}, ErrDeviceOffline
		}
		return res, nil
	case <-ctx.Done():
		cancelOnDevice()
		return PageResult{}, ctx.Err()
	case <-timer.C:
		cancelOnDevice()
		return PageResult{}, ErrRequestTimedOut
	}
}
