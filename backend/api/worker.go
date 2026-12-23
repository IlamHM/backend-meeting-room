package api

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"meetingroom/backend/booking"
)

// RunWorker shares the API lifecycle; multiple instances serialize on booking rows.
func RunWorker(ctx context.Context, db *pgxpool.Pool) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		workerCycle(ctx, db)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func workerCycle(ctx context.Context, db *pgxpool.Pool) {
	started := time.Now()
	rows, err := db.Query(ctx, `SELECT DISTINCT b.id FROM bookings b JOIN booking_allocations a ON a.booking_id=b.id WHERE b.deleted_at IS NULL AND a.status='booked' AND a.starts_at <= clock_timestamp()+interval '15 minutes' ORDER BY b.id`)
	if err != nil {
		log.Printf("worker cycle error=select duration=%s", time.Since(started))
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		log.Printf("worker cycle error=scan duration=%s", time.Since(started))
		return
	}
	reminders, noShows, failures := 0, 0, 0
	var maxLag time.Duration
	for _, id := range ids {
		r, n, lag, e := processWorkerBooking(ctx, db, id)
		if e != nil {
			failures++
			continue
		}
		reminders += r
		noShows += n
		if lag > maxLag {
			maxLag = lag
		}
	}
	log.Printf("worker cycle bookings=%d reminders=%d no_shows=%d errors=%d max_lag=%s duration=%s", len(ids), reminders, noShows, failures, maxLag, time.Since(started))
}

func processWorkerBooking(ctx context.Context, db *pgxpool.Pool, id string) (int, int, time.Duration, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback(context.Background())
	o, err := loadOccurrence(ctx, tx, id, true)
	if err != nil {
		return 0, 0, 0, err
	}
	r, n := 0, 0
	var maxLag time.Duration
	for _, a := range o.Allocations {
		if a.Status != booking.Booked {
			continue
		}
		var now time.Time
		if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return 0, 0, 0, err
		}
		deadline := a.Start.Add(15 * time.Minute)
		if a.End.Before(deadline) {
			deadline = a.End
		}
		if !now.Before(deadline) {
			after := a
			after.Status = booking.Status("no_show")
			beforeJSON, _ := json.Marshal(a)
			afterJSON, _ := json.Marshal(after)
			_, err = tx.Exec(ctx, `UPDATE booking_allocations SET status='no_show' WHERE id=$1 AND status='booked'`, a.ID)
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,allocation_id,actor_id,action,before_state,after_state) VALUES(gen_random_uuid()::text,$1,$2,NULL,'no_show',$3::jsonb,$4::jsonb)`, o.ID, a.ID, string(beforeJSON), string(afterJSON))
			}
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id,allocation_id) SELECT gen_random_uuid()::text, recipient, 'no_show', $2, $3 FROM (SELECT $1::text AS recipient UNION SELECT user_id FROM booking_participants WHERE booking_id=$2 AND deleted_at IS NULL) recipients`, o.OwnerID, o.ID, a.ID)
			}
			if err != nil {
				return 0, 0, 0, err
			}
			n++
			if lag := now.Sub(deadline); lag > maxLag {
				maxLag = lag
			}
		} else if reminderDue(now, a.Start) {
			tag, err := tx.Exec(ctx, `UPDATE booking_allocations SET reminder_sent=true WHERE id=$1 AND NOT reminder_sent`, a.ID)
			if err != nil {
				return 0, 0, 0, err
			}
			if tag.RowsAffected() > 0 {
				if _, err = tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id,allocation_id) SELECT gen_random_uuid()::text, recipient, 'reminder', $2, $3 FROM (SELECT $1::text AS recipient UNION SELECT user_id FROM booking_participants WHERE booking_id=$2 AND deleted_at IS NULL) recipients`, o.OwnerID, o.ID, a.ID); err != nil {
					return 0, 0, 0, err
				}
				r++
				if lag := now.Sub(a.Start.Add(-15 * time.Minute)); lag > maxLag {
					maxLag = lag
				}
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, 0, 0, err
	}
	return r, n, maxLag, nil
}

func reminderDue(now, start time.Time) bool {
	return !now.Before(start.Add(-15*time.Minute)) && now.Before(start)
}
