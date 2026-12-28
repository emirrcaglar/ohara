//go:build !windows

package main

type systemTray struct{}

func startSystemTray(onOpen, onLib, onRescan, onQuit func()) *systemTray { return &systemTray{} }
func (t *systemTray) SetTooltip(string)                                  {}
func (t *systemTray) Close()                                             {}
