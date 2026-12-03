package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"worthbuying/internal/store"
	"worthbuying/internal/web"
)

func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "app.sqlite"
	}
	secure := false
	if value := os.Getenv("COOKIE_SECURE"); value != "" {
		var err error
		secure, err = strconv.ParseBool(value)
		if err != nil {
			log.Fatal("COOKIE_SECURE must be true or false")
		}
	}
	db, err := store.Open(context.Background(), path)
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           web.New(db, secure),
		ReadTimeout:       10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("http://%s (SQLite: %s)", server.Addr, path)
	err = server.ListenAndServe()
	db.Close()
	if err != nil {
		log.Fatal(err)
	}
}
