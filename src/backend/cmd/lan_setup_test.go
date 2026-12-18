package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLANSetupSavesFolderAndStartsReader(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	folder := filepath.Join(root, "My Manga")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "lan-data")
	const password = "existing-password-from-file"
	const prefix = "/setup/test-session/"
	const origin = "https://ohara.example.com"
	credentials := map[string]string{"OHARA_LAN_PASSWORD": password, "OHARA_LAN_TOKEN": strings.Repeat("a", 64)}
	newUI := func() *lanSetupUI {
		setup := &lanSetupUI{
			ctx: ctx, state: state, credentials: credentials,
			listenAddress: func() (string, error) { return "127.0.0.1:0", nil },
		}
		if err := setup.load(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(setup.stopAndWait)
		return setup
	}
	setup := newUI()
	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = setup.routes(server.Listener.Addr().String(), prefix, origin, nil)
	server.Start()
	t.Cleanup(server.Close)

	request := func(method, path string, form url.Values) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(body)
	}
	if status, _ := request(http.MethodGet, "/setup/", nil); status != http.StatusNotFound {
		t.Fatalf("setup page without private link: HTTP %d", status)
	}
	if status, page := request(http.MethodGet, prefix, nil); status != http.StatusOK || !strings.Contains(page, `id="root"`) {
		t.Fatalf("initial setup: HTTP %d", status)
	}
	if status, _ := request(http.MethodGet, "/bridge/details", nil); status != http.StatusNotFound {
		t.Fatalf("bridge without a trusted origin: HTTP %d", status)
	}
	sendFromWebsite := func(method, endpoint, from, header string, body url.Values) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+"/bridge/"+endpoint, strings.NewReader(body.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", from)
		req.Header.Set("X-Ohara-LAN", header)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if from == origin && res.Header.Get("Access-Control-Allow-Origin") != origin {
			t.Fatal("bridge did not authorize the website")
		}
		if method == http.MethodOptions && res.Header.Get("Access-Control-Allow-Private-Network") != "true" {
			t.Fatal("bridge did not allow the browser's local connection")
		}
		return res.StatusCode, string(data)
	}
	if status, _ := sendFromWebsite(http.MethodOptions, "details", origin, "", nil); status != http.StatusNoContent {
		t.Fatalf("browser preflight: HTTP %d", status)
	}
	if status, _ := sendFromWebsite(http.MethodGet, "details", origin, "", nil); status != http.StatusForbidden {
		t.Fatalf("bridge without its request header: HTTP %d", status)
	}
	if status, _ := sendFromWebsite(http.MethodGet, "details", "https://another.example.com", "1", nil); status != http.StatusNotFound {
		t.Fatalf("bridge allowed another website: HTTP %d", status)
	}
	if status, _ := sendFromWebsite(http.MethodPost, "start", origin, "1", url.Values{
		"folder": {folder}, "server": {"https://another.example.com"},
	}); status != http.StatusBadRequest {
		t.Fatalf("bridge accepted an alternate sync server: HTTP %d", status)
	}
	if status, _ := sendFromWebsite(http.MethodPost, "start", origin, "1", url.Values{
		"folder": {folder},
	}); status != http.StatusNoContent {
		t.Fatalf("submitting folder: HTTP %d", status)
	}
	waitForReader := func(ui *lanSetupUI) string {
		t.Helper()
		for ctx.Err() == nil {
			ui.mu.Lock()
			address, err := ui.url, ui.err
			ui.mu.Unlock()
			if err != "" {
				t.Fatal(err)
			}
			if address != "" {
				return address
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("reader did not start")
		return ""
	}
	reader := waitForReader(setup)
	if status, body := sendFromWebsite(http.MethodGet, "status", origin, "1", nil); status != http.StatusOK ||
		!strings.Contains(body, reader) || strings.Contains(body, password) {
		t.Fatalf("reader status should expose only the address and state: HTTP %d", status)
	}
	if status, page := sendFromWebsite(http.MethodGet, "details", origin, "1", nil); status != http.StatusOK ||
		!strings.Contains(page, reader) ||
		!strings.Contains(page, password) || strings.Contains(page, credentials["OHARA_LAN_TOKEN"]) {
		t.Fatalf("ready page does not show reader details safely: HTTP %d", status)
	}
	login := []byte(`{"username":"reader","password":"` + password + `"}`)
	res, err := server.Client().Post(reader+"/api/auth/login", "application/json", bytes.NewReader(login))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || len(res.Cookies()) == 0 {
		t.Fatalf("sign in using setup details: HTTP %d", res.StatusCode)
	}

	if status, _ := sendFromWebsite(http.MethodPost, "stop", origin, "1", nil); status != http.StatusNoContent {
		t.Fatalf("stop sharing: HTTP %d", status)
	}
	var saved savedLANSetup
	data, err := os.ReadFile(filepath.Join(state, "setup.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &saved); err != nil || saved.Folder != folder ||
		saved.Password != "" || saved.Token != "" {
		t.Fatal("setup did not save the folder and server independently of .env credentials")
	}
	reopened := newUI()
	reopened.mu.Lock()
	reopened.start()
	reopened.mu.Unlock()
	waitForReader(reopened)
	t.Log("setup saved the folder, started the LAN reader, signed in using the displayed details, and started again from saved setup")
}
