package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"ohara/src/internal/covers"
	"ohara/src/internal/db"
	"ohara/src/internal/logger"
	"ohara/src/internal/router"
	"ohara/src/internal/server"
)

const dataDir = "app-data"

// A desktop build can opt into opening the LAN setup UI when double-clicked.
var defaultMode string

func interruptContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

func main() {
	if defaultMode == "lan-setup" {
		handled, err := handleDesktopLANCommand(os.Args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if handled {
			return
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "lan" {
		if err := runLAN(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "sync" {
		if err := runSync(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	log := logger.New(500)

	database, err := db.Init(dataDir)
	if err != nil {
		log.Error("[main] failed to init database err=%v", err)
		return
	}
	log.Info("[main] database initialized data_dir=%s", dataDir)
	if database.DefaultAdminCreated() {
		log.Info("[main] default admin account created username=admin password=admin; change this password immediately")
	}
	defer database.Close()

	if deployedAt := os.Getenv("OHARA_DEPLOYED_AT"); deployedAt != "" {
		parsedDeployedAt, err := time.Parse(time.RFC3339, deployedAt)
		if err != nil {
			log.Error("[main] invalid OHARA_DEPLOYED_AT value=%s err=%v", deployedAt, err)
		} else if err := database.RecordDeployment(parsedDeployedAt); err != nil {
			log.Error("[main] failed to record deployment deployed_at=%s err=%v", deployedAt, err)
		} else {
			log.Info("[main] deployment recorded deployed_at=%s", deployedAt)
		}
	}

	coverCache := covers.New(dataDir)
	ctx, cancel := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		coverCache.Run(ctx, database, log)
	}()
	defer func() {
		cancel()
		<-workerDone
	}()

	r := router.SetupRoutes(database, dataDir, log)

	if err := server.Start(r, log); err != nil {
		log.Error("Server crashed: %v", err)
	}
}
