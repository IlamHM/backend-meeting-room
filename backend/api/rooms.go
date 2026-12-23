package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type queryDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}
type roomCursor struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

func listRooms(c *gin.Context, db DB) {
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || len(strings.TrimPrefix(header, "Bearer ")) == 0 {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return
	}
	hash := sha256.Sum256([]byte(strings.TrimPrefix(header, "Bearer ")))
	var user string
	err := db.QueryRow(c.Request.Context(), `SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at > now()`, hash[:]).Scan(&user)
	if err == pgx.ErrNoRows {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	limit := 20
	if value := c.Query("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			fail(c, 400, "INVALID_REQUEST", "Invalid limit")
			return
		}
	}
	var cursor roomCursor
	if value := c.Query("cursor"); value != "" {
		b, e := base64.RawURLEncoding.DecodeString(value)
		if e != nil || json.Unmarshal(b, &cursor) != nil || cursor.ID == "" {
			fail(c, 400, "INVALID_REQUEST", "Invalid cursor")
			return
		}
	}
	var start, end *time.Time
	s, e := c.Query("start"), c.Query("end")
	if (s == "") != (e == "") {
		fail(c, 400, "INVALID_REQUEST", "Start and end are required together")
		return
	}
	if s != "" {
		a, ea := time.Parse(time.RFC3339, s)
		b, eb := time.Parse(time.RFC3339, e)
		if ea != nil || eb != nil {
			fail(c, 400, "INVALID_REQUEST", "Invalid interval")
			return
		}
		if !a.Before(b) {
			fail(c, 422, "VALIDATION_ERROR", "Invalid interval")
			return
		}
		start, end = &a, &b
	}
	q, ok := db.(queryDB)
	if !ok {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	rows, err := q.Query(c.Request.Context(), `SELECT r.id,r.name,r.capacity,r.inactive_start,r.inactive_end FROM rooms r WHERE ($1::text = '' OR (r.name,r.id)>($2,$1)) AND ($3::timestamptz IS NULL OR (NOT (r.inactive_start IS NOT NULL AND r.inactive_start < $4 AND (r.inactive_end IS NULL OR r.inactive_end > $3)) AND NOT EXISTS (SELECT 1 FROM booking_allocations a WHERE a.room_id=r.id AND a.status IN ('booked','checked_in') AND a.starts_at < $4 AND a.ends_at > $3))) ORDER BY r.name,r.id LIMIT $5`, cursor.ID, cursor.Name, start, end, limit+1)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	defer rows.Close()
	data := make([]gin.H, 0)
	var last roomCursor
	hasMore := false
	for rows.Next() {
		var id, name string
		var capacity int
		var inactiveStart, inactiveEnd *time.Time
		if err = rows.Scan(&id, &name, &capacity, &inactiveStart, &inactiveEnd); err != nil {
			break
		}
		if len(data) == limit {
			hasMore = true
			break
		}
		var inactive any
		if inactiveStart != nil {
			inactive = gin.H{"start": inactiveStart, "end": inactiveEnd}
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
	if hasMore {
		b, _ := json.Marshal(last)
		next = base64.RawURLEncoding.EncodeToString(b)
	}
	c.JSON(http.StatusOK, gin.H{"data": data, "meta": gin.H{"next_cursor": next}})
}
