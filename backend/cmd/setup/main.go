// Command setup applies migrations and optionally installs development seed data.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"meetingroom/backend/migrations"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "migrate" && os.Args[1] != "seed") {
		log.Fatal("usage: setup migrate|seed")
	}
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("database configuration failed")
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db); err != nil {
		log.Fatal("migration failed: ", err)
	}
	if os.Args[1] == "migrate" {
		return
	}
	password := os.Getenv("SEED_PASSWORD")
	if len(password) < 12 {
		log.Fatal("SEED_PASSWORD must contain at least 12 characters")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		log.Fatal("seed failed")
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO users(id,username,password_hash,role) VALUES ('seed-user','user1',crypt($1,gen_salt('bf')),'user'),('seed-admin','admin1',crypt($1,gen_salt('bf')),'admin') ON CONFLICT DO NOTHING`, password)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO rooms(id,name,capacity) VALUES ('seed-room-1','Anggrek',8),('seed-room-2','Melati',12) ON CONFLICT DO NOTHING`)
	}
	if err != nil {
		log.Fatal("seed failed: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		log.Fatal("seed commit failed")
	}
}
