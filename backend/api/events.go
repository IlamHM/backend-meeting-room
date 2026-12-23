package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type notificationExecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// UNION deduplicates overlapping owner, admin, and active invitee roles per allocation event.
func notifyAllocation(ctx context.Context, tx notificationExecutor, kind, bookingID, allocationID, ownerID string, admins bool) error {
	_, err := tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id,allocation_id)
		SELECT gen_random_uuid()::text, recipient, $1, $2, $3 FROM (
			SELECT $4::text AS recipient
			UNION SELECT id FROM users WHERE $5::boolean AND role='admin'
			UNION SELECT user_id FROM booking_participants WHERE booking_id=$2 AND deleted_at IS NULL
		) recipients`, kind, bookingID, allocationID, ownerID, admins)
	return err
}

func eventPage(c *gin.Context) (int, string, bool) {
	limit := 20
	if s := c.Query("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			fail(c, 400, "INVALID_REQUEST", "Invalid limit")
			return 0, "", false
		}
		limit = n
	}
	cursor := ""
	if s := c.Query("cursor"); s != "" {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil || len(b) == 0 {
			fail(c, 400, "INVALID_REQUEST", "Invalid cursor")
			return 0, "", false
		}
		cursor = string(b)
	}
	return limit, cursor, true
}

type notification struct {
	ID           string     `json:"id"`
	Type         string     `json:"type"`
	BookingID    string     `json:"booking_id"`
	AllocationID *string    `json:"allocation_id"`
	CreatedAt    time.Time  `json:"created_at"`
	ReadAt       *time.Time `json:"read_at"`
}

func listNotifications(c *gin.Context, db DB) {
	user, _, ok := identity(c, db)
	if !ok {
		return
	}
	limit, cursor, ok := eventPage(c)
	if !ok {
		return
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	if _, err := tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY`); err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var unread int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE recipient_id=$1 AND read_at IS NULL`, user).Scan(&unread); err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	rows, err := tx.Query(ctx, `SELECT id,type,booking_id,allocation_id,created_at,read_at FROM notifications WHERE recipient_id=$1 AND id>$2 ORDER BY id LIMIT $3`, user, cursor, limit+1)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	defer rows.Close()
	data := []notification{}
	for rows.Next() {
		var n notification
		if err = rows.Scan(&n.ID, &n.Type, &n.BookingID, &n.AllocationID, &n.CreatedAt, &n.ReadAt); err != nil {
			break
		}
		data = append(data, n)
	}
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var next any
	if len(data) > limit {
		data = data[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(data[len(data)-1].ID))
	}
	c.JSON(200, gin.H{"data": data, "meta": gin.H{"next_cursor": next, "unread_count": unread}})
}

func readNotification(c *gin.Context, db DB) {
	user, _, ok := identity(c, db)
	if !ok {
		return
	}
	var input struct {
		Read *bool `json:"read"`
	}
	if c.ShouldBindJSON(&input) != nil || input.Read == nil || !*input.Read {
		fail(c, 400, "INVALID_REQUEST", "Expected read true")
		return
	}
	var n notification
	err := db.QueryRow(c.Request.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,clock_timestamp()) WHERE id=$1 AND recipient_id=$2 RETURNING id,type,booking_id,allocation_id,created_at,read_at`, c.Param("id"), user).Scan(&n.ID, &n.Type, &n.BookingID, &n.AllocationID, &n.CreatedAt, &n.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Notification not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(200, gin.H{"data": n, "meta": gin.H{}})
}

type historyEntry struct {
	ID           string          `json:"id"`
	BookingID    string          `json:"booking_id"`
	AllocationID *string         `json:"allocation_id"`
	ActorID      *string         `json:"actor_id"`
	Action       string          `json:"action"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
}

func bookingHistory(c *gin.Context, db DB) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	limit, cursor, ok := eventPage(c)
	if !ok {
		return
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	// History remains accessible for soft-deleted bookings.
	var owner string
	err := tx.QueryRow(c.Request.Context(), `SELECT owner_id FROM bookings WHERE id=$1`, c.Param("id")).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Booking not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if owner != user && role != "admin" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	rows, err := tx.Query(c.Request.Context(), `SELECT id,booking_id,allocation_id,actor_id,action,occurred_at,before_state,after_state FROM booking_history WHERE booking_id=$1 AND id>$2 ORDER BY id LIMIT $3`, c.Param("id"), cursor, limit+1)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	defer rows.Close()
	data := []historyEntry{}
	for rows.Next() {
		var h historyEntry
		if err = rows.Scan(&h.ID, &h.BookingID, &h.AllocationID, &h.ActorID, &h.Action, &h.OccurredAt, &h.Before, &h.After); err != nil {
			break
		}
		data = append(data, h)
	}
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var next any
	if len(data) > limit {
		data = data[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(data[len(data)-1].ID))
	}
	c.JSON(200, gin.H{"data": data, "meta": gin.H{"next_cursor": next}})
}
