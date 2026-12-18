package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"ohara/src/internal/db"
	"ohara/src/internal/devicesync"
	"ohara/src/internal/lanlibrary"
	"ohara/src/internal/lansync"
	"ohara/src/internal/logger"
	"ohara/src/internal/router"
)

type shareFolders []string

func (folders *shareFolders) String() string {
	return strings.Join(*folders, ", ")
}

func (folders *shareFolders) Set(path string) error {
	if path == "" {
		return errors.New("folder cannot be empty")
	}
	*folders = append(*folders, path)
	return nil
}

func runLAN(args []string) error {
	return runDeviceCommand("ohara lan", args, false)
}

func runSync(args []string) error {
	return runDeviceCommand("ohara sync", args, true)
}

func runDeviceCommand(cmdName string, args []string, serverSyncDefault bool) error {
	flags := flag.NewFlagSet(cmdName, flag.ContinueOnError)
	var folders shareFolders
	setup := flags.Bool("setup", false, "open the local setup UI")
	flags.Var(&folders, "folder", "folder containing CBZs (repeat to share more folders)")
	address := flags.String("listen", "127.0.0.1:8787", "private or loopback IP and port to listen on (when LAN serving is enabled)")
	enableLANFlag := flags.Bool("lan", !serverSyncDefault, "also serve the library directly on a local LAN IP")
	state := flags.String("state", "lan-data", "directory for the local catalog and progress")
	server := flags.String("server", "", "base HTTPS URL of your Ohara server (host only, no path)")
	hostname := flags.String("hostname", "", "optional LAN DNS name pointing to the listener")
	cert := flags.String("cert", "", "optional TLS certificate for LAN access")
	key := flags.String("key", "", "TLS key paired with --cert")
	envFile := flags.String("env-file", "", "credentials file (defaults to .env in the working directory if present)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *setup {
		if flags.NFlag() != 1 || flags.NArg() != 0 {
			return errors.New("--setup uses the settings saved in the setup UI")
		}
		return runLANSetup(false, false)
	}
	if len(folders) == 0 || flags.NArg() != 0 {
		return fmt.Errorf("specify at least one --folder; see %s --help", cmdName)
	}
	optionalEnv := *envFile == ""
	if optionalEnv {
		*envFile = ".env"
	}
	credentials, err := loadLANCredentials(*envFile, optionalEnv)
	if err != nil {
		return err
	}
	token := credentials["OHARA_DEVICE_TOKEN"]
	if token == "" {
		token = credentials["OHARA_LAN_TOKEN"]
	}
	enableLAN := *enableLANFlag
	// If running `ohara lan --server ...` with OHARA_DEVICE_TOKEN and no LAN password,
	// default to pure server-sync mode unless --listen or --lan was explicitly requested.
	if !serverSyncDefault && *server != "" && credentials["OHARA_DEVICE_TOKEN"] != "" && credentials["OHARA_LAN_PASSWORD"] == "" {
		explicitLAN := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "listen" || f.Name == "lan" {
				explicitLAN = true
			}
		})
		if !explicitLAN {
			enableLAN = false
		}
	}
	ctx, cancel := interruptContext()
	defer cancel()
	return serveLAN(ctx, lanOptions{
		folders: folders, address: *address, state: *state, server: *server, hostname: *hostname,
		cert: *cert, key: *key, password: credentials["OHARA_LAN_PASSWORD"], token: token,
		enableLAN: enableLAN,
	}, nil)
}

type lanOptions struct {
	folders                          []string
	address, state, server, hostname string
	cert, key, password, token       string
	enableLAN                        bool
	onSyncStatus                     func(connected bool, chapters int, errMsg string)
	onScanProgress                   func(lanlibrary.ScanProgress)
	onLibrary                        func(*lanlibrary.Library)
	onRescan                         func(func())
}

func serveLAN(parent context.Context, options lanOptions, ready func(string)) error {
	if !options.enableLAN && options.server == "" {
		return errors.New("specify --server with OHARA_DEVICE_TOKEN to sync with your Ohara server, or enable --lan for local LAN access")
	}
	if options.enableLAN {
		host, port, err := net.SplitHostPort(options.address)
		if err != nil || !isLANIP(net.ParseIP(host)) {
			return errors.New("--listen must specify a private or loopback IP and port")
		}
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return errors.New("--listen must specify a numeric port")
		}
		if (options.cert == "") != (options.key == "") {
			return errors.New("--cert and --key must be supplied together")
		}
		if strings.ContainsAny(options.hostname, ":/?#@\\ \t\r\n") {
			return errors.New("--hostname must be a DNS name without a port")
		}
		if len(options.password) < 12 || len(options.password) > 72 {
			return errors.New("set OHARA_LAN_PASSWORD in .env or the environment to a separate LAN password (12–72 bytes)")
		}
	}
	remote, err := newSyncClient(options.server, options.token)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	log := logger.New(500)
	database, err := db.InitLAN(options.state)
	if err != nil {
		return err
	}
	defer database.Close()
	var localUser *db.User
	if options.enableLAN {
		localUser, err = setupReader(database, options.password)
		if err != nil {
			return err
		}
	}
	library, err := lanlibrary.New(database, log, options.folders)
	if err != nil {
		return err
	}
	defer library.Close()
	if options.onScanProgress != nil {
		library.SetOnScanProgress(options.onScanProgress)
	}
	if err := library.Scan(ctx); err != nil {
		return err
	}
	if options.onLibrary != nil {
		options.onLibrary(library)
		defer options.onLibrary(nil)
	}

	watchCh := make(chan struct{}, 1)
	manualCh := make(chan struct{}, 1)
	triggerWatch := func() {
		select {
		case watchCh <- struct{}{}:
		default:
		}
	}
	triggerManual := func() {
		select {
		case manualCh <- struct{}{}:
		default:
		}
	}
	if options.onRescan != nil {
		options.onRescan(triggerManual)
		defer options.onRescan(nil)
	}

	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		runRescanWorker(ctx, log, library.Scan, watchCh, manualCh, 30*time.Second)
	}()
	go func() {
		defer workers.Done()
		lanlibrary.WatchFolders(ctx, options.folders, triggerWatch)
	}()

	if remote != nil {
		tunnel := devicesync.NewClient(remote.Server, remote.Token, library, log)
		tunnel.OnStatus = options.onSyncStatus
		library.SetOnChange(tunnel.NotifyCatalogChanged)
		workers.Add(1)
		go func() {
			defer workers.Done()
			tunnel.Run(ctx)
		}()

		if options.enableLAN && localUser != nil {
			remote.OpenLANArchive = library.Open
			defer remote.HTTP.CloseIdleConnections()
			workers.Add(1)
			go func() {
				defer workers.Done()
				runLANWorker(ctx, log, "sync", 15*time.Second, func(ctx context.Context) error {
					return remote.Sync(ctx, database, localUser.ID)
				}, true)
			}()
		}
	}
	defer func() {
		cancel()
		workers.Wait()
	}()

	if !options.enableLAN {
		log.Info("[device-sync] serving %d chapters via %s", len(library.Catalog()), remote.Server)
		if ready != nil {
			ready("")
		}
		<-ctx.Done()
		return nil
	}

	listener, err := net.Listen("tcp", options.address)
	if err != nil {
		return err
	}
	defer listener.Close()

	host, port, _ := net.SplitHostPort(listener.Addr().String())
	listenerHost := net.JoinHostPort(host, port)
	scheme := "http"
	if options.cert != "" {
		scheme = "https"
	}
	alias := ""
	if options.hostname != "" {
		alias = net.JoinHostPort(options.hostname, port)
	}
	httpServer := &http.Server{
		Handler:           lanRequestsOnly(router.SetupLANRoutes(database, log, library), scheme, listenerHost, alias),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	shutdown := make(chan struct{})
	go func() {
		defer close(shutdown)
		<-ctx.Done()
		timeout, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := httpServer.Shutdown(timeout); err != nil {
			httpServer.Close()
		}
	}()
	readerURL := scheme + "://" + listenerHost
	log.Info("[lan] open %s and sign in as reader", readerURL)
	if ready != nil {
		ready(readerURL)
	}
	if alias != "" {
		log.Info("[lan] DNS alias %s://%s", scheme, alias)
	}
	if options.cert == "" {
		err = httpServer.Serve(listener)
	} else {
		err = httpServer.ServeTLS(listener, options.cert, options.key)
	}
	cancel()
	<-shutdown
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func newSyncClient(server, token string) (*lansync.Client, error) {
	if server == "" && token == "" {
		return nil, nil
	}
	origin, err := url.Parse(server)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || origin.ForceQuery {
		return nil, errors.New("--server must be the base HTTPS URL of your Ohara server (host only, no path)")
	}
	if decoded, err := hex.DecodeString(token); err != nil || len(decoded) != 32 || token != strings.ToLower(token) {
		return nil, errors.New("set OHARA_DEVICE_TOKEN (or legacy OHARA_LAN_TOKEN) to a valid sync token from Ohara Settings")
	}
	return &lansync.Client{
		Server: "https://" + strings.ToLower(origin.Host),
		Token:  token,
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func setupReader(database *db.DB, password string) (*db.User, error) {
	reader, err := database.GetUserByUsername("reader")
	if err == nil && bcrypt.CompareHashAndPassword([]byte(reader.PasswordHash), []byte(password)) == nil {
		return reader, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	if reader == nil {
		_, err = database.Exec(`INSERT INTO user (username, password_hash, role, is_approved)
			VALUES ('reader', ?, 'user', 1) ON CONFLICT(username) DO NOTHING`, string(hash))
	} else {
		err = database.UpdateUserPassword(reader.ID, string(hash))
	}
	if err != nil {
		return nil, err
	}
	return database.GetUserByUsername("reader")
}

func isLANIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

func lanRequestsOnly(next http.Handler, scheme, listenerHost, alias string) http.Handler {
	hostPort := func(host string) string {
		if host == "" {
			return ""
		}
		if _, _, err := net.SplitHostPort(host); err == nil {
			return host
		}
		port := "80"
		if scheme == "https" {
			port = "443"
		}
		return net.JoinHostPort(strings.Trim(host, "[]"), port)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		host := hostPort(r.Host)
		okHost := strings.EqualFold(host, listenerHost) || (alias != "" && strings.EqualFold(host, alias))
		if origin := r.Header.Get("Origin"); origin != "" && !strings.EqualFold(origin, scheme+"://"+r.Host) {
			okHost = false
		}
		if err != nil || !isLANIP(net.ParseIP(peer)) || !okHost {
			http.Error(w, "LAN library is available only at its configured LAN address", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func runLANWorker(ctx context.Context, log *logger.Logger, name string, interval time.Duration, run func(context.Context) error, immediate bool) {
	do := func() {
		if err := run(ctx); err != nil && ctx.Err() == nil {
			log.Warn("[lan] %s failed: %v", name, err)
		}
	}
	if immediate {
		do()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			do()
		}
	}
}

// runRescanWorker serializes all folder scans (OS watcher events with debounce,
// manual rescan triggers, and a periodic fallback ticker).
func runRescanWorker(
	ctx context.Context,
	log *logger.Logger,
	scan func(context.Context) error,
	watchCh <-chan struct{},
	manualCh <-chan struct{},
	interval time.Duration,
) {
	do := func() {
		if err := scan(ctx); err != nil && ctx.Err() == nil {
			log.Warn("[lan] rescan failed: %v", err)
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var debounce *time.Timer
	var debounceC <-chan time.Time
	stopDebounce := func() {
		if debounce != nil {
			debounce.Stop()
			debounce = nil
			debounceC = nil
		}
	}
	defer stopDebounce()

	for {
		select {
		case <-ctx.Done():
			return
		case <-watchCh:
			if debounce == nil {
				debounce = time.NewTimer(1500 * time.Millisecond)
				debounceC = debounce.C
			} else {
				debounce.Reset(1500 * time.Millisecond)
			}
		case <-debounceC:
			stopDebounce()
			do()
		case <-manualCh:
			stopDebounce()
			do()
		case <-ticker.C:
			do()
		}
	}
}
