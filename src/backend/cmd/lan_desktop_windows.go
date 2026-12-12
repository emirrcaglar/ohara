package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func installLANCompanion() (bool, error) {
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	if filepath.Base(filepath.Dir(executable)) == "dist" {
		return false, registerLANCompanion(executable)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return false, err
	}
	dir := filepath.Join(cache, "Ohara")
	if strings.EqualFold(filepath.Dir(executable), dir) {
		return false, registerLANCompanion(executable)
	}
	installed, err := copyLANCompanion(executable, dir)
	if err != nil {
		return false, fmt.Errorf("install Ohara LAN companion: %w", err)
	}
	if err := registerLANCompanion(installed); err != nil {
		return false, err
	}
	return true, exec.Command(installed, lanSetupProtocol).Start()
}

func copyLANCompanion(source, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	input, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer input.Close()
	output, err := os.CreateTemp(dir, "ohara-lan-*.exe")
	if err != nil {
		return "", err
	}
	defer os.Remove(output.Name())
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, hash), input)
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return "", err
	}
	// Keep the application's installed path stable for a build without
	// replacing an executable that may still be running during an upgrade.
	name := "ohara-lan-" + hex.EncodeToString(hash.Sum(nil)[:8]) + ".exe"
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	return target, os.Rename(output.Name(), target)
}

func registerCurrentLANCompanion() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return registerLANCompanion(executable)
}

func registerLANCompanion(executable string) error {
	base, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\ohara-lan`, registry.WRITE)
	if err != nil {
		return err
	}
	defer base.Close()
	command, _, err := registry.CreateKey(base, `shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer command.Close()
	if err := command.SetStringValue("", `"`+executable+`" "%1"`); err != nil {
		return err
	}
	if err := base.SetStringValue("", "URL:Ohara LAN"); err != nil {
		return err
	}
	return base.SetStringValue("URL Protocol", "")
}
