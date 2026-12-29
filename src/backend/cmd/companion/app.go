package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ohara/src/internal/agentlib"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/logger"
)

type PairingView struct {
	Code string `json:"code"`
	URL  string `json:"url"`
}

type CompanionState struct {
	Server          string                 `json:"server"`
	DeviceName      string                 `json:"deviceName"`
	Paired          bool                   `json:"paired"`
	Folders         []string               `json:"folders"`
	Connected       bool                   `json:"connected"`
	Scanning        bool                   `json:"scanning"`
	Scan            *agentlib.ScanProgress `json:"scan,omitempty"`
	Chapters        int                    `json:"chapters"`
	SyncError       string                 `json:"syncError"`
	AutoStart       bool                   `json:"autoStart"`
	UpdateAvailable bool                   `json:"updateAvailable"`
	Updating        bool                   `json:"updating"`
	Pairing         *PairingView           `json:"pairing,omitempty"`
	Logs            []logger.Entry         `json:"logs"`
}

type App struct {
	ctx  context.Context
	log  *logger.Logger
	tray *systemTray

	mu              sync.Mutex
	cfg             CompanionConfig
	token           string
	lib             *agentlib.Library
	connected       bool
	scanning        bool
	scan            *agentlib.ScanProgress
	chapters        int
	syncError       string
	updateAvailable bool
	updating        bool
	updateCheck     uint64
	pairing         *PairingView
	pairCancel      context.CancelFunc
	syncCancel      context.CancelFunc
	syncDone        chan struct{}
	rescanCh        chan struct{}
	quitting        bool
}

func NewApp() *App {
	return &App{
		log:      logger.New(120),
		rescanCh: make(chan struct{}, 1),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	cfg, token, err := loadConfig()
	if err != nil {
		a.log.Warn("[companion] failed to load config: %v", err)
	}
	dir, _ := companionDataDir()
	cachePath := ""
	if dir != "" {
		cachePath = dir + "/cache.json"
	}

	a.mu.Lock()
	a.cfg = cfg
	a.token = token
	a.lib = agentlib.New(cachePath, a.log)
	a.lib.SetFolders(cfg.Folders)
	a.lib.SetOnScanProgress(func(p agentlib.ScanProgress) {
		a.mu.Lock()
		if p.Phase == "done" {
			a.scanning = false
			a.scan = nil
			a.chapters = len(a.lib.Catalog())
		} else {
			copied := p
			a.scanning = true
			a.scan = &copied
		}
		a.mu.Unlock()
		a.emitState()
	})
	a.mu.Unlock()

	a.tray = startSystemTray(
		func() { a.showWindow() },
		func() { a.OpenWebLibrary() },
		func() { a.RescanNow() },
		func() { a.QuitApp() },
	)

	// Forward live log entries to the UI.
	go func() {
		ch := a.log.Subscribe()
		defer a.log.Unsubscribe(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ch:
				a.emitState()
			}
		}
	}()

	if token != "" && cfg.Server != "" {
		a.startSync()
	}
	if cfg.Server != "" {
		go func() {
			time.Sleep(4 * time.Second)
			_, _ = a.CheckForUpdate()
		}()
	}
	a.emitState()
}

func (a *App) shutdown(_ context.Context) {
	a.CancelPairing()
	a.stopSync()
	if a.tray != nil {
		a.tray.Close()
	}
	a.mu.Lock()
	if a.lib != nil {
		a.lib.Close()
	}
	a.mu.Unlock()
}

func (a *App) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	quitting := a.quitting
	a.mu.Unlock()
	if quitting {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}

func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
}

func (a *App) QuitApp() {
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	if a.tray != nil {
		a.tray.Close()
	}
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

func (a *App) GetState() CompanionState {
	a.mu.Lock()
	defer a.mu.Unlock()

	var scanCopy *agentlib.ScanProgress
	if a.scan != nil {
		c := *a.scan
		scanCopy = &c
	}
	var pairCopy *PairingView
	if a.pairing != nil {
		c := *a.pairing
		pairCopy = &c
	}
	folders := append([]string(nil), a.cfg.Folders...)
	if folders == nil {
		folders = []string{}
	}
	logs := a.log.Entries()
	if len(logs) > 60 {
		logs = logs[len(logs)-60:]
	}
	return CompanionState{
		Server:          a.cfg.Server,
		DeviceName:      a.cfg.DeviceName,
		Paired:          a.token != "" && a.cfg.Server != "",
		Folders:         folders,
		Connected:       a.connected,
		Scanning:        a.scanning,
		Scan:            scanCopy,
		Chapters:        a.chapters,
		SyncError:       a.syncError,
		AutoStart:       isAutoStartEnabled(),
		UpdateAvailable: a.updateAvailable,
		Updating:        a.updating,
		Pairing:         pairCopy,
		Logs:            logs,
	}
}

func (a *App) emitState() {
	state := a.GetState()
	if a.tray != nil {
		switch {
		case !state.Paired:
			a.tray.SetTooltip("Ohara Companion · Not paired")
		case state.Connected:
			a.tray.SetTooltip(fmt.Sprintf("Ohara Companion · Live (%d chapters)", state.Chapters))
		default:
			a.tray.SetTooltip("Ohara Companion · Reconnecting…")
		}
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "state", state)
	}
}

func normalizeServerURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("Enter your Ohara server URL (e.g. https://ohara.example.com)")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return "", errors.New("Enter a valid http:// or https:// Ohara server URL")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// StartPairing initiates browser device-code pairing (no localhost bridge or CORS needed).
func (a *App) StartPairing(rawServer, rawName string) (PairingView, error) {
	serverURL, err := normalizeServerURL(rawServer)
	if err != nil {
		return PairingView{}, err
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = a.cfg.DeviceName
	}
	if name == "" {
		name = "My PC"
	}

	a.CancelPairing()

	body, _ := json.Marshal(map[string]string{"name": name})
	httpClient := &http.Client{Timeout: 15 * time.Second}
	res, err := httpClient.Post(serverURL+"/api/devices/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		return PairingView{}, fmt.Errorf("could not reach %s: %w", serverURL, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return PairingView{}, fmt.Errorf("server rejected pairing (HTTP %d): %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out struct {
		Code       string `json:"code"`
		PollSecret string `json:"pollSecret"`
		ExpiresIn  int    `json:"expiresIn"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Code == "" || out.PollSecret == "" {
		return PairingView{}, errors.New("invalid pairing response from server")
	}

	approveURL := fmt.Sprintf("%s/settings?pair=%s", serverURL, url.QueryEscape(out.Code))
	view := PairingView{Code: out.Code, URL: approveURL}

	pairCtx, cancel := context.WithTimeout(a.ctx, time.Duration(max(out.ExpiresIn, 60))*time.Second)
	a.mu.Lock()
	a.setServerLocked(serverURL)
	a.cfg.DeviceName = name
	a.pairing = &view
	a.pairCancel = cancel
	a.syncError = ""
	a.mu.Unlock()
	_ = saveConfig(a.cfg, a.token)

	a.log.Info("[companion] pairing started code=%s server=%s", out.Code, serverURL)
	a.emitState()

	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, approveURL)
	}

	go a.pollPairing(pairCtx, serverURL, out.Code, out.PollSecret)
	return view, nil
}

func (a *App) pollPairing(ctx context.Context, serverURL, code, secret string) {
	client := &http.Client{Timeout: 10 * time.Second}
	pollURL := fmt.Sprintf("%s/api/devices/pair/%s?secret=%s", serverURL, url.PathEscape(code), url.QueryEscape(secret))
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			a.mu.Lock()
			if a.pairing != nil && a.pairing.Code == code {
				a.pairing = nil
				a.pairCancel = nil
			}
			a.mu.Unlock()
			a.emitState()
			return
		case <-ticker.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
			if err != nil {
				continue
			}
			res, err := client.Do(req)
			if err != nil {
				continue
			}
			if res.StatusCode == http.StatusNotFound {
				res.Body.Close()
				a.mu.Lock()
				if a.pairing != nil && a.pairing.Code == code {
					a.pairing = nil
					a.pairCancel = nil
					a.syncError = "Pairing request expired or was denied."
				}
				a.mu.Unlock()
				a.log.Warn("[companion] pairing code %s expired or denied", code)
				a.emitState()
				return
			}
			var pollResp struct {
				Status string `json:"status"`
				Token  string `json:"token"`
				Device struct {
					Name string `json:"name"`
				} `json:"device"`
			}
			_ = json.NewDecoder(res.Body).Decode(&pollResp)
			res.Body.Close()

			if pollResp.Status == "approved" && pollResp.Token != "" {
				a.mu.Lock()
				if pollResp.Device.Name != "" {
					a.cfg.DeviceName = pollResp.Device.Name
				}
				a.setServerLocked(serverURL)
				a.token = pollResp.Token
				a.pairing = nil
				a.pairCancel = nil
				a.syncError = ""
				cfgCopy := a.cfg
				a.mu.Unlock()

				if err := saveConfig(cfgCopy, pollResp.Token); err != nil {
					a.log.Error("[companion] failed to save paired credentials: %v", err)
				}
				a.log.Info("[companion] paired successfully as %q", cfgCopy.DeviceName)
				a.startSync()
				a.emitState()
				go func() { _, _ = a.CheckForUpdate() }()
				return
			}
		}
	}
}

func (a *App) CancelPairing() {
	a.mu.Lock()
	cancel := a.pairCancel
	a.pairCancel = nil
	a.pairing = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.emitState()
}

func (a *App) OpenPairingURL() {
	a.mu.Lock()
	p := a.pairing
	a.mu.Unlock()
	if p != nil && p.URL != "" && a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, p.URL)
	}
}

func (a *App) Unpair() error {
	a.CancelPairing()
	a.stopSync()
	a.mu.Lock()
	a.token = ""
	a.connected = false
	a.syncError = ""
	cfgCopy := a.cfg
	a.mu.Unlock()
	if err := saveConfig(cfgCopy, ""); err != nil {
		return err
	}
	a.log.Info("[companion] unpaired from server")
	a.emitState()
	return nil
}

func (a *App) AddFolder() ([]string, error) {
	selected, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select manga folder",
	})
	if err != nil {
		return nil, err
	}
	selected = strings.TrimSpace(selected)
	if selected == "" {
		return a.GetState().Folders, nil
	}

	a.mu.Lock()
	next := append([]string(nil), a.cfg.Folders...)
	exists := false
	for _, f := range next {
		if strings.EqualFold(f, selected) {
			exists = true
			break
		}
	}
	if !exists {
		next = append(next, selected)
	}
	a.cfg.Folders = next
	cfgCopy := a.cfg
	tok := a.token
	if a.lib != nil {
		a.lib.SetFolders(next)
	}
	a.mu.Unlock()

	if err := saveConfig(cfgCopy, tok); err != nil {
		return next, err
	}
	a.log.Info("[companion] added folder %q", selected)
	a.restartSyncIfPaired()
	a.emitState()
	return next, nil
}

func (a *App) RemoveFolder(folder string) ([]string, error) {
	a.mu.Lock()
	next := make([]string, 0, len(a.cfg.Folders))
	for _, f := range a.cfg.Folders {
		if !strings.EqualFold(f, folder) {
			next = append(next, f)
		}
	}
	a.cfg.Folders = next
	cfgCopy := a.cfg
	tok := a.token
	if a.lib != nil {
		a.lib.SetFolders(next)
	}
	a.mu.Unlock()

	if err := saveConfig(cfgCopy, tok); err != nil {
		return next, err
	}
	a.log.Info("[companion] removed folder %q", folder)
	a.restartSyncIfPaired()
	a.emitState()
	return next, nil
}

func (a *App) RescanNow() {
	select {
	case a.rescanCh <- struct{}{}:
	default:
	}
}

func (a *App) SetAutoStart(enabled bool) error {
	if err := setAutoStart(enabled); err != nil {
		return err
	}
	a.log.Info("[companion] start with Windows set to %t", enabled)
	a.emitState()
	return nil
}

func (a *App) OpenWebLibrary() {
	a.mu.Lock()
	server := a.cfg.Server
	a.mu.Unlock()
	if server != "" && a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, strings.TrimRight(server, "/")+"/library")
	}
}

func (a *App) setServerLocked(server string) {
	if a.cfg.Server != server {
		a.updateCheck++
		a.updateAvailable = false
		a.cfg.Server = server
	}
}

func (a *App) CheckForUpdate() (bool, error) {
	_, info, err := a.refreshUpdate(false)
	return info != nil, err
}

func (a *App) refreshUpdate(installing bool) (string, *devicesync.CompanionUpdate, error) {
	a.mu.Lock()
	if a.updating && !installing {
		a.mu.Unlock()
		return "", nil, errors.New("update already in progress")
	}
	server := a.cfg.Server
	a.updateCheck++
	check := a.updateCheck
	a.mu.Unlock()
	info, available, err := checkRemoteUpdate(server)
	a.mu.Lock()
	if check != a.updateCheck {
		a.mu.Unlock()
		return server, nil, errors.New("update check superseded")
	}
	newlyAvailable := available && !a.updateAvailable
	a.updateAvailable = available
	a.mu.Unlock()
	if newlyAvailable {
		a.log.Info("[companion] update available from %s", server)
	}
	a.emitState()
	if !available {
		return server, nil, err
	}
	return server, info, nil
}

func (a *App) InstallUpdate() error {
	a.mu.Lock()
	if a.updating {
		a.mu.Unlock()
		return nil
	}
	a.updating = true
	a.mu.Unlock()
	a.emitState()

	server, info, err := a.refreshUpdate(true)
	if err != nil || info == nil {
		a.mu.Lock()
		a.updating = false
		a.mu.Unlock()
		a.emitState()
		if err != nil {
			return err
		}
		return errors.New("no newer companion build available")
	}

	a.log.Info("[companion] downloading update…")
	if err := applySelfUpdate(server, info); err != nil {
		a.mu.Lock()
		a.updating = false
		a.mu.Unlock()
		a.emitState()
		return err
	}
	a.QuitApp()
	return nil
}

func (a *App) restartSyncIfPaired() {
	a.mu.Lock()
	paired := a.token != "" && a.cfg.Server != ""
	a.mu.Unlock()
	if !paired {
		// Still run a local scan so chapter counts update immediately before pairing.
		go func() {
			a.mu.Lock()
			lib := a.lib
			a.mu.Unlock()
			if lib != nil {
				_ = lib.Scan(a.ctx)
				a.emitState()
			}
		}()
		return
	}
	a.stopSync()
	a.startSync()
}

func (a *App) stopSync() {
	a.mu.Lock()
	cancel := a.syncCancel
	done := a.syncDone
	a.syncCancel = nil
	a.syncDone = nil
	a.connected = false
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (a *App) startSync() {
	a.stopSync()

	a.mu.Lock()
	server := a.cfg.Server
	token := a.token
	folders := append([]string(nil), a.cfg.Folders...)
	lib := a.lib
	if server == "" || token == "" || lib == nil {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	done := make(chan struct{})
	a.syncCancel = cancel
	a.syncDone = done
	a.mu.Unlock()

	go func() {
		defer close(done)

		lib.SetFolders(folders)
		if err := lib.Scan(ctx); err != nil && ctx.Err() == nil {
			a.log.Warn("[companion] initial scan error: %v", err)
		}

		client := devicesync.NewClient(server, token, lib, a.log)
		client.OnStatus = func(connected bool, chapters int, errMsg string) {
			a.mu.Lock()
			a.connected = connected
			a.chapters = chapters
			a.syncError = errMsg
			a.mu.Unlock()
			a.emitState()
			if connected {
				go func() { _, _ = a.CheckForUpdate() }()
			}
		}
		lib.SetOnChange(client.NotifyCatalogChanged)

		watchCh := make(chan struct{}, 1)
		triggerWatch := func() {
			select {
			case watchCh <- struct{}{}:
			default:
			}
		}

		var wg sync.WaitGroup
		// Resilient folder watcher loop: automatically retries if a drive/path transiently disconnects.
		if len(folders) > 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ctx.Err() == nil {
					lanlibrary.WatchFolders(ctx, folders, triggerWatch)
					if ctx.Err() != nil {
						return
					}
					select {
					case <-ctx.Done():
						return
					case <-time.After(10 * time.Second):
					}
				}
			}()
		}

		// Debounced rescan worker (watch events + manual trigger + 60s safety poll).
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(60 * time.Second)
			defer ticker.Stop()
			var debounce *time.Timer
			var debounceC <-chan time.Time
			for {
				select {
				case <-ctx.Done():
					if debounce != nil {
						debounce.Stop()
					}
					return
				case <-watchCh:
					if debounce == nil {
						debounce = time.NewTimer(1500 * time.Millisecond)
						debounceC = debounce.C
					} else {
						debounce.Reset(1500 * time.Millisecond)
					}
				case <-debounceC:
					debounce = nil
					debounceC = nil
					_ = lib.Scan(ctx)
				case <-a.rescanCh:
					if debounce != nil {
						debounce.Stop()
						debounce = nil
						debounceC = nil
					}
					a.log.Info("[companion] rescanning folders…")
					_ = lib.Scan(ctx)
				case <-ticker.C:
					_ = lib.Scan(ctx)
				}
			}
		}()

		// Persistent WebSocket tunnel.
		client.Run(ctx)
		cancel()
		wg.Wait()
	}()
}
