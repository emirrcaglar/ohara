//go:build !windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type CompanionConfig struct {
	Server         string   `json:"server"`
	DeviceName     string   `json:"deviceName"`
	EncryptedToken string   `json:"encryptedToken,omitempty"`
	Folders        []string `json:"folders"`
}

type latestCompanionInfo struct {
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"downloadUrl"`
}

func companionDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "ohara")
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
	data, err := os.ReadFile(filepath.Join(dir, "companion.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if host, err := os.Hostname(); err == nil && host != "" {
				cfg.DeviceName = host
			} else {
				cfg.DeviceName = "My Computer"
			}
			return cfg, "", nil
		}
		return cfg, "", err
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg, strings.TrimSpace(cfg.EncryptedToken), nil
}

func saveConfig(cfg CompanionConfig, token string) error {
	dir, err := companionDataDir()
	if err != nil {
		return err
	}
	cfg.EncryptedToken = token
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "companion.json"), data, 0o600)
}

func cleanupPreviousBinary()                                        {}
func ensureInstalledCopy([]string) (bool, error)                    { return false, nil }
func isAutoStartEnabled() bool                                      { return false }
func setAutoStart(bool) error                                       { return nil }
func checkRemoteUpdate(string) (*latestCompanionInfo, bool, error)  { return nil, false, nil }
func applySelfUpdate(string, *latestCompanionInfo) error            { return errors.New("unsupported") }
