//go:build !windows

package main

import "errors"

func installLANCompanion() (bool, error) { return false, nil }

func registerCurrentLANCompanion() error {
	return errors.New("the browser companion registration is available on Windows")
}

func isAutoStartEnabled() bool { return false }

func setAutoStart(bool) error {
	return errors.New("automatic startup is available on Windows")
}
