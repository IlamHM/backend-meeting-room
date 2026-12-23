package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func createRoom(c *gin.Context, db DB) {
	_, role, ok := identity(c, db)
	if !ok {
		return
	}
	if role != "admin" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	var input struct {
		Name     string `json:"name"`
		Capacity int    `json:"capacity"`
	}
	if c.ShouldBindJSON(&input) != nil {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	if strings.TrimSpace(input.Name) == "" || input.Capacity <= 0 {
		fail(c, 422, "VALIDATION_ERROR", "Invalid room")
		return
	}
	id, err := newID()
	if err == nil {
		err = db.QueryRow(c.Request.Context(), `INSERT INTO rooms(id,name,capacity) VALUES($1,$2,$3) RETURNING id`, id, input.Name, input.Capacity).Scan(&id)
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(201, gin.H{"data": gin.H{"id": id, "name": input.Name, "capacity": input.Capacity, "inactive_period": nil}, "meta": gin.H{}})
}

// patchRoom serializes changes with booking creation and rescheduling through the room row.
func patchRoom(c *gin.Context, db DB) {
	actor, role, ok := identity(c, db)
	if !ok {
		return
	}
	if role != "admin" {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	var fields map[string]json.RawMessage
	if c.ShouldBindJSON(&fields) != nil || len(fields) == 0 {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	var name *string
	var capacity *int
	var period struct {
		Start *time.Time `json:"start"`
		End   *time.Time `json:"end"`
	}
	periodPresent := false
	periodClear := false
	for key, raw := range fields {
		switch key {
		case "name":
			if json.Unmarshal(raw, &name) != nil || name == nil {
				fail(c, 400, "INVALID_REQUEST", "Invalid name")
				return
			}
			if strings.TrimSpace(*name) == "" {
				fail(c, 422, "VALIDATION_ERROR", "Invalid name")
				return
			}
		case "capacity":
			if json.Unmarshal(raw, &capacity) != nil || capacity == nil {
				fail(c, 400, "INVALID_REQUEST", "Invalid capacity")
				return
			}
			if *capacity <= 0 {
				fail(c, 422, "VALIDATION_ERROR", "Invalid capacity")
				return
			}
		case "inactive_period":
			periodPresent = true
			if string(raw) == "null" {
				periodClear = true
				continue
			}
			var parts map[string]json.RawMessage
			if json.Unmarshal(raw, &parts) != nil || parts == nil || len(parts) != 2 || parts["start"] == nil || parts["end"] == nil || json.Unmarshal(raw, &period) != nil || period.Start == nil {
				fail(c, 400, "INVALID_REQUEST", "Invalid inactive period")
				return
			}
		default:
			fail(c, 400, "INVALID_REQUEST", "Invalid request")
			return
		}
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	var id, currentName string
	var currentCapacity int
	var start, end *time.Time
	err := tx.QueryRow(ctx, `SELECT id,name,capacity,inactive_start,inactive_end FROM rooms WHERE id=$1 FOR UPDATE`, c.Param("id")).Scan(&id, &currentName, &currentCapacity, &start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Room not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if name != nil {
		currentName = *name
	}
	if capacity != nil {
		currentCapacity = *capacity
	}
	if periodPresent {
		start, end = nil, nil
		if !periodClear {
			var now time.Time
			if tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now) != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			effective := *period.Start
			var runningEnd *time.Time
			err = tx.QueryRow(ctx, `SELECT max(ends_at) FROM booking_allocations WHERE room_id=$1 AND status IN ('booked','checked_in') AND starts_at<=$2 AND ends_at>$2`, id, now).Scan(&runningEnd)
			if err != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			if runningEnd != nil && effective.Before(*runningEnd) {
				effective = *runningEnd
			}
			start, end = &effective, period.End
			if end != nil && !start.Before(*end) {
				fail(c, 422, "VALIDATION_ERROR", "Invalid inactive period")
				return
			}
			// Lock and recheck allocations after waiting for concurrent booking updates.
			rows, e := tx.Query(ctx, `SELECT a.id,a.booking_id,b.owner_id,a.room_id,a.starts_at,a.ends_at,a.status FROM booking_allocations a JOIN bookings b ON b.id=a.booking_id WHERE a.room_id=$1 AND b.deleted_at IS NULL AND a.status IN ('booked','checked_in') AND a.ends_at>$2 AND ($3::timestamptz IS NULL OR a.starts_at<$3 OR (a.starts_at >= $3 AND a.starts_at <= $3::timestamptz + interval '15 minutes')) ORDER BY a.id FOR UPDATE OF a`, id, start, end)
			if e != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			type affected struct {
				allocation       bookingAllocation
				bookingID, owner string
			}
			items := []affected{}
			for rows.Next() {
				var a affected
				if e = rows.Scan(&a.allocation.ID, &a.bookingID, &a.owner, &a.allocation.RoomID, &a.allocation.Start, &a.allocation.End, &a.allocation.Status); e != nil {
					break
				}
				items = append(items, a)
			}
			if e == nil {
				e = rows.Err()
			}
			rows.Close()
			if e != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			for _, item := range items {
				a := item.allocation
				if end == nil {
					before, _ := json.Marshal(a)
					a.Status = "cancelled"
					after, _ := json.Marshal(a)
					_, e = tx.Exec(ctx, `UPDATE booking_allocations SET status='cancelled' WHERE id=$1`, a.ID)
					if e == nil {
						_, e = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,allocation_id,actor_id,action,before_state,after_state) VALUES(gen_random_uuid()::text,$1,$2,$3,'cancelled_room_inactive',$4::jsonb,$5::jsonb)`, item.bookingID, a.ID, actor, string(before), string(after))
					}
				}
				if e == nil {
					_, e = tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id,allocation_id) SELECT gen_random_uuid()::text,id,$1,$2,$3 FROM users WHERE id=$4 OR ($1='cancel' AND role='admin')`, map[bool]string{true: "cancel", false: "room_inactive"}[end == nil], item.bookingID, a.ID, item.owner)
				}
				if e != nil {
					fail(c, 500, "INTERNAL_ERROR", "Internal error")
					return
				}
			}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE rooms SET name=$2,capacity=$3,inactive_start=$4,inactive_end=$5 WHERE id=$1`, id, currentName, currentCapacity, start, end)
	if err != nil || tx.Commit(ctx) != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var inactive any
	if start != nil {
		inactive = gin.H{"start": start, "end": end}
	}
	c.JSON(200, gin.H{"data": gin.H{"id": id, "name": currentName, "capacity": currentCapacity, "inactive_period": inactive}, "meta": gin.H{}})
}
