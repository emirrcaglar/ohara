package main

import (
	"context"
	"crypto/rand"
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
	"strings"
	"sync"
	"time"

	webui "ohara/src/ui"
)

const websiteLANAddress = "127.0.0.1:8786"

// Desktop builds may provide a default hosted origin for an existing .env token.
var lanSetupServer string

type savedLANSetup struct {
	Folder   string
	Server   string
	Token    string `json:",omitempty"`
	Password string `json:",omitempty"`
}

type lanSetupUI struct {
	ctx           context.Context
	state         string
	credentials   map[string]string
	listenAddress func() (string, error)

	mu     sync.Mutex
	config savedLANSetup
	url    string
	err    string
	cancel context.CancelFunc
	done   chan struct{}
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
		return nil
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
		Handler:           ui.routes(host, prefix, origin),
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
	if ui.credentials["OHARA_LAN_TOKEN"] != "" {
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
	return ui.credentials["OHARA_LAN_TOKEN"]
}

// start is called with mu held. The listener reports its URL after the initial scan.
func (ui *lanSetupUI) start() {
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
	address, err := ui.listenAddress()
	if err != nil {
		ui.err = err.Error()
		return
	}
	ctx, cancel := context.WithCancel(ui.ctx)
	done := make(chan struct{})
	ui.err, ui.cancel, ui.done = "", cancel, done
	options := lanOptions{
		folders: []string{ui.config.Folder}, address: address, state: ui.state,
		password: ui.password(), server: ui.config.Server,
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
				ui.url = readerURL
			}
		})
		ui.mu.Lock()
		defer ui.mu.Unlock()
		ui.url, ui.cancel = "", nil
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

func (ui *lanSetupUI) routes(host, prefix, origin string) http.Handler {
	mux := http.NewServeMux()
	ui.setupAPI(mux, prefix, "")
	if app, err := webui.SPAHandler(); err == nil {
		mux.Handle("GET "+prefix+"{$}", app)
		mux.Handle("GET /assets/", app)
		mux.Handle("GET /favicon.ico", app)
	}
	bridge := http.NewServeMux()
	if origin != "" {
		ui.setupAPI(bridge, "/bridge/", origin)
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
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		w.Header().Set("Access-Control-Allow-Headers", "X-Ohara-LAN")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Header.Get("X-Ohara-LAN") != "1" {
		http.Error(w, "Missing Ohara LAN header", http.StatusForbidden)
		return
	}
	bridge.ServeHTTP(w, r)
}

func (ui *lanSetupUI) setupAPI(mux *http.ServeMux, prefix, origin string) {
	mux.HandleFunc("GET "+prefix+"details", ui.view)
	mux.HandleFunc("POST "+prefix+"start", func(w http.ResponseWriter, r *http.Request) {
		ui.submit(w, r, origin)
	})
	mux.HandleFunc("POST "+prefix+"stop", func(w http.ResponseWriter, _ *http.Request) {
		ui.stopAndWait()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+prefix+"status", func(w http.ResponseWriter, _ *http.Request) {
		ui.mu.Lock()
		defer ui.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			OharaSetup bool   `json:"oharaSetup"`
			Starting   bool   `json:"starting"`
			URL        string `json:"url"`
		}{true, ui.cancel != nil && ui.url == "", ui.url})
	})
	mux.HandleFunc("POST "+prefix+"choose", chooseLANFolder)
}

func (ui *lanSetupUI) view(w http.ResponseWriter, _ *http.Request) {
	ui.mu.Lock()
	password := ""
	if ui.url != "" {
		password = ui.password()
	}
	view := struct {
		Folder     string `json:"folder"`
		Server     string `json:"server"`
		URL        string `json:"url"`
		Password   string `json:"password"`
		Error      string `json:"error"`
		TokenSaved bool   `json:"tokenSaved"`
		Starting   bool   `json:"starting"`
		Windows    bool   `json:"windows"`
	}{
		ui.config.Folder, ui.config.Server, ui.url, password, ui.err,
		ui.token(ui.config) != "", ui.cancel != nil && ui.url == "", runtime.GOOS == "windows",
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
	if token := strings.TrimSpace(r.PostFormValue("token")); token != "" {
		config.Token = token
	}
	if config.Server != "" {
		if _, err := newSyncClient(config.Server, ui.token(config)); err != nil {
			return errors.New("To sync your place, enter your Ohara site’s HTTPS address and the sync token from its Settings. You can also share without syncing.")
		}
	}
	if password := ui.password(); password == "" {
		config.Password = randomHex(8)
	} else if len(password) < 12 || len(password) > 72 {
		return setupPasswordError
	}
	if err := ui.save(config); err != nil {
		return err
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
