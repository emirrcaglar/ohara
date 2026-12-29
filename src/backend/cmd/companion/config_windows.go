//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"ohara/src/internal/devicesync"
)

const (
	autoStartRunKey         = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName      = "OharaCompanion"
	originTrailerSize       = 256
	originTrailerMagic      = "OHARA_ORIGIN_V1\x00"
	installedExecutableName = "ohara-companion.exe"
)

type CompanionConfig struct {
	Server         string   `json:"server"`
	DeviceName     string   `json:"deviceName"`
	EncryptedToken string   `json:"encryptedToken,omitempty"`
	Folders        []string `json:"folders"`
}

func companionDataDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "Ohara")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func loadConfig() (CompanionConfig, string, error) {
	var cfg CompanionConfig
	dir, err := companionDataDir()
	if err != nil {
		return cfg, "", err
	}
	path := filepath.Join(dir, "companion.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg.Server = readEmbeddedOrigin()
			if host, err := os.Hostname(); err == nil && host != "" {
				cfg.DeviceName = host
			} else {
				cfg.DeviceName = "My PC"
			}
			return cfg, "", nil
		}
		return cfg, "", err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, "", err
	}
	if cfg.Server == "" {
		cfg.Server = readEmbeddedOrigin()
	}
	if cfg.DeviceName == "" {
		if host, err := os.Hostname(); err == nil && host != "" {
			cfg.DeviceName = host
		} else {
			cfg.DeviceName = "My PC"
		}
	}
	var token string
	if cfg.EncryptedToken != "" {
		if plain, err := dpapiDecrypt(cfg.EncryptedToken); err == nil {
			token = plain
		}
	}
	return cfg, token, nil
}

func saveConfig(cfg CompanionConfig, token string) error {
	dir, err := companionDataDir()
	if err != nil {
		return err
	}
	if token != "" {
		enc, err := dpapiEncrypt(token)
		if err != nil {
			return fmt.Errorf("protect device token: %w", err)
		}
		cfg.EncryptedToken = enc
	} else {
		cfg.EncryptedToken = ""
	}
	tmp, err := os.CreateTemp(dir, ".companion-*.json")
	if err != nil {
		return err
	}
	encErr := json.NewEncoder(tmp).Encode(cfg)
	closeErr := tmp.Close()
	if encErr != nil || closeErr != nil {
		_ = os.Remove(tmp.Name())
		return errors.Join(encErr, closeErr)
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "companion.json"))
}

// DPAPI encryption keeps the device token bound to the current Windows user profile.
var (
	modCrypt32             = windows.NewLazySystemDLL("crypt32.dll")
	procCryptProtectData   = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = modCrypt32.NewProc("CryptUnprotectData")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func dpapiEncrypt(plaintext string) (string, error) {
	raw := []byte(plaintext)
	if len(raw) == 0 {
		return "", nil
	}
	in := dataBlob{cbData: uint32(len(raw)), pbData: &raw[0]}
	var out dataBlob
	r1, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r1 == 0 {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	buf := unsafe.Slice(out.pbData, out.cbData)
	return base64.StdEncoding.EncodeToString(buf), nil
}

func dpapiDecrypt(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 {
		return "", err
	}
	in := dataBlob{cbData: uint32(len(raw)), pbData: &raw[0]}
	var out dataBlob
	r1, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r1 == 0 {
		return "", callErr
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	buf := unsafe.Slice(out.pbData, out.cbData)
	return string(buf), nil
}

func readEmbeddedOrigin() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() < originTrailerSize {
		return ""
	}
	buf := make([]byte, originTrailerSize)
	if _, err := f.ReadAt(buf, info.Size()-originTrailerSize); err != nil {
		return ""
	}
	if !bytes.HasPrefix(buf, []byte(originTrailerMagic)) {
		return ""
	}
	rest := buf[len(originTrailerMagic):]
	if nul := bytes.IndexByte(rest, 0); nul >= 0 {
		rest = rest[:nul]
	}
	origin := strings.TrimRight(strings.TrimSpace(string(rest)), "/")
	if strings.HasPrefix(origin, "https://") || strings.HasPrefix(origin, "http://") {
		return origin
	}
	return ""
}

// currentBinarySHA256 computes the SHA-256 of the running executable excluding any appended origin trailer.
func currentBinarySHA256() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	limit := info.Size()
	if limit >= originTrailerSize {
		tail := make([]byte, originTrailerSize)
		if _, err := f.ReadAt(tail, limit-originTrailerSize); err == nil && bytes.HasPrefix(tail, []byte(originTrailerMagic)) {
			limit -= originTrailerSize
		}
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, limit)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// cleanupAndEnsureStableInstall removes any leftover .old executable from a previous self-update.
func cleanupPreviousBinary() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
}

// ensureInstalledCopy installs downloaded copies into %LocalAppData%\Ohara\ohara-companion.exe
// so auto-updates and Start with Windows use a single stable path.
func ensureInstalledCopy(args []string) (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, nil
	}
	// When running directly from a dev dist/ folder, keep running in-place.
	if strings.EqualFold(filepath.Base(filepath.Dir(exe)), "dist") {
		return false, nil
	}
	dir, err := companionDataDir()
	if err != nil {
		return false, nil
	}
	target := filepath.Join(dir, installedExecutableName)
	if strings.EqualFold(filepath.Clean(exe), filepath.Clean(target)) {
		return false, nil
	}

	// Preserve any embedded origin trailer into companion.json before copying cleanly.
	if origin := readEmbeddedOrigin(); origin != "" {
		cfg, token, err := loadConfig()
		if err == nil && cfg.Server == "" {
			cfg.Server = origin
			_ = saveConfig(cfg, token)
		}
	}

	src, err := os.Open(exe)
	if err != nil {
		return false, nil
	}
	defer src.Close()
	tmp := target + ".new"
	dst, err := os.Create(tmp)
	if err != nil {
		return false, nil
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		return false, nil
	}
	oldPath := target + ".old"
	_ = os.Remove(oldPath)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, oldPath); err != nil {
			// Another instance may be running; let SingleInstanceLock handle activation.
			_ = os.Remove(tmp)
			return false, nil
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Rename(oldPath, target)
		_ = os.Remove(tmp)
		return false, nil
	}
	if isAutoStartEnabled() {
		_ = setAutoStartExecutable(target, true)
	}
	if err := exec.Command(target, args...).Start(); err != nil {
		return false, err
	}
	return true, nil
}

func isAutoStartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartRunKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	val, _, err := key.GetStringValue(autoStartValueName)
	return err == nil && strings.TrimSpace(val) != ""
}

func setAutoStart(enabled bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return setAutoStartExecutable(exe, enabled)
}

func setAutoStartExecutable(exe string, enabled bool) error {
	if !enabled {
		key, err := registry.OpenKey(registry.CURRENT_USER, autoStartRunKey, registry.SET_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				return nil
			}
			return err
		}
		defer key.Close()
		err = key.DeleteValue(autoStartValueName)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, autoStartRunKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(autoStartValueName, `"`+exe+`" --minimized`)
}

func checkRemoteUpdate(serverURL string) (*devicesync.CompanionUpdate, bool, error) {
	serverURL = strings.TrimRight(strings.TrimSpace(serverURL), "/")
	if serverURL == "" {
		return nil, false, nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Get(serverURL + "/api/companion/latest")
	if err != nil {
		return nil, false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, false, nil
	}
	var info devicesync.CompanionUpdate
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&info); err != nil {
		return nil, false, err
	}
	current, _ := debug.ReadBuildInfo()
	digest, err := hex.DecodeString(info.SHA256)
	if err != nil || len(digest) != sha256.Size || info.DownloadURL == "" || !info.Build.NewerThan(devicesync.CompanionBuildInfo(current)) {
		return nil, false, nil
	}
	currentHash, err := currentBinarySHA256()
	if err != nil {
		return &info, false, err
	}
	return &info, !strings.EqualFold(currentHash, info.SHA256), nil
}

// applySelfUpdate downloads the verified binary, performs the Windows atomic rename-swap,
// spawns the new binary, and returns nil so the caller can exit cleanly.
func applySelfUpdate(serverURL string, info *devicesync.CompanionUpdate) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	serverURL = strings.TrimRight(strings.TrimSpace(serverURL), "/")
	downloadURL := info.DownloadURL
	if strings.HasPrefix(downloadURL, "/") {
		downloadURL = serverURL + downloadURL
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	res, err := client.Get(downloadURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download update failed: HTTP %d", res.StatusCode)
	}

	newPath := exe + ".new"
	out, err := os.Create(newPath)
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, sum), res.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(newPath)
		return errors.Join(copyErr, closeErr)
	}
	gotHash := hex.EncodeToString(sum.Sum(nil))
	if !strings.EqualFold(gotHash, info.SHA256) {
		_ = os.Remove(newPath)
		return fmt.Errorf("update checksum mismatch")
	}

	oldPath := exe + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exe, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("swap running binary: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Rename(oldPath, exe)
		_ = os.Remove(newPath)
		return fmt.Errorf("commit updated binary: %w", err)
	}
	return exec.Command(exe).Start()
}
