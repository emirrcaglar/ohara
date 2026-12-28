package router_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/logger"
	"ohara/src/internal/router"
)

func makeTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeTestCBZ(t *testing.T, path string, pages ...[]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i, data := range pages {
		w, err := zw.Create(fmt.Sprintf("%03d.png", i+1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMultiDeviceServerSyncEndToEnd(t *testing.T) {
	vpsDir := t.TempDir()
	vpsDB, err := db.Init(vpsDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vpsDB.Close() })

	admin, err := vpsDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken, err := vpsDB.CreateSession(admin.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sessionCookie := &http.Cookie{Name: "session", Value: sessionToken}

	previousMux := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previousMux })

	vps := httptest.NewServer(router.SetupRoutes(vpsDB, vpsDir, logger.New(50)))
	t.Cleanup(vps.Close)

	authedRequest := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, vps.URL+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(sessionCookie)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := vps.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// 1. Register two devices (PC and Laptop) via API.
	registerDevice := func(name string) (int64, string) {
		res := authedRequest(http.MethodPost, "/api/devices", map[string]string{"name": name})
		defer res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create device %q: HTTP %d", name, res.StatusCode)
		}
		var out struct {
			Device struct {
				ID int64 `json:"id"`
			} `json:"device"`
			Token string `json:"token"`
		}
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out.Device.ID, out.Token
	}

	pcID, pcToken := registerDevice("Desktop PC")
	laptopID, laptopToken := registerDevice("Laptop")

	// 2. Create a shared CBZ on both PC and Laptop.
	page0 := makeTestPNG(t, color.RGBA{R: 220, G: 40, B: 40, A: 255})
	page1 := makeTestPNG(t, color.RGBA{R: 40, G: 180, B: 220, A: 255})

	startDevice := func(token string, cbzName string) (context.CancelFunc, <-chan struct{}) {
		folder := t.TempDir()
		state := t.TempDir()
		writeTestCBZ(t, filepath.Join(folder, cbzName), page0, page1)

		localDB, err := db.InitLAN(state)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { localDB.Close() })

		lib, err := lanlibrary.New(localDB, logger.New(50), []string{folder})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(lib.Close)
		if err := lib.Scan(context.Background()); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		client := devicesync.NewClient(vps.URL, token, lib, logger.New(50))
		go func() {
			defer close(done)
			client.Run(ctx)
		}()
		return cancel, done
	}

	stopPC, pcDone := startDevice(pcToken, "One Piece c001.cbz")
	t.Cleanup(func() {
		stopPC()
		<-pcDone
	})

	// Wait until Desktop PC is online and its chapter appears in GET /api/manga.
	type mangaListResp struct {
		Items []struct {
			ID         int64  `json:"id"`
			FolderID   *int64 `json:"folderId"`
			Title      string `json:"title"`
			DeviceID   *int64 `json:"deviceId"`
			DeviceName string `json:"deviceName"`
			Online     *bool  `json:"online"`
			PageCount  int    `json:"pageCount"`
			Sources    []struct {
				Type       string `json:"type"`
				DeviceID   *int64 `json:"deviceId"`
				DeviceName string `json:"deviceName"`
				Online     bool   `json:"online"`
			} `json:"sources"`
		} `json:"items"`
	}

	var mangaID int64
	var folderID int64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := authedRequest(http.MethodGet, "/api/manga", nil)
		var list mangaListResp
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		if len(list.Items) == 1 && list.Items[0].Online != nil && *list.Items[0].Online {
			mangaID = list.Items[0].ID
			if list.Items[0].FolderID != nil {
				folderID = *list.Items[0].FolderID
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if mangaID >= 0 {
		t.Fatalf("expected negative device manga ID, got %d", mangaID)
	}
	if folderID >= 0 {
		t.Fatalf("expected negative virtual folder ID for device series, got %d", folderID)
	}

	// 3. Verify virtual folder appears in GET /api/folder.
	res := authedRequest(http.MethodGet, "/api/folder", nil)
	var folders struct {
		Items []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			ObjectCount int    `json:"objectCount"`
		} `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&folders); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(folders.Items) != 1 || folders.Items[0].ID != folderID || folders.Items[0].ObjectCount != 1 {
		t.Fatalf("unexpected folders: %+v", folders.Items)
	}

	// 4. Stream page 0 through the VPS WebSocket tunnel!
	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/page/0", mangaID), nil)
	gotPage0, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(gotPage0, page0) {
		t.Fatalf("page 0 stream failed: HTTP %d len=%d want=%d", res.StatusCode, len(gotPage0), len(page0))
	}

	// 5. Fetch cover (caches thumbnail on VPS).
	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/cover", mangaID), nil)
	coverBytes, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(coverBytes) == 0 {
		t.Fatalf("cover fetch failed: HTTP %d len=%d", res.StatusCode, len(coverBytes))
	}

	// 6. Save reading progress on VPS.
	res = authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/progress/1", mangaID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("save progress: HTTP %d", res.StatusCode)
	}

	// 7. Disconnect PC -> chapter stays visible marked Offline, cover still loads from VPS cache, page returns 503.
	stopPC()
	<-pcDone
	deadline = time.Now().Add(3 * time.Second)
	offlineSeen := false
	for time.Now().Before(deadline) {
		res = authedRequest(http.MethodGet, "/api/manga", nil)
		var list mangaListResp
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		if len(list.Items) == 1 && list.Items[0].Online != nil && !*list.Items[0].Online {
			offlineSeen = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !offlineSeen {
		t.Fatal("expected chapter to remain visible and marked offline after PC disconnect")
	}

	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/cover", mangaID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected cached cover while device offline, got HTTP %d", res.StatusCode)
	}

	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/page/1", mangaID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for page while device offline, got HTTP %d", res.StatusCode)
	}

	// 8. Connect Laptop with the same chapter -> deduplicated & online again, page 1 streams via failover!
	stopLaptop, laptopDone := startDevice(laptopToken, "One Piece c001.cbz")
	t.Cleanup(func() {
		stopLaptop()
		<-laptopDone
	})

	deadline = time.Now().Add(5 * time.Second)
	dedupOnline := false
	for time.Now().Before(deadline) {
		res = authedRequest(http.MethodGet, "/api/manga", nil)
		var list mangaListResp
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		if len(list.Items) == 1 && list.Items[0].Online != nil && *list.Items[0].Online && len(list.Items[0].Sources) == 2 {
			dedupOnline = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !dedupOnline {
		t.Fatal("expected chapter to deduplicate across PC + Laptop and come back online")
	}

	// Even using the original PC mangaID, VPS seamlessly fails over to the online Laptop!
	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/page/1", mangaID), nil)
	gotPage1, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(gotPage1, page1) {
		t.Fatalf("failover page 1 stream failed: HTTP %d len=%d", res.StatusCode, len(gotPage1))
	}

	// 9. Delete both devices and verify cleanup.
	for _, id := range []int64{pcID, laptopID} {
		res = authedRequest(http.MethodDelete, fmt.Sprintf("/api/devices/%d", id), nil)
		res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			t.Fatalf("delete device %d: HTTP %d", id, res.StatusCode)
		}
	}
	res = authedRequest(http.MethodGet, "/api/manga", nil)
	var finalList mangaListResp
	_ = json.NewDecoder(res.Body).Decode(&finalList)
	res.Body.Close()
	if len(finalList.Items) != 0 {
		t.Fatalf("expected 0 manga after deleting devices, got %d", len(finalList.Items))
	}
}

func TestDeviceChapterUploadToServerEndToEnd(t *testing.T) {
	vpsDir := t.TempDir()
	vpsDB, err := db.Init(vpsDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vpsDB.Close() })

	admin, err := vpsDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken, err := vpsDB.CreateSession(admin.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sessionCookie := &http.Cookie{Name: "session", Value: sessionToken}

	previousMux := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previousMux })

	vps := httptest.NewServer(router.SetupRoutes(vpsDB, vpsDir, logger.New(50)))
	t.Cleanup(vps.Close)

	authedRequest := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, vps.URL+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(sessionCookie)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := vps.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// Register device.
	res := authedRequest(http.MethodPost, "/api/devices", map[string]string{"name": "Workstation"})
	var devOut struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&devOut); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	// Create two chapters on the local device.
	page0 := makeTestPNG(t, color.RGBA{R: 200, G: 80, B: 20, A: 255})
	page1 := makeTestPNG(t, color.RGBA{R: 30, G: 120, B: 210, A: 255})
	page2 := makeTestPNG(t, color.RGBA{R: 60, G: 200, B: 90, A: 255})

	folder := t.TempDir()
	state := t.TempDir()
	writeTestCBZ(t, filepath.Join(folder, "Vinland Saga c001.cbz"), page0, page1)
	writeTestCBZ(t, filepath.Join(folder, "Vinland Saga c002.cbz"), page1, page2)

	localDB, err := db.InitLAN(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { localDB.Close() })

	lib, err := lanlibrary.New(localDB, logger.New(50), []string{folder})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Close)
	if err := lib.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	client := devicesync.NewClient(vps.URL, devOut.Token, lib, logger.New(50))
	go func() {
		defer close(done)
		client.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	type mangaItem struct {
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		FileName    string `json:"fileName"`
		CurrentPage int    `json:"currentPage"`
		Online      *bool  `json:"online"`
		Sources     []struct {
			Type string `json:"type"`
		} `json:"sources"`
	}
	type mangaListResp struct {
		Items []mangaItem `json:"items"`
	}

	var ch1ID, ch2ID int64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := authedRequest(http.MethodGet, "/api/manga", nil)
		var list mangaListResp
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		if len(list.Items) == 2 {
			for _, item := range list.Items {
				if item.Online != nil && *item.Online {
					if item.FileName == "Vinland Saga c001.cbz" {
						ch1ID = item.ID
					} else if item.FileName == "Vinland Saga c002.cbz" {
						ch2ID = item.ID
					}
				}
			}
			if ch1ID < 0 && ch2ID < 0 {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ch1ID >= 0 || ch2ID >= 0 {
		t.Fatalf("expected two negative device chapter IDs, got ch1=%d ch2=%d", ch1ID, ch2ID)
	}

	// Save reading progress on chapter 1 before uploading to verify reconciliation.
	res = authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/progress/1", ch1ID), nil)
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("save progress before upload: HTTP %d", res.StatusCode)
	}

	// 1. Trigger single chapter upload via the standard chunked upload pipeline.
	res = authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/upload", ch1ID), map[string]any{})
	if res.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("expected 202 Accepted for upload, got %d: %s", res.StatusCode, string(body))
	}
	res.Body.Close()

	// Wait for chapter 1 to be indexed on the server and deduplicated (sources == 2).
	var hostedID int64
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		res := authedRequest(http.MethodGet, "/api/manga", nil)
		var list mangaListResp
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		for _, item := range list.Items {
			if item.ID > 0 && item.FileName == "Vinland Saga c001.cbz" && len(item.Sources) == 2 {
				hostedID = item.ID
				break
			}
		}
		if hostedID > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if hostedID <= 0 {
		t.Fatal("timed out waiting for device chapter upload to complete")
	}

	// Verify chapter 1 deduplicated into server copy with preserved progress and zero duplicates.
	res = authedRequest(http.MethodGet, "/api/manga", nil)
	var afterUpload mangaListResp
	if err := json.NewDecoder(res.Body).Decode(&afterUpload); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(afterUpload.Items) != 2 {
		t.Fatalf("expected 2 deduplicated chapters, got %d", len(afterUpload.Items))
	}
	var hostedItem *mangaItem
	for i := range afterUpload.Items {
		if afterUpload.Items[i].ID == hostedID {
			hostedItem = &afterUpload.Items[i]
		}
	}
	if hostedItem == nil {
		t.Fatalf("hosted chapter %d not found in library", hostedID)
	}
	if hostedItem.CurrentPage != 1 {
		t.Fatalf("expected reading progress 1 to migrate after upload, got %d", hostedItem.CurrentPage)
	}
	if len(hostedItem.Sources) != 2 {
		t.Fatalf("expected 2 merged sources (server + device), got %+v", hostedItem.Sources)
	}

	// Uploading the same chapter again returns 409 Conflict.
	res = authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/upload", ch1ID), map[string]any{})
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for already hosted chapter, got %d", res.StatusCode)
	}

	// Disconnect device -> chapter 1 still serves pages from VPS, chapter 2 returns 503 on upload.
	cancel()
	<-done
	time.Sleep(150 * time.Millisecond)

	res = authedRequest(http.MethodGet, fmt.Sprintf("/api/manga/%d/page/0", hostedID), nil)
	gotPage, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(gotPage, page0) {
		t.Fatalf("hosted chapter page 0 failed after device disconnect: HTTP %d len=%d", res.StatusCode, len(gotPage))
	}

	res = authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/upload", ch2ID), map[string]any{})
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable for offline device upload, got %d", res.StatusCode)
	}
}

func TestDeviceMultiChapterUploadQueue(t *testing.T) {
	vpsDir := t.TempDir()
	vpsDB, err := db.Init(vpsDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vpsDB.Close() })

	admin, err := vpsDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken, err := vpsDB.CreateSession(admin.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sessionCookie := &http.Cookie{Name: "session", Value: sessionToken}

	previousMux := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previousMux })

	vps := httptest.NewServer(router.SetupRoutes(vpsDB, vpsDir, logger.New(50)))
	t.Cleanup(vps.Close)

	authedRequest := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, vps.URL+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(sessionCookie)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := vps.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := authedRequest(http.MethodPost, "/api/devices", map[string]string{"name": "Desktop"})
	var devOut struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&devOut); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()

	// Connect a mock WebSocket device so we control when each upload starts (verifying queue visibility & cancel).
	wsURL := "ws" + strings.TrimPrefix(vps.URL, "http") + "/api/devices/connect"
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+devOut.Token)
	ws, err := devicesync.Dial(context.Background(), wsURL, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	chapters := []db.DeviceCatalogEntry{
		{Fingerprint: strings.Repeat("1", 64), Filename: "Series A c001.cbz", PageCount: 10},
		{Fingerprint: strings.Repeat("2", 64), Filename: "Series A c002.cbz", PageCount: 10},
		{Fingerprint: strings.Repeat("3", 64), Filename: "Series B c001.cbz", PageCount: 10},
	}
	catPayload, _ := json.Marshal(devicesync.ControlMessage{Type: "catalog", Chapters: chapters})
	if err := ws.WriteText(catPayload); err != nil {
		t.Fatal(err)
	}

	var ids []int64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := authedRequest(http.MethodGet, "/api/manga", nil)
		var list struct {
			Items []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		}
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		if len(list.Items) == 3 {
			for _, item := range list.Items {
				ids = append(ids, item.ID)
			}
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(ids) != 3 {
		t.Fatalf("expected 3 device chapters, got %d", len(ids))
	}

	// Trigger all 3 uploads without the device starting any chunk uploads yet.
	uploadIDs := make([]string, 0, 3)
	for _, id := range ids {
		res := authedRequest(http.MethodPost, fmt.Sprintf("/api/manga/%d/upload", id), map[string]any{})
		if res.StatusCode != http.StatusAccepted {
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			t.Fatalf("upload %d: got %d (%s)", id, res.StatusCode, string(body))
		}
		var out struct {
			UploadID string `json:"uploadId"`
			Status   string `json:"status"`
		}
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if out.UploadID == "" || out.Status != "queued" {
			t.Fatalf("expected queued uploadId for %d, got %+v", id, out)
		}
		uploadIDs = append(uploadIDs, out.UploadID)
	}

	// All 3 must appear immediately in GET /api/uploads as queued and NOT complete.
	res = authedRequest(http.MethodGet, "/api/uploads", nil)
	var pending struct {
		Uploads []struct {
			UploadID string `json:"uploadId"`
			Filename string `json:"filename"`
			Status   string `json:"status"`
			Complete bool   `json:"complete"`
		} `json:"uploads"`
	}
	if err := json.NewDecoder(res.Body).Decode(&pending); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(pending.Uploads) != 3 {
		t.Fatalf("expected all 3 queued uploads in GET /api/uploads, got %d: %+v", len(pending.Uploads), pending.Uploads)
	}
	for _, u := range pending.Uploads {
		if u.Status != "queued" || u.Complete {
			t.Fatalf("expected status=queued complete=false, got %+v", u)
		}
	}

	// Cancel the second queued upload before the device ever calls /api/uploads/init.
	res = authedRequest(http.MethodDelete, "/api/uploads/"+uploadIDs[1], nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cancel queued upload: got %d", res.StatusCode)
	}

	// Legacy companion init (without uploadId) for the cancelled item must receive 404.
	legacyReq, _ := http.NewRequest(http.MethodPost, vps.URL+"/api/uploads/init", bytes.NewReader([]byte(`{"filename":"Series A c002.cbz","size":10,"profile":"device:`+strings.Repeat("2", 64)+`"}`)))
	legacyReq.Header.Set("Authorization", "Bearer "+devOut.Token)
	legacyReq.Header.Set("Content-Type", "application/json")
	legacyRes, err := vps.Client().Do(legacyReq)
	if err != nil {
		t.Fatal(err)
	}
	legacyRes.Body.Close()
	if legacyRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected cancelled queued upload init (legacy) to return 404, got %d", legacyRes.StatusCode)
	}

	// Activating the first queued upload with its uploadId transitions it from queued -> active in place.
	initReq, _ := http.NewRequest(http.MethodPost, vps.URL+"/api/uploads/init", bytes.NewReader([]byte(`{"uploadId":"`+uploadIDs[0]+`","filename":"Series A c001.cbz","size":10,"profile":"device:`+strings.Repeat("1", 64)+`"}`)))
	initReq.Header.Set("Authorization", "Bearer "+devOut.Token)
	initReq.Header.Set("Content-Type", "application/json")
	initRes, err := vps.Client().Do(initReq)
	if err != nil {
		t.Fatal(err)
	}
	var initOut struct {
		UploadID string `json:"uploadId"`
		Status   string `json:"status"`
	}
	_ = json.NewDecoder(initRes.Body).Decode(&initOut)
	initRes.Body.Close()
	if initRes.StatusCode != http.StatusOK || initOut.UploadID != uploadIDs[0] || initOut.Status != "active" {
		t.Fatalf("activate queued upload failed: HTTP %d out=%+v", initRes.StatusCode, initOut)
	}
}

func TestDeviceCodePairingAndCompanionDownload(t *testing.T) {
	vpsDir := t.TempDir()
	vpsDB, err := db.Init(vpsDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vpsDB.Close() })

	// Create a fake companion binary under dataDir/downloads to test download + trailer + SHA256.
	downloadsDir := filepath.Join(vpsDir, "downloads")
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeExe := []byte("MZ-FAKE-COMPANION-BINARY")
	if err := os.WriteFile(filepath.Join(downloadsDir, "ohara-companion.exe"), fakeExe, 0o644); err != nil {
		t.Fatal(err)
	}

	admin, err := vpsDB.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken, err := vpsDB.CreateSession(admin.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	sessionCookie := &http.Cookie{Name: "session", Value: sessionToken}

	previousMux := http.DefaultServeMux
	http.DefaultServeMux = http.NewServeMux()
	t.Cleanup(func() { http.DefaultServeMux = previousMux })

	vps := httptest.NewServer(router.SetupRoutes(vpsDB, vpsDir, logger.New(50)))
	t.Cleanup(vps.Close)

	// 1. Companion starts pairing (unauthenticated).
	startRes, err := vps.Client().Post(vps.URL+"/api/devices/pair", "application/json", bytes.NewReader([]byte(`{"name":"Gaming PC"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if startRes.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", startRes.StatusCode)
	}
	var started struct {
		Code       string `json:"code"`
		PollSecret string `json:"pollSecret"`
	}
	if err := json.NewDecoder(startRes.Body).Decode(&started); err != nil {
		t.Fatal(err)
	}
	startRes.Body.Close()

	// 2. Poll returns pending before approval.
	pollURL := fmt.Sprintf("%s/api/devices/pair/%s?secret=%s", vps.URL, started.Code, started.PollSecret)
	pollRes, err := vps.Client().Get(pollURL)
	if err != nil {
		t.Fatal(err)
	}
	var pollOut struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.NewDecoder(pollRes.Body).Decode(&pollOut)
	pollRes.Body.Close()
	if pollOut.Status != "pending" {
		t.Fatalf("expected pending, got %q", pollOut.Status)
	}

	// 3. Authenticated user approves pairing.
	approveReq, _ := http.NewRequest(http.MethodPost, vps.URL+"/api/devices/pair/"+started.Code+"/approve", bytes.NewReader([]byte(`{"name":"Desk Rig"}`)))
	approveReq.AddCookie(sessionCookie)
	approveReq.Header.Set("Content-Type", "application/json")
	approveRes, err := vps.Client().Do(approveReq)
	if err != nil {
		t.Fatal(err)
	}
	approveRes.Body.Close()
	if approveRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on approve, got %d", approveRes.StatusCode)
	}

	// 4. Poll delivers the one-time token, then disappears on replay.
	pollRes, err = vps.Client().Get(pollURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(pollRes.Body).Decode(&pollOut)
	pollRes.Body.Close()
	if pollOut.Status != "approved" || len(pollOut.Token) != 64 {
		t.Fatalf("expected approved + 64-hex token, got status=%q tokenLen=%d", pollOut.Status, len(pollOut.Token))
	}
	replayRes, _ := vps.Client().Get(pollURL)
	replayRes.Body.Close()
	if replayRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on replayed poll, got %d", replayRes.StatusCode)
	}

	// 5. Companion download appends 256-byte origin trailer on normal download, raw bytes on ?raw=1.
	dlRes, err := vps.Client().Get(vps.URL + "/downloads/ohara-companion.exe")
	if err != nil {
		t.Fatal(err)
	}
	dlBytes, _ := io.ReadAll(dlRes.Body)
	dlRes.Body.Close()
	if len(dlBytes) != len(fakeExe)+256 || !bytes.Contains(dlBytes[len(fakeExe):], []byte("OHARA_ORIGIN_V1")) {
		t.Fatalf("expected origin trailer appended to download, got len=%d", len(dlBytes))
	}

	rawRes, err := vps.Client().Get(vps.URL + "/downloads/ohara-companion.exe?raw=1")
	if err != nil {
		t.Fatal(err)
	}
	rawBytes, _ := io.ReadAll(rawRes.Body)
	rawRes.Body.Close()
	if !bytes.Equal(rawBytes, fakeExe) {
		t.Fatalf("expected raw download to match exact binary bytes")
	}

	latestRes, err := vps.Client().Get(vps.URL + "/api/companion/latest")
	if err != nil {
		t.Fatal(err)
	}
	var latest struct {
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	}
	_ = json.NewDecoder(latestRes.Body).Decode(&latest)
	latestRes.Body.Close()
	if latestRes.StatusCode != http.StatusOK || len(latest.SHA256) != 64 || latest.Size != int64(len(fakeExe)) {
		t.Fatalf("unexpected /api/companion/latest: HTTP %d %+v", latestRes.StatusCode, latest)
	}
}
