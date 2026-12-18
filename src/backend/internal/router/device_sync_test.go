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
