package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"meetingroom/backend/booking"
)

type bookingAllocation struct {
	ID     string         `json:"id"`
	RoomID string         `json:"room_id"`
	Start  time.Time      `json:"start"`
	End    time.Time      `json:"end"`
	Status booking.Status `json:"status"`
}
type bookingOccurrence struct {
	ID          string              `json:"id"`
	OwnerID     string              `json:"owner_id"`
	SeriesID    *string             `json:"series_id"`
	Status      string              `json:"status"`
	Allocations []bookingAllocation `json:"allocations"`
}

func identity(c *gin.Context, db DB) (string, string, bool) {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") || len(strings.TrimPrefix(h, "Bearer ")) == 0 {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return "", "", false
	}
	sum := sha256.Sum256([]byte(strings.TrimPrefix(h, "Bearer ")))
	var id, role string
	err := db.QueryRow(c.Request.Context(), `SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, sum[:]).Scan(&id, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return "", "", false
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return "", "", false
	}
	return id, role, true
}

func loadOccurrence(ctx context.Context, tx pgx.Tx, id string, lock bool) (bookingOccurrence, error) {
	var o bookingOccurrence
	q := `SELECT id,owner_id,series_id FROM bookings WHERE id=$1 AND deleted_at IS NULL`
	if lock {
		q += ` FOR UPDATE`
	}
	if err := tx.QueryRow(ctx, q, id).Scan(&o.ID, &o.OwnerID, &o.SeriesID); err != nil {
		return o, err
	}
	q = `SELECT id,room_id,starts_at,ends_at,status FROM booking_allocations WHERE booking_id=$1 ORDER BY id`
	if lock {
		q += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, q, id)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	o.Allocations = []bookingAllocation{}
	states := []booking.Allocation{}
	for rows.Next() {
		var a bookingAllocation
		if err = rows.Scan(&a.ID, &a.RoomID, &a.Start, &a.End, &a.Status); err != nil {
			return o, err
		}
		o.Allocations = append(o.Allocations, a)
		states = append(states, booking.Allocation{Start: a.Start, End: a.End, Status: a.Status})
	}
	if err = rows.Err(); err != nil {
		return o, err
	}
	o.Status = booking.Aggregate(states)
	return o, nil
}
func startBookingTx(c *gin.Context, db DB) (pgx.Tx, bool) {
	b, ok := db.(beginner)
	if !ok {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return nil, false
	}
	tx, err := b.Begin(c.Request.Context())
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return nil, false
	}
	return tx, true
}
func loadAuthorized(c *gin.Context, tx pgx.Tx, user, role string, lock bool) (bookingOccurrence, bool) {
	o, err := loadOccurrence(c.Request.Context(), tx, c.Param("id"), lock)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Booking not found")
		return o, false
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return o, false
	}
	if o.OwnerID != user && role != "admin" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return o, false
	}
	return o, true
}
func bookingDetail(c *gin.Context, db DB) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	o, err := loadOccurrence(c.Request.Context(), tx, c.Param("id"), false)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Booking not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if o.OwnerID != user && role != "admin" {
		var invited bool
		if err = tx.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM booking_participants WHERE booking_id=$1 AND user_id=$2 AND deleted_at IS NULL)`, o.ID, user).Scan(&invited); err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		if !invited {
			fail(c, 403, "FORBIDDEN", "Access denied")
			return
		}
	}
	c.JSON(200, gin.H{"data": o, "meta": gin.H{}})
}
func listBookings(c *gin.Context, db DB) {
	user, role, ok := identity(c, db)
	if !ok {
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
	cursor := ""
	if s := c.Query("cursor"); s != "" {
		b, e := base64.RawURLEncoding.DecodeString(s)
		if e != nil || len(b) == 0 {
			fail(c, 400, "INVALID_REQUEST", "Invalid cursor")
			return
		}
		cursor = string(b)
	}
	owner := user
	if role == "admin" {
		owner = c.Query("owner_id")
	} else if c.Query("owner_id") != "" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	rows, err := tx.Query(ctx, `SELECT b.id FROM bookings b WHERE b.deleted_at IS NULL AND (($4 AND ($1='' OR b.owner_id=$1)) OR (NOT $4 AND (b.owner_id=$1 OR EXISTS (SELECT 1 FROM booking_participants p WHERE p.booking_id=b.id AND p.user_id=$1 AND p.deleted_at IS NULL)))) AND b.id>$2 ORDER BY b.id LIMIT $3`, owner, cursor, limit+1, role == "admin")
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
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
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var next any
	if len(ids) > limit {
		ids = ids[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(ids[len(ids)-1]))
	}
	result := []bookingOccurrence{}
	for _, id := range ids {
		o, e := loadOccurrence(ctx, tx, id, false)
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		result = append(result, o)
	}
	c.JSON(200, gin.H{"data": result, "meta": gin.H{"next_cursor": next}})
}
func changeBooking(c *gin.Context, db DB, checkin bool) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	var input struct {
		All bool     `json:"all"`
		IDs []string `json:"allocation_ids"`
		ID  string   `json:"allocation_id"`
	}
	if c.ShouldBindJSON(&input) != nil {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	selected := map[string]bool{}
	if checkin {
		if input.ID == "" || input.All || len(input.IDs) > 0 {
			fail(c, 400, "INVALID_REQUEST", "Invalid allocation")
			return
		}
		selected[input.ID] = true
	} else {
		if input.ID != "" || input.All == (len(input.IDs) > 0) {
			fail(c, 400, "INVALID_REQUEST", "Select allocations or all")
			return
		}
		for _, id := range input.IDs {
			if id == "" || selected[id] {
				fail(c, 400, "INVALID_REQUEST", "Invalid allocations")
				return
			}
			selected[id] = true
		}
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	o, ok := loadAuthorized(c, tx, user, role, true)
	if !ok {
		return
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	type change struct{ before, after bookingAllocation }
	changes := []change{}
	found := 0
	for _, a := range o.Allocations {
		if !input.All && !selected[a.ID] {
			continue
		}
		found++
		state := booking.Allocation{Start: a.Start, End: a.End, Status: a.Status}
		var updated booking.Allocation
		var err error
		if checkin {
			updated, err = booking.CheckIn(state, now)
		} else {
			var items []booking.Allocation
			items, _, err = booking.Cancel([]booking.Allocation{state}, now)
			if err == nil {
				updated = items[0]
			}
		}
		if err != nil {
			fail(c, 409, "INVALID_STATE", "Invalid allocation state")
			return
		}
		if updated.Status != a.Status {
			after := a
			after.Status = updated.Status
			changes = append(changes, change{a, after})
		}
	}
	if (!input.All && found != len(selected)) || found == 0 {
		fail(c, 404, "NOT_FOUND", "Allocation not found")
		return
	}
	action := "cancelled"
	if checkin {
		action = "checked_in"
	}
	for _, ch := range changes {
		before, _ := json.Marshal(ch.before)
		after, _ := json.Marshal(ch.after)
		id, e := newID()
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		_, e = tx.Exec(ctx, `UPDATE booking_allocations SET status=$1 WHERE id=$2`, ch.after.Status, ch.after.ID)
		if e == nil {
			_, e = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,allocation_id,actor_id,action,before_state,after_state) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb)`, id, o.ID, ch.after.ID, user, action, string(before), string(after))
		}
		if e == nil && !checkin {
			e = notifyAllocation(ctx, tx, "cancel", o.ID, ch.after.ID, o.OwnerID, true)
		}
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	o, err := loadOccurrence(ctx, tx, o.ID, false)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(200, gin.H{"data": o, "meta": gin.H{}})
}
