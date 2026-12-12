package router

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/lansync"
	"ohara/src/internal/scanner"
)

func TestLANReadingAndHostedProgress(t *testing.T) {
	dir := t.TempDir()
	hostDB, err := db.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hostDB.Close() })
	localDB, err := db.InitLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { localDB.Close() })
	_, err = localDB.Exec(`INSERT INTO user (username, password_hash, is_approved) VALUES ('reader', 'unused', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	localUser, err := localDB.GetUserByUsername("reader")
	if err != nil {
		t.Fatal(err)
	}
	hostUser, err := hostDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hostDB.Exec(`INSERT INTO user (username, password_hash, is_approved) VALUES ('another-reader', 'unused', 1)`); err != nil {
		t.Fatal(err)
	}
	otherUser, err := hostDB.GetUserByUsername("another-reader")
	if err != nil {
		t.Fatal(err)
	}

	shared := filepath.Join(dir, "shared")
	if err := os.Mkdir(shared, 0700); err != nil {
		t.Fatal(err)
	}
	localPath := filepath.Join(shared, "Example v01 c001.CBZ")
	writeLANTestCBZ(t, localPath, zip.Deflate, []byte{1, 2, 3})
	writeLANTestCBZ(t, filepath.Join(shared, "Example v01 c002.cbz"), zip.Deflate, []byte{3, 2, 1})
	// A CBZ next to the shared folder must never appear on the LAN.
	writeLANTestCBZ(t, filepath.Join(dir, "Outside.cbz"), zip.Store, []byte{9})

	library, err := lanlibrary.New(localDB, nil, []string{shared})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(library.Close)
	ctx := context.Background()
	if err := library.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	lan := httptest.NewServer(SetupLANRoutes(localDB, nil, library))
	t.Cleanup(lan.Close)

	previous := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previous })
	hostRoutes := SetupRoutes(hostDB, dir, nil)
	var syncCalls atomic.Int64
	host := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/lan/sync" {
			payload, err := io.ReadAll(r.Body)
			if err != nil || len(payload) > 2048 || bytes.Contains(payload, []byte("Outside")) ||
				bytes.Contains(payload, []byte("shared")) || bytes.Contains(payload, []byte("image/png")) {
				t.Errorf("unexpected sync payload: %s (%v)", payload, err)
			}
			r.Body = io.NopCloser(bytes.NewReader(payload))
			syncCalls.Add(1)
		}
		hostRoutes.ServeHTTP(w, r)
	}))
	t.Cleanup(host.Close)
	hostCookie := webSession(t, hostDB, hostUser.ID, "session")
	localCookie := webSession(t, localDB, localUser.ID, "ohara_lan_session")
	otherCookie := webSession(t, hostDB, otherUser.ID, "session")
	var token struct{ Token string }
	res := testRequest(t, host.Client(), http.MethodPost, host.URL+"/api/lan/token", hostCookie, "", 200)
	if err := json.Unmarshal(res, &token); err != nil || token.Token == "" {
		t.Fatalf("pairing: %s, %v", res, err)
	}
	testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/manga", nil, token.Token, 401)
	testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", &http.Cookie{Name: "session", Value: hostUser.Username}, "", 401)

	items, err := localDB.ListManga(localUser.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("LAN catalog: %+v (%v)", items, err)
	}
	var localID, localOnlyID int64
	for _, item := range items {
		if strings.HasSuffix(item.Path, "001.CBZ") {
			localID = item.ID
		} else {
			localOnlyID = item.ID
		}
	}
	pageURL := lan.URL + "/api/manga/" + strconv.FormatInt(localID, 10)
	testRequest(t, lan.Client(), http.MethodGet, pageURL+"/page/1", nil, "", 401)
	for _, endpoint := range []string{"/page/1", "/cover"} {
		req, err := http.NewRequest(http.MethodGet, pageURL+endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(localCookie)
		res, err := lan.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		page, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" ||
			!bytes.HasPrefix(page, []byte("\x89PNG\r\n\x1a\n")) {
			t.Fatalf("LAN %s: %d %s %q (%v)", endpoint, res.StatusCode, res.Header.Get("Content-Type"), page, err)
		}
	}
	testRequest(t, lan.Client(), http.MethodDelete, pageURL, localCookie, "", 404)
	testRequest(t, lan.Client(), http.MethodPost, lan.URL+"/api/uploads/init", localCookie, "", 404)

	// Legacy hosted metadata, a different filename, and different compression
	// must all retain the same page-compatible identity.
	hostedPath := filepath.Join(dir, "Previously uploaded.cbz")
	writeLANTestCBZ(t, hostedPath, zip.Store, []byte{1, 2, 3})
	hostedID, err := hostDB.InsertManga(hostedPath, "Previously uploaded", 3)
	if err != nil {
		t.Fatal(err)
	}
	hostedProgress := &db.ReadingProgress{Page: 2, ReadAt: time.Now().UTC().Add(-time.Minute)}
	if err := hostDB.MergeMangaProgress(hostUser.ID, hostedID, hostedProgress); err != nil {
		t.Fatal(err)
	}
	// The PC has an older offline update. Pairing must pull the hosted resume
	// without overwriting it or creating another history entry.
	if err := localDB.MergeMangaProgress(localUser.ID, localID, &db.ReadingProgress{
		Page: 1, ReadAt: hostedProgress.ReadAt.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	syncer := &lansync.Client{HTTP: host.Client(), Server: host.URL, Token: token.Token}
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	assertLANPage(t, localDB, localUser.ID, localID, 2)
	assertLANPage(t, hostDB, hostUser.ID, hostedID, 2)
	if history := testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", hostCookie, "", 200); string(bytes.TrimSpace(history)) != "[]" {
		t.Fatalf("matching archive created duplicate history: %s", history)
	}

	testRequest(t, lan.Client(), http.MethodPost, pageURL+"/progress/1", localCookie, "", 204)
	testRequest(t, lan.Client(), http.MethodPost, lan.URL+"/api/manga/"+strconv.FormatInt(localOnlyID, 10)+"/progress/2", localCookie, "", 204)
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	assertLANPage(t, hostDB, hostUser.ID, hostedID, 1)
	// Same page count with reordered images must stay separate.
	history := testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", hostCookie, "", 200)
	if !bytes.Contains(history, []byte("Example v01 c002.cbz")) || !bytes.Contains(history, []byte(`"page":2`)) {
		t.Fatalf("missing PC-only reading history: %s", history)
	}
	var entries []db.LANChapter
	if err := json.Unmarshal(history, &entries); err != nil || len(entries) != 1 {
		t.Fatalf("invalid PC-only history: %s (%v)", history, err)
	}
	resumeURL := lan.URL + "/api/lan/resume/" + entries[0].Fingerprint
	testRequest(t, lan.Client(), http.MethodGet, resumeURL, nil, "", 401)
	body := testRequest(t, lan.Client(), http.MethodGet, resumeURL, localCookie, "", 200)
	var resume struct {
		ID        int64
		Page      int
		PageCount int
	}
	if err := json.Unmarshal(body, &resume); err != nil || resume.ID != localOnlyID || resume.Page != 2 || resume.PageCount != 3 {
		t.Fatalf("opening a PC-only history entry landed on the wrong chapter or page: %s (%v)", body, err)
	}
	if other := testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", otherCookie, "", 200); string(bytes.TrimSpace(other)) != "[]" {
		t.Fatalf("another account could see PC-only history: %s", other)
	}

	// Uploading a PC-only release absorbs its history even without another sync.
	upload := filepath.Join(dir, "Example volume 1 chapter 2.cbz")
	writeLANTestCBZ(t, upload, zip.Store, []byte{3, 2, 1})
	if err := scanner.NewScanner(hostDB, nil).Index(upload); err != nil {
		t.Fatal(err)
	}
	hostEntries, err := hostDB.ListManga(hostUser.ID)
	if err != nil || len(hostEntries) != 2 {
		t.Fatalf("hosted catalog: %+v (%v)", hostEntries, err)
	}
	for _, item := range hostEntries {
		if item.ID != hostedID && (item.Progress != 2 || item.UpdatedAt == nil) {
			t.Fatalf("new upload lost LAN reading progress: %+v", item)
		}
	}
	if history := testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", hostCookie, "", 200); string(bytes.TrimSpace(history)) != "[]" {
		t.Fatalf("history remained split after upload: %s", history)
	}

	if err := os.Remove(localPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(shared, "Example v01 c002.cbz")); err != nil {
		t.Fatal(err)
	}
	if err := library.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	testRequest(t, lan.Client(), http.MethodGet, pageURL+"/page/1", localCookie, "", 404)
	testRequest(t, lan.Client(), http.MethodGet, resumeURL, localCookie, "", 404)
	assertLANPage(t, localDB, localUser.ID, localID, 1)
	testRequest(t, host.Client(), http.MethodDelete, host.URL+"/api/lan/token", hostCookie, "", 204)
	if err := syncer.Sync(ctx, localDB, localUser.ID); err == nil {
		t.Fatal("sync worked with revoked token")
	}
	t.Logf("verified direct LAN page/cover MIME, %d metadata-only sync batches, offline conflict handling, and upload reconciliation", syncCalls.Load())
}

func webSession(t *testing.T, database *db.DB, userID int64, name string) *http.Cookie {
	t.Helper()
	session, err := database.CreateSession(userID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: name, Value: session}
}

func testRequest(t *testing.T, client *http.Client, method, url string, cookie *http.Cookie, token string, status int) []byte {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != status {
		t.Fatalf("%s %s: got %d, want %d (%s; %v)", method, url, res.StatusCode, status, body, err)
	}
	return body
}

func assertLANPage(t *testing.T, database *db.DB, userID, mangaID int64, page int) {
	t.Helper()
	got, err := database.GetMangaProgress(userID, mangaID)
	if err != nil || got != page {
		t.Fatalf("progress for manga %d: got %d, want %d (%v)", mangaID, got, page, err)
	}
}

func writeLANTestCBZ(t *testing.T, path string, method uint16, pages []byte) {
	t.Helper()
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for i, page := range pages {
		file, err := archive.CreateHeader(&zip.FileHeader{Name: strconv.Itoa(i) + ".png", Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(append([]byte("\x89PNG\r\n\x1a\n"), page)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
