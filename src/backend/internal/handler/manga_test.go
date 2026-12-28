package handler

import (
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
	"strings"
	"testing"

	"ohara/src/internal/covers"
	"ohara/src/internal/db"
	"ohara/src/internal/media/manga"
)

func TestMangaInfoChapterScope(t *testing.T) {
	database, err := db.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	insert := func(path, series string, count int) int64 {
		t.Helper()
		id, err := database.InsertMangaWithMetadata(path, path, count, nil, series, &manga.Metadata{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := insert("Series 1.cbz", "Series", 3)
	second := insert("Series 2.cbz", "Series", 5)
	insert("Series empty.cbz", "Series", 0)
	moved := insert("Series 3.cbz", "Series", 8)
	if err := database.UpdateMangaFolder(moved, nil); err != nil {
		t.Fatal(err)
	}
	other := insert("Other 1.cbz", "Other", 7)
	record, err := database.GetMangaByID(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateMangaFolder(other, record.FolderID); err != nil {
		t.Fatal(err)
	}

	handler := MangaHandler{DB: database}
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/manga/%d/info", second), nil)
	req.SetPathValue("id", fmt.Sprint(second))
	response := httptest.NewRecorder()
	handler.HandleMangaInfo(response, req)
	var info MangaDetailResponse
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Chapters) != 2 || info.Chapters[0].ID != first || info.Chapters[1].ID != second ||
		info.Chapters[0].PageCount != 3 {
		t.Fatalf("unexpected chapters: %+v", info.Chapters)
	}
}

func TestMangaFileRangeCoverAndProgressLocation(t *testing.T) {
	dataDir := t.TempDir()
	database, err := db.Init(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	user, err := database.GetUserByUsername("admin")
	if err != nil || user == nil {
		t.Fatalf("failed to fetch seeded admin user: %v", err)
	}

	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 2 /Kids [3 0 R] >>\nendobj\n%%EOF\n")
	pdfPath := filepath.Join(dataDir, "manual.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes, 0644); err != nil {
		t.Fatal(err)
	}

	id, err := database.InsertMangaWithMetadata(pdfPath, "Manual", 1, nil, "", &manga.Metadata{}, manga.ParserVersion)
	if err != nil {
		t.Fatal(err)
	}

	h := MangaHandler{DB: database, Covers: covers.New(dataDir)}
	withUser := func(req *http.Request) *http.Request {
		return req.WithContext(context.WithValue(req.Context(), UserKey, user))
	}

	// Range request on /api/manga/{id}/file returns 206 Partial Content.
	rangeReq := withUser(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/file", id), nil))
	rangeReq.SetPathValue("id", fmt.Sprint(id))
	rangeReq.Header.Set("Range", "bytes=0-7")
	rangeRes := httptest.NewRecorder()
	h.HandleMangaFile(rangeRes, rangeReq)
	if rangeRes.Code != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d (%s)", rangeRes.Code, rangeRes.Body.String())
	}
	if got := rangeRes.Body.String(); got != "%PDF-1.4" {
		t.Fatalf("unexpected range body: %q", got)
	}
	if ct := rangeRes.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}

	// Upload cover thumbnail via PUT /api/manga/{id}/cover and read it back.
	var imgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 20, 30))
	for y := range 30 {
		for x := range 20 {
			img.Set(x, y, color.RGBA{R: 20, G: 20, B: 20, A: 255})
		}
	}
	if err := jpeg.Encode(&imgBuf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	putReq := withUser(httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/manga/%d/cover", id), bytes.NewReader(imgBuf.Bytes())))
	putReq.SetPathValue("id", fmt.Sprint(id))
	putRes := httptest.NewRecorder()
	h.HandleMangaCoverUpload(putRes, putReq)
	if putRes.Code != http.StatusNoContent {
		t.Fatalf("cover upload expected 204, got %d (%s)", putRes.Code, putRes.Body.String())
	}

	coverReq := withUser(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/cover", id), nil))
	coverReq.SetPathValue("id", fmt.Sprint(id))
	coverRes := httptest.NewRecorder()
	h.HandleMangaCover(coverRes, coverReq)
	if coverRes.Code != http.StatusOK || coverRes.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("cover fetch failed: code=%d ct=%q", coverRes.Code, coverRes.Header().Get("Content-Type"))
	}

	// Progress update with JSON location + pageCount backfill.
	progBody := `{"location":"epubcfi(/6/4[ch1]!/4/2)","pageCount":12}`
	progReq := withUser(httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/progress/5", id), strings.NewReader(progBody)))
	progReq.SetPathValue("id", fmt.Sprint(id))
	progReq.SetPathValue("page", "5")
	progRes := httptest.NewRecorder()
	h.HandleMangaProgress(progRes, progReq)
	if progRes.Code != http.StatusNoContent {
		t.Fatalf("progress update expected 204, got %d (%s)", progRes.Code, progRes.Body.String())
	}

	infoReq := withUser(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/info", id), nil))
	infoReq.SetPathValue("id", fmt.Sprint(id))
	infoRes := httptest.NewRecorder()
	h.HandleMangaInfo(infoRes, infoReq)
	var detail MangaDetailResponse
	if err := json.Unmarshal(infoRes.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Format != manga.FormatPDF || detail.PageCount != 12 || detail.CurrentPage != 5 || detail.Location != "epubcfi(/6/4[ch1]!/4/2)" {
		t.Fatalf("unexpected detail response: %+v", detail)
	}
}
