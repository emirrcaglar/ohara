package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ohara/src/internal/db"
	"ohara/src/internal/media/manga"
	"ohara/src/internal/scanner"
)

func newTestUploadEnv(t *testing.T) (*db.DB, *UploadHandler, *db.User, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := db.Init(dir)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	user, err := database.GetUserByUsername("admin")
	if err != nil || user == nil {
		t.Fatalf("get admin user: %v", err)
	}
	sc := scanner.NewScanner(database, nil, scanner.WithScanDir(filepath.Join(dir, "manga")))
	h := NewUploadHandler(database, sc, nil, dir)
	return database, h, user, dir
}

func withTestUser(req *http.Request, user *db.User) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), UserKey, user))
}

func makeValidCBZ(t *testing.T, withImage bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if withImage {
		var imgBuf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(0, 0, color.RGBA{R: 255, G: 85, B: 0, A: 255})
		if err := jpeg.Encode(&imgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatalf("encode jpeg: %v", err)
		}
		w, err := zw.Create("001.jpg")
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := w.Write(imgBuf.Bytes()); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	} else {
		w, err := zw.Create("readme.txt")
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		_, _ = w.Write([]byte("no images"))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func makeValidEPUB(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, content string) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("mimetype", "application/epub+zip")
	write("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`)
	write("OEBPS/content.opf", `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Test EPUB</dc:title></metadata>
  <manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`)
	write("OEBPS/ch1.xhtml", "<html><body><p>Hello</p></body></html>")
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func makeValidPDF() []byte {
	return []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 2 /Kids [3 0 R] >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\n%%EOF\n")
}

func runUploadFlow(t *testing.T, h *UploadHandler, user *db.User, filename string, data []byte) (*httptest.ResponseRecorder, string) {
	t.Helper()
	initBody, _ := json.Marshal(map[string]any{
		"filename":     filename,
		"size":         len(data),
		"lastModified": 1700000000000,
	})
	initReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/init", bytes.NewReader(initBody)), user)
	initRes := httptest.NewRecorder()
	h.HandleChunkedUploadInit(initRes, initReq)
	if initRes.Code != http.StatusOK {
		t.Fatalf("init %s: status=%d body=%s", filename, initRes.Code, initRes.Body.String())
	}
	var initOut struct {
		UploadID  string `json:"uploadId"`
		ChunkSize int64  `json:"chunkSize"`
	}
	if err := json.Unmarshal(initRes.Body.Bytes(), &initOut); err != nil {
		t.Fatalf("decode init %s: %v", filename, err)
	}

	chunkReq := withTestUser(httptest.NewRequest(http.MethodPut, "/api/uploads/"+initOut.UploadID+"/chunk", bytes.NewReader(data)), user)
	chunkReq.SetPathValue("id", initOut.UploadID)
	chunkReq.Header.Set("X-Chunk-Index", "0")
	chunkRes := httptest.NewRecorder()
	h.HandleChunkedUploadChunk(chunkRes, chunkReq)
	if chunkRes.Code != http.StatusOK {
		t.Fatalf("chunk %s: status=%d body=%s", filename, chunkRes.Code, chunkRes.Body.String())
	}

	completeReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/"+initOut.UploadID+"/complete", nil), user)
	completeReq.SetPathValue("id", initOut.UploadID)
	completeRes := httptest.NewRecorder()
	h.HandleChunkedUploadComplete(completeRes, completeReq)
	return completeRes, initOut.UploadID
}

func TestChunkedUploadAllFormatsAndReuploadAfterDelete(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)

	cases := []struct {
		name string
		data []byte
	}{
		{"One Piece c001.cbz", makeValidCBZ(t, true)},
		{"Dune.epub", makeValidEPUB(t)},
		{"Manual.pdf", makeValidPDF()},
	}

	for _, tc := range cases {
		res, _ := runUploadFlow(t, h, user, tc.name, tc.data)
		if res.Code != http.StatusOK {
			t.Fatalf("complete %s: got %d (%s)", tc.name, res.Code, res.Body.String())
		}
		var out struct {
			Success bool  `json:"success"`
			Indexed bool  `json:"indexed"`
			MangaID int64 `json:"mangaId"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode complete %s: %v", tc.name, err)
		}
		if !out.Success || !out.Indexed || out.MangaID <= 0 {
			t.Fatalf("unexpected complete response for %s: %+v", tc.name, out)
		}

		list, err := database.ListManga(user.ID)
		if err != nil {
			t.Fatalf("list manga: %v", err)
		}
		found := false
		for _, item := range list {
			if item.ID == out.MangaID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("uploaded %s (id=%d) missing from ListManga immediately after complete", tc.name, out.MangaID)
		}

		// Delete from DB and verify re-uploading the exact same filename succeeds.
		if err := database.DeleteManga(out.MangaID); err != nil {
			t.Fatalf("delete manga %s: %v", tc.name, err)
		}
		res2, _ := runUploadFlow(t, h, user, tc.name, tc.data)
		if res2.Code != http.StatusOK {
			t.Fatalf("re-upload %s after delete failed: got %d (%s)", tc.name, res2.Code, res2.Body.String())
		}
	}
}

func TestUploadNotBlockedByUnavailableLANHistory(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	if _, err := database.InsertLANManga("D:/Books/Dune.epub", "Dune", 100, "", manga.Metadata{}); err != nil {
		t.Fatalf("insert lan manga: %v", err)
	}
	res, _ := runUploadFlow(t, h, user, "Dune.epub", makeValidEPUB(t))
	if res.Code != http.StatusOK {
		t.Fatalf("expected upload to succeed despite LAN history row, got %d (%s)", res.Code, res.Body.String())
	}
}

func TestInvalidFilesRejectedCleanly(t *testing.T) {
	_, h, user, dir := newTestUploadEnv(t)

	cases := []struct {
		name string
		data []byte
		good []byte
	}{
		{"broken.pdf", []byte("not a pdf at all"), makeValidPDF()},
		{"empty.cbz", makeValidCBZ(t, false), makeValidCBZ(t, true)},
		{"broken.epub", []byte("not a zip"), makeValidEPUB(t)},
	}

	for _, tc := range cases {
		res, _ := runUploadFlow(t, h, user, tc.name, tc.data)
		if res.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid %s: got %d, want 422 (%s)", tc.name, res.Code, res.Body.String())
		}
		var errBody struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode error %s: %v", tc.name, err)
		}
		if errBody.Code != "invalid_file" || errBody.Error == "" {
			t.Fatalf("unexpected error body for %s: %+v", tc.name, errBody)
		}
		if _, err := os.Stat(filepath.Join(dir, "manga", tc.name)); !os.IsNotExist(err) {
			t.Fatalf("invalid file %s should not remain in manga dir", tc.name)
		}
		// Valid replacement with same name should succeed immediately.
		res2, _ := runUploadFlow(t, h, user, tc.name, tc.good)
		if res2.Code != http.StatusOK {
			t.Fatalf("valid re-upload %s after invalid rejection failed: got %d (%s)", tc.name, res2.Code, res2.Body.String())
		}
	}
}

func TestResumeStaleAssemblingSession(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	data := makeValidPDF()
	id := "0123456789abcdef0123456789abcdef"
	if err := database.CreateUploadSession(db.UploadSession{
		ID:           id,
		UserID:       user.ID,
		Filename:     "stuck.pdf",
		Size:         int64(len(data)),
		LastModified: 1700000000000,
		ChunkSize:    DefaultUploadChunkSize,
		TotalChunks:  1,
		Status:       db.UploadStatusAssembling,
		TargetPath:   h.defaultTargetPath("stuck.pdf"),
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	initBody, _ := json.Marshal(map[string]any{
		"filename":     "stuck.pdf",
		"size":         len(data),
		"lastModified": 1700000000000,
	})
	initReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/init", bytes.NewReader(initBody)), user)
	initRes := httptest.NewRecorder()
	h.HandleChunkedUploadInit(initRes, initReq)
	if initRes.Code != http.StatusOK {
		t.Fatalf("expected stale assembling session to resume, got %d (%s)", initRes.Code, initRes.Body.String())
	}
	var out struct {
		UploadID string `json:"uploadId"`
		Resumed  bool   `json:"resumed"`
	}
	_ = json.Unmarshal(initRes.Body.Bytes(), &out)
	if out.UploadID != id || !out.Resumed {
		t.Fatalf("expected resumed session %s, got %+v", id, out)
	}
}

func TestAbortedChunkDoesNotFailSession(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	data := makeValidPDF()

	initBody, _ := json.Marshal(map[string]any{
		"filename":     "retry.pdf",
		"size":         len(data),
		"lastModified": 1700000000000,
	})
	initReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/init", bytes.NewReader(initBody)), user)
	initRes := httptest.NewRecorder()
	h.HandleChunkedUploadInit(initRes, initReq)
	var initOut struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(initRes.Body.Bytes(), &initOut)

	// Send truncated chunk (simulates dropped connection / mismatch).
	badReq := withTestUser(httptest.NewRequest(http.MethodPut, "/api/uploads/"+initOut.UploadID+"/chunk", bytes.NewReader(data[:10])), user)
	badReq.SetPathValue("id", initOut.UploadID)
	badReq.Header.Set("X-Chunk-Index", "0")
	badRes := httptest.NewRecorder()
	h.HandleChunkedUploadChunk(badRes, badReq)
	if badRes.Code != http.StatusBadRequest {
		t.Fatalf("truncated chunk: got %d, want 400", badRes.Code)
	}

	session, err := database.GetUploadSession(initOut.UploadID, user.ID)
	if err != nil || session == nil {
		t.Fatalf("get session: %v", err)
	}
	if session.Status != db.UploadStatusActive {
		t.Fatalf("session status should remain active after truncated chunk, got %s", session.Status)
	}

	// Retry full chunk and complete.
	okReq := withTestUser(httptest.NewRequest(http.MethodPut, "/api/uploads/"+initOut.UploadID+"/chunk", bytes.NewReader(data)), user)
	okReq.SetPathValue("id", initOut.UploadID)
	okReq.Header.Set("X-Chunk-Index", "0")
	okRes := httptest.NewRecorder()
	h.HandleChunkedUploadChunk(okRes, okReq)
	if okRes.Code != http.StatusOK {
		t.Fatalf("retry chunk: got %d (%s)", okRes.Code, okRes.Body.String())
	}

	completeReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/"+initOut.UploadID+"/complete", nil), user)
	completeReq.SetPathValue("id", initOut.UploadID)
	completeRes := httptest.NewRecorder()
	h.HandleChunkedUploadComplete(completeRes, completeReq)
	if completeRes.Code != http.StatusOK {
		t.Fatalf("complete after retry: got %d (%s)", completeRes.Code, completeRes.Body.String())
	}
}

func TestListPendingIncludesEPUBAndPDF(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	for i, name := range []string{"a.cbz", "b.epub", "c.pdf", "legacy.mp4"} {
		id := fmt.Sprintf("%032x", i+1)
		if err := database.CreateUploadSession(db.UploadSession{
			ID:           id,
			UserID:       user.ID,
			Filename:     name,
			Size:         1024,
			LastModified: 1700000000000,
			ChunkSize:    DefaultUploadChunkSize,
			TotalChunks:  1,
			Status:       db.UploadStatusPaused,
			TargetPath:   h.defaultTargetPath(name),
		}); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	req := withTestUser(httptest.NewRequest(http.MethodGet, "/api/uploads", nil), user)
	res := httptest.NewRecorder()
	h.HandleUploadsList(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("list uploads: got %d", res.Code)
	}
	var out struct {
		Uploads []struct {
			Filename string `json:"filename"`
		} `json:"uploads"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(out.Uploads) != 3 {
		t.Fatalf("expected 3 supported uploads (cbz, epub, pdf), got %d: %+v", len(out.Uploads), out.Uploads)
	}
}

func TestPauseAllAndCancelAllUploads(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	deviceID := "11111111111111111111111111111111"
	localID := "22222222222222222222222222222222"
	queuedID := "33333333333333333333333333333333"
	fp := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	for _, sess := range []db.UploadSession{
		{
			ID:           deviceID,
			UserID:       user.ID,
			Filename:     "dev.cbz",
			Size:         100,
			Profile:      "device:" + fp,
			LastModified: 1700000000000,
			ChunkSize:    DefaultUploadChunkSize,
			TotalChunks:  1,
			Status:       db.UploadStatusActive,
			TargetPath:   h.defaultTargetPath("dev.cbz"),
		},
		{
			ID:           localID,
			UserID:       user.ID,
			Filename:     "local.pdf",
			Size:         100,
			Profile:      "",
			LastModified: 1700000000000,
			ChunkSize:    DefaultUploadChunkSize,
			TotalChunks:  1,
			Status:       db.UploadStatusActive,
			TargetPath:   h.defaultTargetPath("local.pdf"),
		},
		{
			ID:          queuedID,
			UserID:      user.ID,
			Filename:    "queued.epub",
			Size:        0,
			Profile:     "device:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			ChunkSize:   DefaultUploadChunkSize,
			TotalChunks: 0,
			Status:      db.UploadStatusQueued,
		},
	} {
		if err := database.CreateUploadSession(sess); err != nil {
			t.Fatalf("create %s: %v", sess.Filename, err)
		}
	}

	// Pause all active & queued sessions.
	pauseReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/pause-all", nil), user)
	pauseRes := httptest.NewRecorder()
	h.HandleChunkedUploadPauseAll(pauseRes, pauseReq)
	if pauseRes.Code != http.StatusOK {
		t.Fatalf("pause-all: got %d (%s)", pauseRes.Code, pauseRes.Body.String())
	}
	var pauseOut struct {
		Paused int `json:"paused"`
	}
	_ = json.Unmarshal(pauseRes.Body.Bytes(), &pauseOut)
	if pauseOut.Paused != 3 {
		t.Fatalf("expected 3 paused, got %d", pauseOut.Paused)
	}

	// Paused device upload must reject /init with 409 instead of auto-unpausing.
	initBody, _ := json.Marshal(map[string]any{
		"uploadId":     deviceID,
		"filename":     "dev.cbz",
		"size":         100,
		"lastModified": 1700000000000,
		"profile":      "device:" + fp,
	})
	initReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/init", bytes.NewReader(initBody)), user)
	initRes := httptest.NewRecorder()
	h.HandleChunkedUploadInit(initRes, initReq)
	if initRes.Code != http.StatusConflict {
		t.Fatalf("expected paused device init to return 409, got %d (%s)", initRes.Code, initRes.Body.String())
	}

	// Cancel all sessions and verify chunk directory is removed and pending list is empty.
	chunksDir := h.chunkedUploadChunksDir(deviceID)
	if err := os.MkdirAll(chunksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.chunkedUploadChunkPath(deviceID, 0), []byte("chunk"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancelReq := withTestUser(httptest.NewRequest(http.MethodDelete, "/api/uploads", nil), user)
	cancelRes := httptest.NewRecorder()
	h.HandleChunkedUploadCancelAll(cancelRes, cancelReq)
	if cancelRes.Code != http.StatusOK {
		t.Fatalf("cancel-all: got %d (%s)", cancelRes.Code, cancelRes.Body.String())
	}
	var cancelOut struct {
		Cancelled int `json:"cancelled"`
	}
	_ = json.Unmarshal(cancelRes.Body.Bytes(), &cancelOut)
	if cancelOut.Cancelled != 3 {
		t.Fatalf("expected 3 cancelled, got %d", cancelOut.Cancelled)
	}
	if _, err := os.Stat(h.chunkedUploadDir(deviceID)); !os.IsNotExist(err) {
		t.Fatalf("expected chunk dir to be removed after cancel-all")
	}

	pending, err := database.ListPendingUploadSessions(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending sessions after cancel-all, got %d", len(pending))
	}
}

func TestResumePausedDeviceUploadPreservesChunks(t *testing.T) {
	database, h, user, _ := newTestUploadEnv(t)
	data := makeValidPDF()
	id := "44444444444444444444444444444444"
	fp := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

	if err := database.CreateUploadSession(db.UploadSession{
		ID:           id,
		UserID:       user.ID,
		Filename:     "resumed.pdf",
		Size:         int64(len(data)),
		Profile:      "device:" + fp,
		LastModified: 1700000000000,
		ChunkSize:    DefaultUploadChunkSize,
		TotalChunks:  1,
		Status:       db.UploadStatusQueued,
		TargetPath:   h.defaultTargetPath("resumed.pdf"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(h.chunkedUploadChunksDir(id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.chunkedUploadChunkPath(id, 0), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertUploadChunk(id, 0, int64(len(data)), h.chunkedUploadChunkPath(id, 0)); err != nil {
		t.Fatal(err)
	}

	initBody, _ := json.Marshal(map[string]any{
		"uploadId":     id,
		"filename":     "resumed.pdf",
		"size":         len(data),
		"lastModified": 1700000000000,
		"profile":      "device:" + fp,
	})
	initReq := withTestUser(httptest.NewRequest(http.MethodPost, "/api/uploads/init", bytes.NewReader(initBody)), user)
	initRes := httptest.NewRecorder()
	h.HandleChunkedUploadInit(initRes, initReq)
	if initRes.Code != http.StatusOK {
		t.Fatalf("resume init: got %d (%s)", initRes.Code, initRes.Body.String())
	}
	var out struct {
		Resumed        bool  `json:"resumed"`
		UploadedChunks []int `json:"uploadedChunks"`
	}
	_ = json.Unmarshal(initRes.Body.Bytes(), &out)
	if !out.Resumed || len(out.UploadedChunks) != 1 || out.UploadedChunks[0] != 0 {
		t.Fatalf("expected resumed=true with chunk 0 preserved, got %+v", out)
	}
}
