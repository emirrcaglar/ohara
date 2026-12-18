package router

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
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

func TestLANNaturalOrderPreservesSavedPages(t *testing.T) {
	dir := t.TempDir()
	localDB, err := db.InitLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { localDB.Close() })
	if _, err := localDB.Exec(`INSERT INTO user (id, username, password_hash, is_approved) VALUES (1, 'reader', 'unused', 1)`); err != nil {
		t.Fatal(err)
	}
	filename := "Natural order.cbz"
	file, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	legacyHash := sha256.New()
	for _, name := range []string{"1", "10", "2"} {
		entry, err := writer.Create(name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		page := []byte("\x89PNG\r\n\x1a\n" + name)
		if _, err := entry.Write(page); err != nil {
			t.Fatal(err)
		}
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(page)))
		legacyHash.Write(size[:])
		legacyHash.Write(page)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	fingerprint := fmt.Sprintf("%x", legacyHash.Sum(nil))
	id, err := localDB.InsertManga(filepath.Join("lan-library", fingerprint, filename), "Natural order", 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := localDB.UpsertMangaProgress(1, id, 1); err != nil {
		t.Fatal(err)
	}
	library, err := lanlibrary.New(localDB, nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(library.Close)
	if err := library.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	lan := httptest.NewServer(SetupLANRoutes(localDB, nil, library))
	t.Cleanup(lan.Close)
	cookie := webSession(t, localDB, 1, "ohara_lan_session")
	mangaURL := lan.URL + "/api/manga/" + strconv.FormatInt(id, 10)
	for i, name := range []string{"1", "2", "10"} {
		page := testRequest(t, lan.Client(), http.MethodGet, mangaURL+"/page/"+strconv.Itoa(i), cookie, "", 200)
		if string(page) != "\x89PNG\r\n\x1a\n"+name {
			t.Fatalf("display page %d returned %q", i, page)
		}
	}
	resumeURL := lan.URL + "/api/lan/resume/" + fingerprint
	resume := testRequest(t, lan.Client(), http.MethodGet, resumeURL, cookie, "", 200)
	var position struct {
		ID   int64
		Page int
	}
	if err := json.Unmarshal(resume, &position); err != nil || position.ID != id || position.Page != 2 {
		t.Fatalf("legacy resume returned %s (%v)", resume, err)
	}
	testRequest(t, lan.Client(), http.MethodPost, mangaURL+"/progress/1", cookie, "", 204)
	assertLANPage(t, localDB, 1, id, 2)
	catalog := testRequest(t, lan.Client(), http.MethodGet, lan.URL+"/api/manga", cookie, "", 200)
	if !bytes.Contains(catalog, []byte(`"currentPage":1`)) {
		t.Fatalf("expected display position in catalog: %s", catalog)
	}
	hostDB, err := db.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hostDB.Close() })
	admin, err := hostDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	previous := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previous })
	host := httptest.NewTLSServer(SetupRoutes(hostDB, dir, nil))
	t.Cleanup(host.Close)
	session := webSession(t, hostDB, admin.ID, "session")
	var token struct{ Token string }
	if err := json.Unmarshal(testRequest(t, host.Client(), http.MethodPost, host.URL+"/api/lan/token", session, "", 200), &token); err != nil {
		t.Fatal(err)
	}
	syncer := &lansync.Client{HTTP: host.Client(), Server: host.URL, Token: token.Token, OpenLANArchive: library.Open}
	if err := syncer.Sync(context.Background(), localDB, 1); err != nil {
		t.Fatal(err)
	}
	history, err := hostDB.LANHistory(admin.ID)
	if err != nil || len(history) != 1 || history[0].Progress.Page != 2 ||
		history[0].DisplayPage == nil || *history[0].DisplayPage != 1 {
		t.Fatalf("history did not keep both page indices: %+v (%v)", history, err)
	}
}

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
	hostedLibraryURL := host.URL + "/api/manga"
	hostedHistoryURL := hostedLibraryURL + "/" + strconv.FormatInt(hostedID, 10) + "/history"
	testRequest(t, host.Client(), http.MethodDelete, hostedHistoryURL, nil, "", 401)
	testRequest(t, host.Client(), http.MethodDelete, hostedHistoryURL, hostCookie, "", 204)
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	if library := testRequest(t, host.Client(), http.MethodGet, hostedLibraryURL, hostCookie, "", 200); !bytes.Contains(library, []byte(`"hiddenFromHome":true`)) ||
		!bytes.Contains(library, []byte(`"currentPage":2`)) {
		t.Fatalf("hidden hosted chapter lost its library entry or progress: %s", library)
	}
	if library := testRequest(t, host.Client(), http.MethodGet, hostedLibraryURL, otherCookie, "", 200); bytes.Contains(library, []byte(`"hiddenFromHome":true`)) {
		t.Fatalf("another account inherited the hosted chapter dismissal: %s", library)
	}
	if history := testRequest(t, host.Client(), http.MethodGet, host.URL+"/api/lan/history", hostCookie, "", 200); string(bytes.TrimSpace(history)) != "[]" {
		t.Fatalf("matching archive created duplicate history: %s", history)
	}

	testRequest(t, lan.Client(), http.MethodPost, pageURL+"/progress/1", localCookie, "", 204)
	testRequest(t, lan.Client(), http.MethodPost, lan.URL+"/api/manga/"+strconv.FormatInt(localOnlyID, 10)+"/progress/2", localCookie, "", 204)
	// A future update must neither advance the hosted copy nor block the
	// valid PC-only update sent in the same batch.
	if err := localDB.MergeMangaProgress(localUser.ID, localID, &db.ReadingProgress{
		Page: 0, ReadAt: time.Now().UTC().Add(3 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	assertLANPage(t, hostDB, hostUser.ID, hostedID, 2)
	assertLANPage(t, localDB, localUser.ID, localID, 0)
	testRequest(t, lan.Client(), http.MethodPost, pageURL+"/progress/1", localCookie, "", 204)
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	assertLANPage(t, hostDB, hostUser.ID, hostedID, 1)
	if library := testRequest(t, host.Client(), http.MethodGet, hostedLibraryURL, hostCookie, "", 200); bytes.Contains(library, []byte(`"hiddenFromHome":true`)) {
		t.Fatalf("new reading progress did not restore hosted chapter history: %s", library)
	}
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

	historyURL := host.URL + "/api/lan/history"
	removeURL := historyURL + "/" + entries[0].Fingerprint
	testRequest(t, host.Client(), http.MethodDelete, removeURL, nil, "", 401)
	testRequest(t, host.Client(), http.MethodDelete, removeURL, otherCookie, "", 204)
	if history := testRequest(t, host.Client(), http.MethodGet, historyURL, hostCookie, "", 200); !bytes.Contains(history, []byte(entries[0].Fingerprint)) {
		t.Fatalf("another account hid PC-only history: %s", history)
	}
	for range 2 {
		testRequest(t, host.Client(), http.MethodDelete, removeURL, hostCookie, "", 204)
	}
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	if history := testRequest(t, host.Client(), http.MethodGet, historyURL, hostCookie, "", 200); string(bytes.TrimSpace(history)) != "[]" {
		t.Fatalf("syncing the same reading progress restored hidden history: %s", history)
	}
	assertLANPage(t, localDB, localUser.ID, localOnlyID, 2)
	if err := localDB.MergeMangaProgress(localUser.ID, localOnlyID, &db.ReadingProgress{
		Page: 2, ReadAt: entries[0].Progress.ReadAt.Add(time.Millisecond),
	}); err != nil {
		t.Fatal(err)
	}
	if err := syncer.Sync(ctx, localDB, localUser.ID); err != nil {
		t.Fatal(err)
	}
	if history := testRequest(t, host.Client(), http.MethodGet, historyURL, hostCookie, "", 200); !bytes.Contains(history, []byte(entries[0].Fingerprint)) {
		t.Fatalf("rereading the chapter did not restore PC-only history: %s", history)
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

	renamed := filepath.Join(shared, "New title c007.CBZ")
	if err := os.Rename(localPath, renamed); err != nil {
		t.Fatal(err)
	}
	if err := library.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	item, err := localDB.GetMangaByID(localID)
	if err != nil || item == nil || filepath.Base(item.Path) != "New title c007.CBZ" ||
		item.Title != "New title c007" || item.SeriesTitle != "New title" {
		t.Fatalf("rename did not update metadata in place: %+v (%v)", item, err)
	}
	assertLANPage(t, localDB, localUser.ID, localID, 1)
	testRequest(t, lan.Client(), http.MethodGet, pageURL+"/page/1", localCookie, "", 200)
	if err := os.Remove(renamed); err != nil {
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
