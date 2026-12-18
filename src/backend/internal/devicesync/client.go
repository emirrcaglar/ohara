package devicesync

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/logger"
)

// Client maintains a persistent WebSocket tunnel from a local device to the hosted Ohara VPS.
type Client struct {
	Server   string
	Token    string
	Library  *lanlibrary.Library
	Log      *logger.Logger
	OnStatus func(connected bool, chapters int, errMsg string)

	catalogCh chan struct{}
}

func NewClient(server, token string, library *lanlibrary.Library, log *logger.Logger) *Client {
	return &Client{
		Server:    strings.TrimRight(server, "/"),
		Token:     token,
		Library:   library,
		Log:       log,
		catalogCh: make(chan struct{}, 1),
	}
}

func (c *Client) NotifyCatalogChanged() {
	select {
	case c.catalogCh <- struct{}{}:
	default:
	}
}

func (c *Client) report(connected bool, chapters int, errMsg string) {
	if c.OnStatus != nil {
		c.OnStatus(connected, chapters, errMsg)
	}
}

// Run connects and stays connected until ctx is canceled, reconnecting with backoff.
func (c *Client) Run(ctx context.Context) {
	backoffs := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		5 * time.Second,
		15 * time.Second,
		30 * time.Second,
	}
	attempt := 0
	for {
		if ctx.Err() != nil {
			return
		}
		connectedOnce, err := c.connectAndServe(ctx)
		if ctx.Err() != nil {
			c.report(false, len(c.Library.Catalog()), "")
			return
		}
		if connectedOnce {
			attempt = 0
		}
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
			if c.Log != nil {
				c.Log.Warn("[device-sync] disconnected from %s: %v", c.Server, err)
			}
		}
		c.report(false, len(c.Library.Catalog()), errMsg)

		delay := backoffs[min(attempt, len(backoffs)-1)]
		attempt++
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

type pageQueue struct {
	mu       sync.Mutex
	cond     *sync.Cond
	pending  []ControlMessage
	canceled map[string]struct{}
	closed   bool
}

func newPageQueue() *pageQueue {
	q := &pageQueue{
		canceled: make(map[string]struct{}),
	}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *pageQueue) enqueue(req ControlMessage) {
	q.mu.Lock()
	if !q.closed {
		q.pending = append(q.pending, req)
		q.cond.Signal()
	}
	q.mu.Unlock()
}

func (q *pageQueue) cancel(reqID string) {
	q.mu.Lock()
	q.canceled[reqID] = struct{}{}
	// Drop from pending queue immediately so workers never waste time on it.
	kept := q.pending[:0]
	for _, item := range q.pending {
		if item.ReqID != reqID {
			kept = append(kept, item)
		}
	}
	q.pending = kept
	q.mu.Unlock()
}

func (q *pageQueue) isCanceled(reqID string) bool {
	q.mu.Lock()
	_, ok := q.canceled[reqID]
	q.mu.Unlock()
	return ok
}

func (q *pageQueue) clearCanceled(reqID string) {
	q.mu.Lock()
	delete(q.canceled, reqID)
	q.mu.Unlock()
}

func (q *pageQueue) pop() (ControlMessage, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) == 0 && !q.closed {
		q.cond.Wait()
	}
	if q.closed && len(q.pending) == 0 {
		return ControlMessage{}, false
	}
	// LIFO: serve the most recently requested page first so fast scrolling jumps straight to the target.
	last := len(q.pending) - 1
	req := q.pending[last]
	q.pending = q.pending[:last]
	return req, true
}

func (q *pageQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.pending = nil
	q.cond.Broadcast()
	q.mu.Unlock()
}

func (c *Client) connectAndServe(ctx context.Context) (bool, error) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+c.Token)

	dialCtx, cancelDial := context.WithTimeout(ctx, 15*time.Second)
	ws, err := Dial(dialCtx, c.Server+"/api/devices/connect", headers)
	cancelDial()
	if err != nil {
		return false, err
	}

	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()
	go func() {
		<-sessionCtx.Done()
		_ = ws.Close()
	}()

	chapters := c.Library.Catalog()
	if err := c.sendCatalog(ws, chapters); err != nil {
		return false, err
	}
	c.report(true, len(chapters), "")
	if c.Log != nil {
		c.Log.Info("[device-sync] connected to %s (%d chapters)", c.Server, len(chapters))
	}

	// Push updated catalog whenever the local folder scanner detects changes.
	go func() {
		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-c.catalogCh:
				updated := c.Library.Catalog()
				if err := c.sendCatalog(ws, updated); err != nil {
					cancelSession()
					return
				}
				c.report(true, len(updated), "")
			}
		}
	}()

	queue := newPageQueue()
	var workers sync.WaitGroup
	const workerCount = 2
	for range workerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				req, ok := queue.pop()
				if !ok {
					return
				}
				if queue.isCanceled(req.ReqID) {
					queue.clearCanceled(req.ReqID)
					continue
				}
				c.handlePageRequest(ws, queue, req)
				queue.clearCanceled(req.ReqID)
			}
		}()
	}
	defer func() {
		queue.close()
		workers.Wait()
	}()

	// Never block the read loop so Ping/Pong and page_cancel frames are always processed immediately.
	for {
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		op, payload, err := ws.ReadMessage()
		if err != nil {
			return true, err
		}
		if op != opText {
			continue
		}
		var msg ControlMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "page_req":
			queue.enqueue(msg)
		case "page_cancel":
			if msg.ReqID != "" {
				queue.cancel(msg.ReqID)
			}
		}
	}
}

func (c *Client) sendCatalog(ws *WSConn, chapters []db.DeviceCatalogEntry) error {
	payload, err := json.Marshal(ControlMessage{
		Type:     "catalog",
		Chapters: chapters,
	})
	if err != nil {
		return err
	}
	return ws.WriteText(payload)
}

func (c *Client) handlePageRequest(ws *WSConn, queue *pageQueue, req ControlMessage) {
	sendErr := func(status int, message string) {
		if queue.isCanceled(req.ReqID) {
			return
		}
		payload, _ := json.Marshal(ControlMessage{
			Type:   "page_err",
			ReqID:  req.ReqID,
			Status: status,
			Error:  message,
		})
		_ = ws.WriteText(payload)
	}

	if req.Page < 0 {
		sendErr(http.StatusBadRequest, "Invalid page number")
		return
	}
	archive, err := c.Library.OpenByFingerprint(req.Fingerprint)
	if err != nil {
		sendErr(http.StatusNotFound, "Chapter not found on device")
		return
	}
	defer archive.Close()

	if req.Page >= len(archive.Pages) {
		sendErr(http.StatusNotFound, "Page not found")
		return
	}
	rc, err := archive.OpenPage(req.Page)
	if err != nil {
		sendErr(http.StatusNotFound, "Page not found")
		return
	}
	defer rc.Close()

	reader := bufio.NewReader(rc)
	prefix, err := reader.Peek(512)
	if err != nil && err != io.EOF {
		sendErr(http.StatusInternalServerError, "Failed to read page")
		return
	}
	contentType := http.DetectContentType(prefix)
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp" {
		sendErr(http.StatusUnsupportedMediaType, "Unsupported page image")
		return
	}

	data, err := io.ReadAll(io.LimitReader(reader, maxPageImageBytes+1))
	if err != nil {
		sendErr(http.StatusInternalServerError, "Failed to read page")
		return
	}
	if len(data) > maxPageImageBytes {
		sendErr(http.StatusRequestEntityTooLarge, fmt.Sprintf("Page exceeds %d byte limit", maxPageImageBytes))
		return
	}
	if queue.isCanceled(req.ReqID) {
		return
	}

	frame, err := encodeBinaryPage(req.ReqID, contentType, data)
	if err != nil {
		sendErr(http.StatusInternalServerError, "Failed to encode page")
		return
	}
	_ = ws.WriteBinary(frame)
}
