package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"meetingroom/backend/api"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatal("database connection failed")
	}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: api.New(db), ReadHeaderTimeout: 5 * time.Second}
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	go api.RunWorker(workerCtx, db)
	log.Fatal(server.ListenAndServe())
}
