package devicesync

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
)

// ChapterLibrary is the minimal local archive interface required by Client.
type ChapterLibrary interface {
	Catalog() []db.DeviceCatalogEntry
	OpenByFingerprint(fingerprint string) (*manga.Archive, error)
	OpenFileByFingerprint(fingerprint string) (*os.File, fs.FileInfo, string, error)
}

// Client maintains a persistent WebSocket tunnel from a local device to the hosted Ohara VPS.
type Client struct {
	Server   string
	Token    string
	Library  ChapterLibrary
	Log      *logger.Logger
	OnStatus func(connected bool, chapters int, errMsg string)

	catalogCh chan struct{}
}

func NewClient(server, token string, library ChapterLibrary, log *logger.Logger) *Client {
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

type uploadQueue struct {
	mu      sync.Mutex
	cond    *sync.Cond
	pending []ControlMessage
	queued  map[string]struct{}
	closed  bool
}

func newUploadQueue() *uploadQueue {
	q := &uploadQueue{
		queued: make(map[string]struct{}),
	}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *uploadQueue) enqueue(req ControlMessage) {
	q.mu.Lock()
	if !q.closed {
		if _, exists := q.queued[req.Fingerprint]; !exists {
			q.queued[req.Fingerprint] = struct{}{}
			q.pending = append(q.pending, req)
			q.cond.Signal()
		}
	}
	q.mu.Unlock()
}

func (q *uploadQueue) pop() (ControlMessage, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) == 0 && !q.closed {
		q.cond.Wait()
	}
	if q.closed && len(q.pending) == 0 {
		return ControlMessage{}, false
	}
	req := q.pending[0]
	q.pending = q.pending[1:]
	delete(q.queued, req.Fingerprint)
	return req, true
}

func (q *uploadQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.pending = nil
	q.queued = make(map[string]struct{})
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
				c.handleRequest(ws, queue, req)
				queue.clearCanceled(req.ReqID)
			}
		}()
	}
	defer func() {
		queue.close()
		workers.Wait()
	}()

	uploads := newUploadQueue()
	var uploadWorker sync.WaitGroup
	uploadWorker.Add(1)
	go func() {
		defer uploadWorker.Done()
		for {
			req, ok := uploads.pop()
			if !ok {
				return
			}
			if sessionCtx.Err() != nil {
				return
			}
			c.handleUploadRequest(sessionCtx, req)
		}
	}()
	defer func() {
		cancelSession()
		uploads.close()
		uploadWorker.Wait()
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
		case "page_req", "file_req":
			queue.enqueue(msg)
		case "page_cancel":
			if msg.ReqID != "" {
				queue.cancel(msg.ReqID)
			}
		case "upload_req":
			if msg.Fingerprint != "" {
				uploads.enqueue(msg)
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

func (c *Client) handleRequest(ws *WSConn, queue *pageQueue, req ControlMessage) {
	if req.Type == "file_req" {
		c.handleFileRequest(ws, queue, req)
		return
	}
	c.handlePageRequest(ws, queue, req)
}

func (c *Client) handleFileRequest(ws *WSConn, queue *pageQueue, req ControlMessage) {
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

	file, info, filename, err := c.Library.OpenFileByFingerprint(req.Fingerprint)
	if err != nil {
		sendErr(http.StatusNotFound, "File not found on device")
		return
	}
	defer file.Close()

	totalSize := info.Size()
	contentType := manga.ContentTypeForFormat(manga.FormatForPath(filename))
	if req.Length == 0 {
		if queue.isCanceled(req.ReqID) {
			return
		}
		frame, err := encodeBinaryFile(req.ReqID, contentType, totalSize, 0, nil)
		if err != nil {
			sendErr(http.StatusInternalServerError, "Failed to encode file metadata")
			return
		}
		_ = ws.WriteBinary(frame)
		return
	}

	if req.Offset < 0 || req.Offset >= totalSize || req.Length < 0 {
		sendErr(http.StatusRequestedRangeNotSatisfiable, "Range not satisfiable")
		return
	}
	readLen := min(req.Length, int64(maxFileChunkBytes), totalSize-req.Offset)
	data := make([]byte, readLen)
	if readLen > 0 {
		n, err := io.ReadFull(io.NewSectionReader(file, req.Offset, readLen), data)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			sendErr(http.StatusInternalServerError, "Failed to read file range")
			return
		}
		data = data[:n]
	}
	if queue.isCanceled(req.ReqID) {
		return
	}
	frame, err := encodeBinaryFile(req.ReqID, contentType, totalSize, req.Offset, data)
	if err != nil {
		sendErr(http.StatusInternalServerError, "Failed to encode file range")
		return
	}
	_ = ws.WriteBinary(frame)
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

	// Handle EPUB cover extraction on page 0 and reject page requests for PDFs cleanly.
	if file, _, filename, openErr := c.Library.OpenFileByFingerprint(req.Fingerprint); openErr == nil {
		format := manga.FormatForPath(filename)
		if format == manga.FormatEPUB {
			if req.Page != 0 {
				file.Close()
				sendErr(http.StatusNotFound, "Page not found")
				return
			}
			data, contentType, err := manga.ExtractEPUBCoverFile(file)
			if err != nil {
				sendErr(http.StatusNotFound, "Cover not found")
				return
			}
			if queue.isCanceled(req.ReqID) {
				return
			}
			frame, err := encodeBinaryPage(req.ReqID, contentType, data)
			if err != nil {
				sendErr(http.StatusInternalServerError, "Failed to encode cover")
				return
			}
			_ = ws.WriteBinary(frame)
			return
		}
		if format == manga.FormatPDF {
			file.Close()
			sendErr(http.StatusNotFound, "Page not found")
			return
		}
		file.Close()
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

func (c *Client) handleUploadRequest(ctx context.Context, req ControlMessage) {
	file, info, filename, err := c.Library.OpenFileByFingerprint(req.Fingerprint)
	if err != nil {
		if c.Log != nil {
			c.Log.Warn("[device-sync] upload skipped fingerprint=%s: %v", req.Fingerprint[:min(8, len(req.Fingerprint))], err)
		}
		return
	}
	defer file.Close()

	baseURL := c.Server
	if strings.HasPrefix(baseURL, "wss://") {
		baseURL = "https://" + strings.TrimPrefix(baseURL, "wss://")
	} else if strings.HasPrefix(baseURL, "ws://") {
		baseURL = "http://" + strings.TrimPrefix(baseURL, "ws://")
	}
	httpClient := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	initPayload := map[string]any{
		"filename":     filename,
		"size":         info.Size(),
		"lastModified": info.ModTime().UnixMilli(),
		"profile":      "device:" + req.Fingerprint,
		"folderId":     req.FolderID,
	}
	if req.UploadID != "" {
		initPayload["uploadId"] = req.UploadID
	}
	initBody, err := json.Marshal(initPayload)
	if err != nil {
		return
	}
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/uploads/init", bytes.NewReader(initBody))
	if err != nil {
		return
	}
	initReq.Header.Set("Authorization", "Bearer "+c.Token)
	initReq.Header.Set("Content-Type", "application/json")
	initRes, err := httpClient.Do(initReq)
	if err != nil {
		if c.Log != nil {
			c.Log.Warn("[device-sync] upload init failed file=%q: %v", filename, err)
		}
		return
	}
	var initData struct {
		UploadID       string `json:"uploadId"`
		ChunkSize      int64  `json:"chunkSize"`
		TotalChunks    int64  `json:"totalChunks"`
		UploadedChunks []int  `json:"uploadedChunks"`
		Status         string `json:"status"`
	}
	decodeErr := json.NewDecoder(initRes.Body).Decode(&initData)
	initRes.Body.Close()
	if initRes.StatusCode != http.StatusOK || decodeErr != nil || initData.UploadID == "" || initData.Status == "complete" {
		return
	}

	uploaded := make(map[int]struct{}, len(initData.UploadedChunks))
	for _, idx := range initData.UploadedChunks {
		uploaded[idx] = struct{}{}
	}
	size := info.Size()
	for i := int64(0); i < initData.TotalChunks; i++ {
		if _, done := uploaded[int(i)]; done {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		offset := i * initData.ChunkSize
		chunkLen := min(initData.ChunkSize, size-offset)
		var chunkErr error
		chunkOK := false
		for attempt := 0; attempt < 3; attempt++ {
			if ctx.Err() != nil {
				return
			}
			chunkReq, err := http.NewRequestWithContext(
				ctx,
				http.MethodPut,
				baseURL+"/api/uploads/"+initData.UploadID+"/chunk",
				io.NewSectionReader(file, offset, chunkLen),
			)
			if err != nil {
				return
			}
			chunkReq.ContentLength = chunkLen
			chunkReq.Header.Set("Authorization", "Bearer "+c.Token)
			chunkReq.Header.Set("Content-Type", "application/octet-stream")
			chunkReq.Header.Set("X-Chunk-Index", strconv.FormatInt(i, 10))
			chunkRes, err := httpClient.Do(chunkReq)
			if err != nil {
				chunkErr = err
			} else {
				status := chunkRes.StatusCode
				chunkRes.Body.Close()
				if status == http.StatusOK {
					chunkOK = true
					break
				}
				if status < 500 && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests {
					return
				}
				chunkErr = fmt.Errorf("status %d", status)
			}
			if attempt < 2 {
				backoff := time.Duration(attempt+1) * time.Second
				timer := time.NewTimer(backoff)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}
		if !chunkOK {
			if c.Log != nil {
				c.Log.Warn("[device-sync] upload chunk failed file=%q chunk=%d: %v", filename, i, chunkErr)
			}
			return
		}
	}

	completeReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/uploads/"+initData.UploadID+"/complete", nil)
	if err != nil {
		return
	}
	completeReq.Header.Set("Authorization", "Bearer "+c.Token)
	completeRes, err := httpClient.Do(completeReq)
	if err != nil {
		if c.Log != nil {
			c.Log.Warn("[device-sync] upload complete failed file=%q: %v", filename, err)
		}
		return
	}
	completeRes.Body.Close()
}
