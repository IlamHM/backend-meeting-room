package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"meetingroom/backend/booking"
)

func seriesDateValid(first time.Time, zone string, start time.Time) bool {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return false
	}
	y, m, d := start.In(loc).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	y, m, d = first.Date()
	base := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return !day.Before(base) && !day.After(base.AddDate(0, 0, 90))
}

func reschedule(c *gin.Context, db DB) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	var input struct {
		Allocations []struct {
			ID     string    `json:"id"`
			RoomID string    `json:"room_id"`
			Start  time.Time `json:"start"`
			End    time.Time `json:"end"`
		} `json:"allocations"`
	}
	if c.ShouldBindJSON(&input) != nil || len(input.Allocations) == 0 {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	seen := map[string]bool{}
	for _, a := range input.Allocations {
		if a.ID == "" || a.RoomID == "" || seen[a.ID] {
			fail(c, 400, "INVALID_REQUEST", "Invalid allocations")
			return
		}
		seen[a.ID] = true
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	// Check authorization without taking allocation locks; room locks must come first.
	_, ok = loadAuthorized(c, tx, user, role, false)
	if !ok {
		return
	}
	rooms := map[string]bool{}
	for _, a := range input.Allocations {
		rooms[a.RoomID] = true
	}
	ids := make([]string, 0, len(rooms))
	for id := range rooms {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var start, end *time.Time
		err := tx.QueryRow(ctx, `SELECT inactive_start,inactive_end FROM rooms WHERE id=$1 FOR UPDATE`, id).Scan(&start, &end)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(c, 404, "NOT_FOUND", "Room not found")
			return
		}
		if err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		for _, a := range input.Allocations {
			if a.RoomID == id && start != nil && start.Before(a.End) && (end == nil || end.After(a.Start)) {
				fail(c, 409, "BOOKING_CONFLICT", "Room unavailable")
				return
			}
		}
	}
	o, ok := loadAuthorized(c, tx, user, role, true)
	if !ok {
		return
	}
	var now time.Time
	if tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now) != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	originals := map[string]bookingAllocation{}
	for _, a := range o.Allocations {
		originals[a.ID] = a
	}
	var first time.Time
	var zone string
	if o.SeriesID != nil {
		if tx.QueryRow(ctx, `SELECT first_date,timezone FROM booking_series WHERE id=$1`, *o.SeriesID).Scan(&first, &zone) != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	for _, a := range input.Allocations {
		old, exists := originals[a.ID]
		if !exists {
			fail(c, 404, "NOT_FOUND", "Allocation not found")
			return
		}
		if old.Status != booking.Booked || !old.End.After(now) {
			fail(c, 409, "INVALID_STATE", "Invalid allocation state")
			return
		}
		if booking.ValidateNew(a.Start, a.End, now) != nil || (o.SeriesID != nil && !seriesDateValid(first, zone, a.Start)) {
			fail(c, 422, "VALIDATION_ERROR", "Invalid allocation")
			return
		}
	}
	// Temporarily remove selected allocations from the exclusion constraint, allowing swaps.
	for _, a := range input.Allocations {
		if _, err := tx.Exec(ctx, `UPDATE booking_allocations SET status='cancelled' WHERE id=$1`, a.ID); err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	for _, a := range input.Allocations {
		_, err := tx.Exec(ctx, `UPDATE booking_allocations SET reminder_sent=CASE WHEN (room_id,starts_at,ends_at) IS DISTINCT FROM ($1,$2,$3) THEN false ELSE reminder_sent END, room_id=$1,starts_at=$2,ends_at=$3,status='booked' WHERE id=$4`, a.RoomID, a.Start, a.End, a.ID)
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23P01" {
				fail(c, 409, "BOOKING_CONFLICT", "Room unavailable")
			} else {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
			}
			return
		}
		after := bookingAllocation{ID: a.ID, RoomID: a.RoomID, Start: a.Start, End: a.End, Status: booking.Booked}
		beforeJSON, _ := json.Marshal(originals[a.ID])
		afterJSON, _ := json.Marshal(after)
		id, e := newID()
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		if _, err = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,allocation_id,actor_id,action,before_state,after_state) VALUES($1,$2,$3,$4,'rescheduled',$5::jsonb,$6::jsonb)`, id, o.ID, a.ID, user, string(beforeJSON), string(afterJSON)); err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id) SELECT gen_random_uuid()::text,id,'reschedule',$1 FROM users WHERE id=$2 OR role='admin'`, o.ID, o.OwnerID); err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	o, err := loadOccurrence(ctx, tx, o.ID, false)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if tx.Commit(ctx) != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(200, gin.H{"data": o, "meta": gin.H{}})
}

func recommendRooms(c *gin.Context, db DB) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	bid, aid := c.Query("booking_id"), c.Query("allocation_id")
	start, e1 := time.Parse(time.RFC3339, c.Query("start"))
	end, e2 := time.Parse(time.RFC3339, c.Query("end"))
	if bid == "" || aid == "" || e1 != nil || e2 != nil {
		fail(c, 400, "INVALID_REQUEST", "Invalid query")
		return
	}
	if !start.Before(end) {
		fail(c, 422, "VALIDATION_ERROR", "Invalid interval")
		return
	}
	limit := 20
	if s := c.Query("limit"); s != "" {
		n, e := strconv.Atoi(s)
		if e != nil || n < 1 || n > 100 {
			fail(c, 400, "INVALID_REQUEST", "Invalid limit")
			return
		}
		limit = n
	}
	var cursor roomCursor
	if s := c.Query("cursor"); s != "" {
		b, e := base64.RawURLEncoding.DecodeString(s)
		if e != nil || json.Unmarshal(b, &cursor) != nil || cursor.ID == "" {
			fail(c, 400, "INVALID_REQUEST", "Invalid cursor")
			return
		}
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	o, err := loadOccurrence(ctx, tx, bid, false)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Booking not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if o.OwnerID != user && role != "admin" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	found := false
	for _, a := range o.Allocations {
		if a.ID == aid {
			found = true
			if a.Status != booking.Booked || !a.End.After(time.Now()) {
				fail(c, 409, "INVALID_STATE", "Invalid allocation state")
				return
			}
		}
	}
	if !found {
		fail(c, 404, "NOT_FOUND", "Allocation not found")
		return
	}
	rows, err := tx.Query(ctx, `SELECT r.id,r.name,r.capacity,r.inactive_start,r.inactive_end FROM rooms r WHERE ($1::text='' OR (r.name,r.id)>($2,$1)) AND NOT (r.inactive_start IS NOT NULL AND r.inactive_start<$4 AND (r.inactive_end IS NULL OR r.inactive_end>$3)) AND NOT EXISTS (SELECT 1 FROM booking_allocations a WHERE a.room_id=r.id AND a.id<>$5 AND a.status IN ('booked','checked_in') AND a.starts_at<$4 AND a.ends_at>$3) ORDER BY r.name,r.id LIMIT $6`, cursor.ID, cursor.Name, start, end, aid, limit+1)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	defer rows.Close()
	data := []gin.H{}
	var last roomCursor
	more := false
	for rows.Next() {
		var id, name string
		var capacity int
		var s, e *time.Time
		if err = rows.Scan(&id, &name, &capacity, &s, &e); err != nil {
			break
		}
		if len(data) == limit {
			more = true
			break
		}
		var inactive any
		if s != nil {
			inactive = gin.H{"start": s, "end": e}
		}
		data = append(data, gin.H{"id": id, "name": name, "capacity": capacity, "inactive_period": inactive})
		last = roomCursor{Name: name, ID: id}
	}
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var next any
	if more {
		b, _ := json.Marshal(last)
		next = base64.RawURLEncoding.EncodeToString(b)
	}
	c.JSON(200, gin.H{"data": data, "meta": gin.H{"next_cursor": next}})
}
