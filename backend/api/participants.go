package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type participant struct {
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	Username    string     `json:"username"`
	Response    string     `json:"response"`
	CheckedInAt *time.Time `json:"checked_in_at"`
	CheckedInBy *string    `json:"checked_in_by"`
}

func scanParticipant(row pgx.Row) (participant, error) {
	var p participant
	err := row.Scan(&p.UserID, &p.Name, &p.Username, &p.Response, &p.CheckedInAt, &p.CheckedInBy)
	return p, err
}

func individualWindow(allocations []bookingAllocation, now time.Time) bool {
	for _, a := range allocations {
		if (a.Status == "booked" || a.Status == "checked_in") && !now.Before(a.Start.Add(-15*time.Minute)) && now.Before(a.Start.Add(15*time.Minute)) && now.Before(a.End) {
			return true
		}
	}
	return false
}

func participantBody(c *gin.Context, dst any) bool {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(&struct{}{}) != io.EOF {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return false
	}
	return true
}

func participants(c *gin.Context, db DB, action string) {
	user, role, ok := identity(c, db)
	if !ok {
		return
	}
	var input struct {
		UserID   string `json:"user_id"`
		Response string `json:"response"`
	}
	if action == "invite" {
		var v struct {
			UserID string `json:"user_id"`
		}
		if !participantBody(c, &v) {
			return
		}
		input.UserID = v.UserID
		if input.UserID == "" {
			fail(c, 422, "VALIDATION_ERROR", "User required")
			return
		}
	}
	if action == "response" {
		var v struct {
			Response string `json:"response"`
		}
		if !participantBody(c, &v) {
			return
		}
		input.Response = v.Response
		if v.Response != "accepted" && v.Response != "declined" {
			fail(c, 422, "VALIDATION_ERROR", "Invalid response")
			return
		}
	}
	if action == "checkin" {
		var v struct{}
		if !participantBody(c, &v) {
			return
		}
	}
	limit, cursor := 0, ""
	if action == "list" {
		limit, cursor, ok = eventPage(c)
		if !ok {
			return
		}
	}
	tx, ok := startBookingTx(c, db)
	if !ok {
		return
	}
	defer tx.Rollback(context.Background())
	ctx := c.Request.Context()
	o, err := loadOccurrence(ctx, tx, c.Param("id"), action != "list")
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Booking not found")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	manager := o.OwnerID == user || role == "admin"
	if (action == "invite" || action == "remove") && !manager {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	target := c.Param("user_id")
	if action == "invite" {
		target = input.UserID
	}
	if action == "response" {
		target = user
	}
	if action == "checkin" && !manager && target != user {
		fail(c, 403, "FORBIDDEN", "Access denied")
		return
	}
	if action == "list" {
		if !manager {
			var invited bool
			if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM booking_participants WHERE booking_id=$1 AND user_id=$2 AND deleted_at IS NULL)`, o.ID, user).Scan(&invited) != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			if !invited {
				fail(c, 403, "FORBIDDEN", "Access denied")
				return
			}
		}
		rows, e := tx.Query(ctx, `SELECT u.id,u.name,u.username,p.response,p.checked_in_at,p.checked_in_by FROM booking_participants p JOIN users u ON u.id=p.user_id WHERE p.booking_id=$1 AND p.deleted_at IS NULL AND p.user_id>$2 ORDER BY p.user_id LIMIT $3`, o.ID, cursor, limit+1)
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		defer rows.Close()
		data := []participant{}
		for rows.Next() {
			p, e := scanParticipant(rows)
			if e != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			data = append(data, p)
		}
		if rows.Err() != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		var next any
		if len(data) > limit {
			data = data[:limit]
			next = base64.RawURLEncoding.EncodeToString([]byte(data[len(data)-1].UserID))
		}
		c.JSON(200, gin.H{"data": data, "meta": gin.H{"next_cursor": next}})
		return
	}
	if action == "invite" && target == o.OwnerID {
		fail(c, 422, "VALIDATION_ERROR", "Owner cannot be invited")
		return
	}
	p, err := scanParticipant(tx.QueryRow(ctx, `SELECT u.id,u.name,u.username,p.response,p.checked_in_at,p.checked_in_by FROM booking_participants p JOIN users u ON u.id=p.user_id WHERE p.booking_id=$1 AND p.user_id=$2 AND p.deleted_at IS NULL`, o.ID, target))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if action == "invite" {
		if err == nil {
			fail(c, 409, "INVALID_STATE", "Already invited")
			return
		}
		var exists bool
		if tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, target).Scan(&exists) != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		if !exists {
			fail(c, 404, "NOT_FOUND", "User not found")
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO booking_participants(id,booking_id,user_id) VALUES(gen_random_uuid()::text,$1,$2)`, o.ID, target)
		if err == nil {
			p, err = scanParticipant(tx.QueryRow(ctx, `SELECT u.id,u.name,u.username,p.response,p.checked_in_at,p.checked_in_by FROM booking_participants p JOIN users u ON u.id=p.user_id WHERE p.booking_id=$1 AND p.user_id=$2 AND p.deleted_at IS NULL`, o.ID, target))
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "NOT_FOUND", "Participant not found")
		return
	}
	before := p
	if action == "response" && p.Response == input.Response || action == "checkin" && p.CheckedInAt != nil {
		c.JSON(200, gin.H{"data": p, "meta": gin.H{}})
		return
	}
	if action == "checkin" {
		var now time.Time
		if tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now) != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		if !individualWindow(o.Allocations, now) {
			fail(c, 409, "INVALID_STATE", "Check-in unavailable")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE booking_participants SET checked_in_at=$3,checked_in_by=$4 WHERE booking_id=$1 AND user_id=$2 AND deleted_at IS NULL`, o.ID, target, now, user)
		p.CheckedInAt = &now
		p.CheckedInBy = &user
	}
	if action == "response" {
		_, err = tx.Exec(ctx, `UPDATE booking_participants SET response=$3 WHERE booking_id=$1 AND user_id=$2 AND deleted_at IS NULL`, o.ID, target, input.Response)
		p.Response = input.Response
	}
	if action == "remove" {
		_, err = tx.Exec(ctx, `UPDATE booking_participants SET deleted_at=clock_timestamp() WHERE booking_id=$1 AND user_id=$2 AND deleted_at IS NULL`, o.ID, target)
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var oldState any
	if action != "invite" {
		b, _ := json.Marshal(before)
		oldState = string(b)
	}
	var newState any
	if action != "remove" {
		b, _ := json.Marshal(p)
		newState = string(b)
	} else {
		b, _ := json.Marshal(map[string]any{"user_id": target, "removed": true})
		newState = string(b)
	}
	_, err = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,actor_id,action,before_state,after_state) VALUES(gen_random_uuid()::text,$1,$2,$3,$4::jsonb,$5::jsonb)`, o.ID, user, "participant_"+action, oldState, newState)
	if err == nil && (action == "invite" || action == "remove") {
		kind := "invitation"
		if action == "remove" {
			kind = "invitation_removed"
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id) VALUES(gen_random_uuid()::text,$1,$2,$3)`, target, kind, o.ID)
	}
	if err != nil || tx.Commit(ctx) != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if action == "remove" {
		c.JSON(200, gin.H{"data": gin.H{"user_id": target, "removed": true}, "meta": gin.H{}})
		return
	}
	status := 200
	if action == "invite" {
		status = 201
	}
	c.JSON(status, gin.H{"data": p, "meta": gin.H{}})
}
