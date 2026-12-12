package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ohara/src/internal/db"
)

func TestMangaOnlyLibrary(t *testing.T) {
	dir := t.TempDir()
	database, err := db.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	user, err := database.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	session, err := database.CreateSession(user.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	legacyID := strings.Repeat("a", 32)
	err = database.CreateUploadSession(db.UploadSession{
		ID: legacyID, UserID: user.ID, Filename: "old.mp4", Size: 1,
		ChunkSize: 1, TotalChunks: 1, Status: db.UploadStatusPaused,
	})
	if err != nil {
		t.Fatal(err)
	}

	previous := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previous })
	routes := SetupRoutes(database, dir, nil)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/manga", "", 200},
		{"GET", "/api/audio", "", 404},
		{"GET", "/api/video/1/info", "", 404},
		{"GET", "/video/1/stream", "", 404},
		{"GET", "/audio/1/stream", "", 404},
		{"POST", "/api/uploads/init", `{"filename":"new.mp3","size":1}`, 415},
		{"POST", "/api/uploads/init", `{"filename":"new.mp4","size":1}`, 415},
		{"GET", "/api/uploads", "", 200},
		{"GET", "/api/uploads/" + legacyID + "/status", "", 404},
		{"POST", "/api/uploads/" + legacyID + "/complete", "", 404},
		{"POST", "/api/uploads/init", `{"filename":"chapter.CBZ","size":1}`, 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.AddCookie(&http.Cookie{Name: "session", Value: session})
		res := httptest.NewRecorder()
		routes.ServeHTTP(res, req)
		if res.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d (%s)", tc.method, tc.path, res.Code, tc.status, res.Body)
		}
		if tc.path == "/api/uploads" && strings.Contains(res.Body.String(), legacyID) {
			t.Error("legacy video upload appeared in pending transfers")
		}
	}
}
