package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFailedCheckClearsUpdateBanner(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("invalid JSON"))
	}))
	defer server.Close()
	a := NewApp()
	a.cfg.Server = server.URL
	a.updateAvailable = true
	if available, err := a.CheckForUpdate(); err == nil || available || a.GetState().UpdateAvailable {
		t.Fatalf("failed check left stale update state: available=%v err=%v", available, err)
	}
}

func TestServerChangeInvalidatesUpdateCheck(t *testing.T) {
	a := NewApp()
	a.cfg.Server = "https://old.example"
	a.updateAvailable = true
	check := a.updateCheck
	a.setServerLocked("https://new.example")
	if a.updateAvailable || a.updateCheck == check {
		t.Fatal("retained update from previous server")
	}
}
