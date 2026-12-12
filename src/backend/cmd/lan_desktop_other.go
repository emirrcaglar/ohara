//go:build !windows

package main

import "errors"

func installLANCompanion() (bool, error) { return false, nil }

func registerCurrentLANCompanion() error {
	return errors.New("the browser companion registration is available on Windows")
}
