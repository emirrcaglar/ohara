package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/media/manga"
	webui "ohara/src/ui"
)

const websiteLANAddress = "127.0.0.1:8786"

// Desktop builds may provide a default hosted origin for an existing .env token.
var lanSetupServer string

type savedLANSetup struct {
	Folder      string
	Server      string
	Token       string `json:",omitempty"`
	DeviceToken bool   `json:",omitempty"`
	Password    string `json:",omitempty"`
	DeviceName  string `json:",omitempty"`
	EnableLAN   *bool  `json:",omitempty"`
}

type lanSetupUI struct {
	ctx           context.Context
	state         string
	credentials   map[string]string
	listenAddress func() (string, error)

	mu        sync.Mutex
	config    savedLANSetup
	library   *lanlibrary.Library
	rescan    func()
	running   bool
	connected bool
	chapters  int
	syncErr   string
	scan      *lanlibrary.ScanProgress
	url       string
	err       string
	cancel    context.CancelFunc
	done      chan struct{}
}

func runLANSetup(desktop, website bool) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if desktop {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		root = filepath.Dir(executable)
		if filepath.Base(root) == "dist" {
			root = filepath.Dir(root)
		}
	}
	credentials, err := loadLANCredentials(filepath.Join(root, ".env"), true)
	if err != nil {
		return err
	}
	ctx, cancel := interruptContext()
	defer cancel()
	ui := &lanSetupUI{
		ctx: ctx, state: filepath.Join(root, "lan-data"), credentials: credentials, listenAddress: findLANAddress,
	}
	sessionFile := filepath.Join(ui.state, "setup-session")
	website = website && lanSetupServer != ""
	if !website {
		if existing := existingLANSetup(sessionFile); existing != "" {
			openSetupBrowser(existing)
			return nil
		}
	}
	listenAddress := "127.0.0.1:0"
	origin := ""
	if website {
		listenAddress = websiteLANAddress
		origin = lanSetupServer
	}
	listener, err := net.Listen("tcp4", listenAddress)
	if err != nil && website && websiteCompanionRunning(origin) {
		if !replaceOlderCompanion(sessionFile) {
			return nil
		}
		for range 30 {
			time.Sleep(100 * time.Millisecond)
			listener, err = net.Listen("tcp4", listenAddress)
			if err == nil {
				break
			}
		}
	}
	if err != nil {
		return err
	}
	defer listener.Close()
	if website {
		if existing := existingLANSetup(sessionFile); existing != "" {
			client := &http.Client{Timeout: 6 * time.Second}
			response, err := client.Post(existing+"stop", "", nil)
			if err != nil {
				return fmt.Errorf("stop the previous LAN companion: %w", err)
			}
			response.Body.Close()
		}
	}

	if err := ui.load(); err != nil {
		return err
	}
	host := listener.Addr().String()
	prefix := "/setup/" + randomHex(24) + "/"
	setupURL := "http://" + host + prefix
	server := &http.Server{
		Handler:           ui.routes(host, prefix, origin, cancel),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
	}
	if err := os.MkdirAll(ui.state, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(sessionFile, []byte(setupURL), 0600); err != nil {
		return err
	}
	defer func() {
		if value, err := os.ReadFile(sessionFile); err == nil && string(value) == setupURL {
			os.Remove(sessionFile)
		}
	}()
	if ui.config.Folder != "" {
		ui.mu.Lock()
		ui.start()
		ui.mu.Unlock()
	}
	if website {
		fmt.Println("Ohara LAN companion is ready. Finish setup in your Ohara website.")
	} else {
		fmt.Println("Ohara LAN setup:", setupURL)
		openSetupBrowser(setupURL)
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		<-ctx.Done()
		server.Close()
	}()
	err = server.Serve(listener)
	cancel()
	<-closed
	ui.stopAndWait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func randomHex(n int) string {
	data := make([]byte, n)
	rand.Read(data)
	return hex.EncodeToString(data)
}

func existingLANSetup(sessionFile string) string {
	value, err := os.ReadFile(sessionFile)
	if err != nil {
		return ""
	}
	address, err := url.Parse(string(value))
	if err != nil || address.Scheme != "http" || address.Hostname() != "127.0.0.1" ||
		address.Port() == "" || address.User != nil || address.RawQuery != "" || address.Fragment != "" {
		return ""
	}
	secret, ok := strings.CutPrefix(strings.TrimSuffix(address.Path, "/"), "/setup/")
	if _, err := hex.DecodeString(secret); !ok || len(secret) != 48 || err != nil {
		return ""
	}
	client := &http.Client{
		Timeout: 500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Get(address.String() + "status")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var status struct {
		OharaSetup bool `json:"oharaSetup"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&status) != nil || !status.OharaSetup {
		return ""
	}
	return address.String()
}

func currentExecutableFingerprint() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func replaceOlderCompanion(sessionFile string) bool {
	existing := existingLANSetup(sessionFile)
	if existing == "" {
		return false
	}
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Get(existing + "status")
	if err != nil {
		return false
	}
	var status struct {
		BuildID string `json:"buildId"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&status)
	res.Body.Close()

	myBuild := currentExecutableFingerprint()
	if myBuild != "" && status.BuildID == myBuild {
		return false
	}
	quitRes, err := client.Post(existing+"quit", "", nil)
	if err != nil {
		return false
	}
	quitRes.Body.Close()
	return quitRes.StatusCode == http.StatusNoContent || quitRes.StatusCode == http.StatusOK
}

func websiteCompanionRunning(origin string) bool {
	req, err := http.NewRequest(http.MethodGet, "http://"+websiteLANAddress+"/bridge/status", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Origin", origin)
	req.Header.Set("X-Ohara-LAN", "1")
	client := &http.Client{Timeout: time.Second}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && res.Header.Get("Access-Control-Allow-Origin") == origin
}

func (ui *lanSetupUI) load() error {
	data, err := os.ReadFile(filepath.Join(ui.state, "setup.json"))
	if err == nil {
		return json.Unmarshal(data, &ui.config)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if ui.credentials["OHARA_DEVICE_TOKEN"] != "" || ui.credentials["OHARA_LAN_TOKEN"] != "" {
		ui.config.Server = lanSetupServer
	}
	return nil
}

func (ui *lanSetupUI) save(config savedLANSetup) error {
	if err := os.MkdirAll(ui.state, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(ui.state, ".setup-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(config)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(ui.state, "setup.json"))
}

func (ui *lanSetupUI) password() string {
	if configured := ui.credentials["OHARA_LAN_PASSWORD"]; configured != "" {
		return configured
	}
	return ui.config.Password
}

func (ui *lanSetupUI) token(config savedLANSetup) string {
	if config.Token != "" {
		return config.Token
	}
	if dev := ui.credentials["OHARA_DEVICE_TOKEN"]; dev != "" {
		return dev
	}
	return ui.credentials["OHARA_LAN_TOKEN"]
}

func (ui *lanSetupUI) lanEnabled(config savedLANSetup) bool {
	if config.EnableLAN != nil {
		return *config.EnableLAN
	}
	return config.Server == ""
}

// start is called with mu held. The listener reports its URL after the initial scan.
func (ui *lanSetupUI) start() {
	enableLAN := ui.lanEnabled(ui.config)
	address := ""
	if enableLAN {
		if ui.password() == "" {
			config := ui.config
			config.Password = randomHex(8)
			if err := ui.save(config); err != nil {
				ui.err = err.Error()
				return
			}
			ui.config = config
		}
		if password := ui.password(); len(password) < 12 || len(password) > 72 {
			ui.err = setupPasswordError.Error()
			return
		}
		var err error
		address, err = ui.listenAddress()
		if err != nil {
			ui.err = err.Error()
			return
		}
	}
	ctx, cancel := context.WithCancel(ui.ctx)
	done := make(chan struct{})
	ui.err, ui.syncErr, ui.running, ui.connected, ui.cancel, ui.done = "", "", false, false, cancel, done
	ui.scan = &lanlibrary.ScanProgress{Phase: "discovering"}
	options := lanOptions{
		folders: []string{ui.config.Folder}, address: address, state: ui.state,
		password: ui.password(), server: ui.config.Server, enableLAN: enableLAN,
		onSyncStatus: func(connected bool, chapters int, errMsg string) {
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ctx.Err() == nil {
				ui.connected = connected
				ui.chapters = chapters
				ui.syncErr = errMsg
				if connected && !ui.config.DeviceToken && ui.config.Token != "" {
					config := ui.config
					config.DeviceToken = true
					if err := ui.save(config); err == nil {
						ui.config = config
					}
				}
			}
		},
		onScanProgress: func(progress lanlibrary.ScanProgress) {
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ctx.Err() == nil && !ui.running {
				p := progress
				ui.scan = &p
			}
		},
		onLibrary: func(lib *lanlibrary.Library) {
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ctx.Err() == nil || lib == nil {
				ui.library = lib
			}
		},
		onRescan: func(trigger func()) {
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ctx.Err() == nil || trigger == nil {
				ui.rescan = trigger
			}
		},
	}
	if options.server != "" {
		options.token = ui.token(ui.config)
	}
	go func() {
		defer close(done)
		defer cancel()
		err := serveLAN(ctx, options, func(readerURL string) {
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ctx.Err() == nil {
				ui.running = true
				ui.scan = nil
				ui.url = readerURL
			}
		})
		ui.mu.Lock()
		defer ui.mu.Unlock()
		ui.running, ui.connected, ui.scan, ui.url, ui.cancel = false, false, nil, "", nil
		if err != nil && ctx.Err() == nil {
			ui.err = err.Error()
		}
	}()
}

func (ui *lanSetupUI) stopAndWait() {
	ui.mu.Lock()
	stop, done := ui.cancel, ui.done
	ui.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
}

func (ui *lanSetupUI) routes(host, prefix, origin string, shutdown context.CancelFunc) http.Handler {
	mux := http.NewServeMux()
	ui.setupAPI(mux, prefix, "", shutdown)
	if app, err := webui.SPAHandler(); err == nil {
		mux.Handle("GET "+prefix+"{$}", app)
		mux.Handle("GET /assets/", app)
		mux.Handle("GET /favicon.ico", app)
	}
	bridge := http.NewServeMux()
	if origin != "" {
		ui.setupAPI(bridge, "/bridge/", origin, nil)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/bridge/") {
			serveLANBridge(w, r, origin, bridge)
			return
		}
		if requestOrigin := r.Header.Get("Origin"); requestOrigin != "" && requestOrigin != "http://"+host {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func serveLANBridge(w http.ResponseWriter, r *http.Request, origin string, bridge http.Handler) {
	if origin == "" || r.Header.Get("Origin") != origin {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")
	w.Header().Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Range, Content-Length, Content-Type")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST")
		w.Header().Set("Access-Control-Allow-Headers", "X-Ohara-LAN, Range")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		w.Header().Set("Access-Control-Max-Age", "86400")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Header.Get("X-Ohara-LAN") != "1" {
		http.Error(w, "Missing Ohara LAN header", http.StatusForbidden)
		return
	}
	bridge.ServeHTTP(w, r)
}

func (ui *lanSetupUI) setupAPI(mux *http.ServeMux, prefix, origin string, shutdown context.CancelFunc) {
	buildID := currentExecutableFingerprint()
	mux.HandleFunc("GET "+prefix+"details", ui.view)
	mux.HandleFunc("POST "+prefix+"start", func(w http.ResponseWriter, r *http.Request) {
		ui.submit(w, r, origin)
	})
	mux.HandleFunc("POST "+prefix+"stop", func(w http.ResponseWriter, _ *http.Request) {
		ui.stopAndWait()
		w.WriteHeader(http.StatusNoContent)
	})
	if shutdown != nil {
		mux.HandleFunc("POST "+prefix+"quit", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			go shutdown()
		})
	}
	mux.HandleFunc("GET "+prefix+"status", func(w http.ResponseWriter, _ *http.Request) {
		ui.mu.Lock()
		defer ui.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			OharaSetup bool   `json:"oharaSetup"`
			BuildID    string `json:"buildId,omitempty"`
			Starting   bool   `json:"starting"`
			Running    bool   `json:"running"`
			Connected  bool   `json:"connected"`
			Chapters   int    `json:"chapters"`
			URL        string `json:"url"`
		}{true, buildID, ui.cancel != nil && !ui.running, ui.running, ui.connected, ui.chapters, ui.url})
	})
	mux.HandleFunc("POST "+prefix+"choose", chooseLANFolder)
	mux.HandleFunc("POST "+prefix+"autostart", ui.handleAutoStart)
	mux.HandleFunc("POST "+prefix+"rescan", ui.handleRescan)
	mux.HandleFunc("GET "+prefix+"catalog", ui.handleLocalCatalog)
	mux.HandleFunc("GET "+prefix+"page/{fingerprint}/{page}", ui.handleLocalPage)
	mux.HandleFunc("GET "+prefix+"file/{fingerprint}", ui.handleLocalFile)
}

func (ui *lanSetupUI) handleRescan(w http.ResponseWriter, _ *http.Request) {
	ui.mu.Lock()
	trigger := ui.rescan
	ui.mu.Unlock()
	if trigger != nil {
		trigger()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ui *lanSetupUI) handleLocalCatalog(w http.ResponseWriter, _ *http.Request) {
	ui.mu.Lock()
	lib := ui.library
	deviceName := ui.config.DeviceName
	ui.mu.Unlock()

	fingerprints := []string{}
	if lib != nil {
		entries := lib.Catalog()
		fingerprints = make([]string, 0, len(entries))
		for _, entry := range entries {
			fingerprints = append(fingerprints, entry.Fingerprint)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		DeviceName   string   `json:"deviceName"`
		Fingerprints []string `json:"fingerprints"`
	}{
		DeviceName:   deviceName,
		Fingerprints: fingerprints,
	})
}

func (ui *lanSetupUI) handleLocalPage(w http.ResponseWriter, r *http.Request) {
	ui.mu.Lock()
	lib := ui.library
	ui.mu.Unlock()
	if lib == nil {
		http.NotFound(w, r)
		return
	}
	fingerprint := r.PathValue("fingerprint")
	if len(fingerprint) != 64 || fingerprint != strings.ToLower(fingerprint) {
		http.NotFound(w, r)
		return
	}
	if _, err := hex.DecodeString(fingerprint); err != nil {
		http.NotFound(w, r)
		return
	}
	pageIndex, err := strconv.Atoi(r.PathValue("page"))
	if err != nil || pageIndex < 0 {
		http.Error(w, "Invalid page number", http.StatusBadRequest)
		return
	}
	if file, _, filename, openErr := lib.OpenFileByFingerprint(fingerprint); openErr == nil {
		format := manga.FormatForPath(filename)
		if format == manga.FormatEPUB {
			if pageIndex != 0 {
				file.Close()
				http.NotFound(w, r)
				return
			}
			data, contentType, err := manga.ExtractEPUBCoverFile(file)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Cache-Control", "private, max-age=3600, no-transform")
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(data)
			}
			return
		}
		if format == manga.FormatPDF {
			file.Close()
			http.NotFound(w, r)
			return
		}
		file.Close()
	}

	archive, err := lib.OpenByFingerprint(fingerprint)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer archive.Close()
	if pageIndex >= len(archive.Pages) {
		http.NotFound(w, r)
		return
	}
	rc, err := archive.OpenPage(pageIndex)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	reader := bufio.NewReader(rc)
	prefix, err := reader.Peek(512)
	if err != nil && err != io.EOF {
		http.Error(w, "Failed to read page", http.StatusInternalServerError)
		return
	}
	contentType := http.DetectContentType(prefix)
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp" {
		http.Error(w, "Unsupported page image", http.StatusUnsupportedMediaType)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=3600, no-transform")
	w.Header().Set("Content-Length", strconv.FormatUint(archive.Pages[pageIndex].Size, 10))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, reader)
}

func (ui *lanSetupUI) handleLocalFile(w http.ResponseWriter, r *http.Request) {
	ui.mu.Lock()
	lib := ui.library
	ui.mu.Unlock()
	if lib == nil {
		http.NotFound(w, r)
		return
	}
	fingerprint := r.PathValue("fingerprint")
	if len(fingerprint) != 64 || fingerprint != strings.ToLower(fingerprint) {
		http.NotFound(w, r)
		return
	}
	if _, err := hex.DecodeString(fingerprint); err != nil {
		http.NotFound(w, r)
		return
	}
	file, info, filename, err := lib.OpenFileByFingerprint(fingerprint)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", manga.ContentTypeForFormat(manga.FormatForPath(filename)))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=3600, no-transform")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, filename, info.ModTime(), file)
}

func (ui *lanSetupUI) handleAutoStart(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Could not read auto-start request", http.StatusBadRequest)
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("enabled"))
	enabled := raw == "1" || strings.EqualFold(raw, "true")
	if err := setAutoStart(enabled); err != nil {
		http.Error(w, fmt.Sprintf("Could not update Windows startup setting: %v", err), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ui *lanSetupUI) view(w http.ResponseWriter, _ *http.Request) {
	hostname, _ := os.Hostname()
	ui.mu.Lock()
	password := ""
	if ui.url != "" {
		password = ui.password()
	}
	var scan *lanlibrary.ScanProgress
	if ui.scan != nil {
		copied := *ui.scan
		scan = &copied
	}
	view := struct {
		Folder            string                   `json:"folder"`
		Server            string                   `json:"server"`
		DeviceName        string                   `json:"deviceName"`
		DefaultDeviceName string                   `json:"defaultDeviceName"`
		EnableLAN         bool                     `json:"enableLAN"`
		AutoStart         bool                     `json:"autoStart"`
		Running           bool                     `json:"running"`
		Connected         bool                     `json:"connected"`
		Chapters          int                      `json:"chapters"`
		SyncError         string                   `json:"syncError"`
		Scan              *lanlibrary.ScanProgress `json:"scan,omitempty"`
		URL               string                   `json:"url"`
		Password          string                   `json:"password"`
		Error             string                   `json:"error"`
		TokenSaved        bool                     `json:"tokenSaved"`
		DeviceTokenSaved  bool                     `json:"deviceTokenSaved"`
		Starting          bool                     `json:"starting"`
		Windows           bool                     `json:"windows"`
	}{
		ui.config.Folder, ui.config.Server, ui.config.DeviceName, hostname,
		ui.lanEnabled(ui.config), isAutoStartEnabled(), ui.running, ui.connected, ui.chapters, ui.syncErr,
		scan, ui.url, password, ui.err,
		ui.token(ui.config) != "", ui.config.DeviceToken || ui.credentials["OHARA_DEVICE_TOKEN"] != "",
		ui.cancel != nil && !ui.running, runtime.GOOS == "windows",
	}
	ui.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(view)
}

func (ui *lanSetupUI) submit(w http.ResponseWriter, r *http.Request, origin string) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Could not read setup form", http.StatusBadRequest)
		return
	}
	if server := r.PostFormValue("server"); origin != "" && server != "" && server != origin {
		http.Error(w, "LAN sync must use this Ohara website", http.StatusBadRequest)
		return
	}
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if ui.cancel == nil {
		ui.err = ""
		if err := ui.configure(r); err != nil {
			ui.err = err.Error()
		} else {
			ui.start()
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

var setupPasswordError = errors.New("The local reader password needs to be 12–72 bytes. In .env, change OHARA_LAN_PASSWORD or remove that line to let Ohara choose a password. Then quit the companion (use Task Manager on Windows) and reopen sharing setup.")

func (ui *lanSetupUI) configure(r *http.Request) error {
	config := ui.config
	folder := strings.TrimSpace(r.PostFormValue("folder"))
	if !filepath.IsAbs(folder) {
		return errors.New("Choose a folder on this PC first.")
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("cannot open the selected folder: %w", err)
	}
	root.Close()
	config.Folder = filepath.Clean(folder)
	config.Server = strings.TrimSpace(r.PostFormValue("server"))
	if name := strings.TrimSpace(r.PostFormValue("deviceName")); name != "" {
		config.DeviceName = name
	}
	if rawEnableLAN := strings.TrimSpace(r.PostFormValue("enableLAN")); rawEnableLAN != "" {
		enabled := rawEnableLAN == "1" || strings.EqualFold(rawEnableLAN, "true")
		config.EnableLAN = &enabled
	} else {
		enabled := config.Server == ""
		config.EnableLAN = &enabled
	}
	if token := strings.TrimSpace(r.PostFormValue("token")); token != "" {
		config.Token = token
		config.DeviceToken = true
	}
	if !ui.lanEnabled(config) && config.Server == "" {
		return errors.New("Enter your Ohara server address or enable local LAN access.")
	}
	if config.Server != "" {
		if _, err := newSyncClient(config.Server, ui.token(config)); err != nil {
			return errors.New("Enter your Ohara server’s base HTTPS URL and a device token from its Settings.")
		}
	}
	if ui.lanEnabled(config) {
		if password := ui.password(); password == "" {
			config.Password = randomHex(8)
		} else if len(password) < 12 || len(password) > 72 {
			return setupPasswordError
		}
	}
	if err := ui.save(config); err != nil {
		return err
	}
	if rawAutoStart := strings.TrimSpace(r.PostFormValue("autoStart")); rawAutoStart != "" && runtime.GOOS == "windows" {
		enabled := rawAutoStart == "1" || strings.EqualFold(rawAutoStart, "true")
		if err := setAutoStart(enabled); err != nil {
			return fmt.Errorf("could not update Windows startup setting: %w", err)
		}
	}
	ui.config = config
	return nil
}

func findLANAddress() (string, error) {
	// UDP selects the primary IPv4 interface without sending any packets.
	address := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9}
	if conn, err := net.DialUDP("udp4", nil, address); err == nil {
		ip := conn.LocalAddr().(*net.UDPAddr).IP
		conn.Close()
		if ip.IsPrivate() {
			return net.JoinHostPort(ip.String(), "8787"), nil
		}
	}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	for _, address := range addresses {
		if ip, _, err := net.ParseCIDR(address.String()); err == nil && ip.To4() != nil && ip.IsPrivate() {
			return net.JoinHostPort(ip.String(), "8787"), nil
		}
	}
	return "", errors.New("connect this PC to your Wi-Fi or a wired LAN and try again")
}

func openSetupBrowser(url string) {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		command = exec.Command("open", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	go command.Run()
}

func chooseLANFolder(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		http.Error(w, "Enter the full folder path on this PC.", http.StatusNotImplemented)
		return
	}
	const script = `
		[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
		Add-Type -AssemblyName System.Windows.Forms
		$owner = New-Object System.Windows.Forms.Form
		$owner.TopMost = $true
		$owner.ShowInTaskbar = $false
		$dialog = New-Object System.Windows.Forms.FolderBrowserDialog
		try {
			$dialog.Description = 'Choose the folder containing your manga'
			$dialog.ShowNewFolderButton = $false
			if ($dialog.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) {
				[Console]::WriteLine($dialog.SelectedPath)
			}
		} finally {
			$dialog.Dispose()
			$owner.Dispose()
		}
	`
	output, err := exec.CommandContext(r.Context(), "powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-STA", "-Command", script).Output()
	if err != nil {
		http.Error(w, "Could not open the Windows folder picker. Enter the full folder path instead.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(strings.TrimRight(string(output), "\r\n"))
}
