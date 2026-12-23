// Command setup applies migrations and optionally installs development seed data.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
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
	_, err = tx.Exec(ctx, `INSERT INTO users(id,name,username,password_hash,role) VALUES ('seed-user','user1','user1',crypt($1,gen_salt('bf')),'user'),('seed-admin','admin1','admin1',crypt($1,gen_salt('bf')),'admin') ON CONFLICT DO NOTHING`, password)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO rooms(id,name,capacity) VALUES ('seed-room-1','Anggrek',8),('seed-room-2','Melati',12) ON CONFLICT DO NOTHING`)
	}
	if err == nil {
		err = seedParticipants(ctx, tx, password)
	}
	if err != nil {
		log.Fatal("seed failed: ", err)
	}
	if err = tx.Commit(ctx); err != nil {
		log.Fatal("seed commit failed")
	}
}

func seedParticipants(ctx context.Context, tx pgx.Tx, password string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(764320199)`); err != nil {
		return err
	}
	names := []string{"Participant One", "Participant Two", "Participant Three", "Participant Four", "Participant Five"}
	for i, name := range names {
		id := fmt.Sprintf("seed-participant-%d", i+1)
		username := fmt.Sprintf("participant%d", i+1)
		var ledgerID, userID, actualUsername, role *string
		err := tx.QueryRow(ctx, `SELECT l.user_id,u.id,u.username,u.role FROM participant_seed_ledger l LEFT JOIN users u ON u.id=l.user_id WHERE l.seed_id=$1`, id).Scan(&ledgerID, &userID, &actualUsername, &role)
		if err == nil {
			if ledgerID == nil || userID == nil || actualUsername == nil || role == nil || *ledgerID != id || *userID != id || *actualUsername != username || *role != "user" {
				return fmt.Errorf("seed %s: inconsistent ledger or user", id)
			}
			continue
		}
		if err != pgx.ErrNoRows {
			return fmt.Errorf("seed %s: ledger lookup failed", id)
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 OR username=$2) OR EXISTS(SELECT 1 FROM participant_seed_ledger WHERE user_id=$1)`, id, username).Scan(&exists); err != nil {
			return fmt.Errorf("seed %s: conflict check failed", id)
		}
		if exists {
			return fmt.Errorf("seed %s: id, username or ledger already used", id)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO users(id,name,username,password_hash,role) VALUES($1,$2,$3,crypt($4,gen_salt('bf')),'user')`, id, name, username, password); err != nil {
			return fmt.Errorf("seed %s: user insert conflict or failure", id)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO participant_seed_ledger(seed_id,user_id) VALUES($1,$1)`, id); err != nil {
			return fmt.Errorf("seed %s: ledger insert failed", id)
		}
	}
	return nil
}
