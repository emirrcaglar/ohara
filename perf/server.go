// Built in a disposable copy of the backend module by run.py.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"ohara/src/internal/db"
	"ohara/src/internal/logger"
	"ohara/src/internal/media/manga"
	"ohara/src/internal/router"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	database, err := db.Init(".")
	check(err)
	defer database.Close()
	user, err := database.GetUserByUsername("admin")
	check(err)
	session, err := database.CreateSession(user.ID, time.Now().Add(time.Hour))
	check(err)
	for i := 1; i <= 2; i++ {
		name := fmt.Sprintf("Benchmark Ch%02d.cbz", i)
		_, metadata := manga.ParseFilename(name)
		a, err := manga.Open(name)
		check(err)
		id, err := database.InsertMangaWithMetadata(name, name, len(a.Pages), nil, "Benchmark", &metadata, manga.ParserVersion)
		check(err)
		if id != int64(i) {
			panic("unexpected fixture id")
		}
		a.Close()
	}
	routes := router.SetupRoutes(database, ".", logger.New(500))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	check(err)
	go http.Serve(listener, routes)
	enc := json.NewEncoder(os.Stdout)
	check(enc.Encode([]any{listener.Addr().(*net.TCPAddr).Port, session}))
	for {
		var mode string
		if _, err := fmt.Scanln(&mode); err != nil {
			return
		}
		check(database.UpsertPreference(user.ID, "reader.scrollReadingForManga", mode))
		check(enc.Encode(true))
	}
}
