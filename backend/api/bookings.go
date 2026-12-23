package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"meetingroom/backend/booking"
)

type beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}
type bookingInput struct {
	Allocations []struct {
		RoomID string    `json:"room_id"`
		Start  time.Time `json:"start"`
		End    time.Time `json:"end"`
	} `json:"allocations"`
	Recurrence *struct {
		Frequency string `json:"frequency"`
		Count     int    `json:"count"`
	} `json:"recurrence"`
}

func newID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

// localShift rejects nonexistent and ambiguous wall-clock times, including DST transitions.
func localShift(t time.Time, days int, loc *time.Location) (time.Time, bool) {
	t = t.In(loc)
	y, m, d := t.Date()
	h, min, s := t.Clock()
	date := time.Date(y, m, d+days, 12, 0, 0, 0, time.UTC)
	y, m, d = date.Date()
	wall := time.Date(y, m, d, h, min, s, t.Nanosecond(), time.UTC)
	offsets := map[int]bool{}
	for delta := -48; delta <= 48; delta++ {
		_, off := wall.Add(time.Duration(delta) * time.Hour).In(loc).Zone()
		offsets[off] = true
	}
	var result time.Time
	matches := 0
	for off := range offsets {
		candidate := wall.Add(-time.Duration(off) * time.Second)
		v := candidate.In(loc)
		yy, mm, dd := v.Date()
		hh, mi, ss := v.Clock()
		if yy == y && mm == m && dd == d && hh == h && mi == min && ss == s && v.Nanosecond() == t.Nanosecond() {
			result = candidate
			matches++
		}
	}
	return result, matches == 1
}

func createBooking(c *gin.Context, db DB) {
	receivedAt := time.Now()
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || len(strings.TrimPrefix(header, "Bearer ")) == 0 {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return
	}
	hash := sha256.Sum256([]byte(strings.TrimPrefix(header, "Bearer ")))
	var user string
	err := db.QueryRow(c.Request.Context(), `SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()`, hash[:]).Scan(&user)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 401, "UNAUTHENTICATED", "Authentication required")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if len(key) < 1 || len(key) > 128 {
		fail(c, 400, "INVALID_REQUEST", "Invalid idempotency key")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil || !json.Valid(raw) {
		fail(c, 400, "INVALID_REQUEST", "Invalid JSON")
		return
	}
	var input bookingInput
	if json.Unmarshal(raw, &input) != nil || len(input.Allocations) == 0 {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	b, ok := db.(beginner)
	if !ok {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	ctx := c.Request.Context()
	tx, err := b.Begin(ctx)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	defer tx.Rollback(context.Background())
	var locked bool
	err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`, user+"\x1f"+key).Scan(&locked)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if !locked {
		fail(c, 409, "IDEMPOTENCY_IN_PROGRESS", "Request in progress")
		return
	}
	var same bool
	var response []byte
	err = tx.QueryRow(ctx, `SELECT payload=$3::jsonb,response FROM booking_idempotency WHERE user_id=$1 AND key=$2 AND expires_at>clock_timestamp()`, user, key, string(raw)).Scan(&same, &response)
	if err == nil {
		if !same {
			fail(c, 409, "IDEMPOTENCY_KEY_REUSED", "Idempotency key reused")
			return
		}
		c.Data(201, "application/json; charset=utf-8", response)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	now := time.Now()
	count, step := 1, 0
	loc := time.UTC
	if input.Recurrence != nil {
		count = input.Recurrence.Count
		switch input.Recurrence.Frequency {
		case "daily":
			step = 1
		case "weekly":
			step = 7
		default:
			fail(c, 422, "VALIDATION_ERROR", "Invalid recurrence")
			return
		}
		if count < 1 || count > 90 || (count-1)*step > 90 {
			fail(c, 422, "VALIDATION_ERROR", "Invalid recurrence")
			return
		}
		if z, e := time.LoadLocation(os.Getenv("TZ")); e == nil && z.String() != "Local" {
			loc = z
		} else if time.Local.String() != "Local" {
			if z, e := time.LoadLocation(time.Local.String()); e == nil {
				loc = z
			}
		}
	}
	type alloc struct {
		ID     string    `json:"id"`
		RoomID string    `json:"room_id"`
		Start  time.Time `json:"start"`
		End    time.Time `json:"end"`
		Status string    `json:"status"`
	}
	type occurrence struct {
		ID          string  `json:"id"`
		OwnerID     string  `json:"owner_id"`
		SeriesID    *string `json:"series_id"`
		Status      string  `json:"status"`
		Allocations []alloc `json:"allocations"`
	}
	occurrences := make([]occurrence, 0, count)
	var series *string
	if input.Recurrence != nil {
		id, e := newID()
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		series = &id
		first := input.Allocations[0].Start.In(loc)
		last := first.AddDate(0, 0, (count-1)*step)
		_, err = tx.Exec(ctx, `INSERT INTO booking_series(id,timezone,frequency,first_date,last_date) VALUES($1,$2,$3,$4::date,$5::date)`, id, loc.String(), input.Recurrence.Frequency, first.Format("2006-01-02"), last.Format("2006-01-02"))
		if err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	// All room locks precede allocation writes and use the same order as rescheduling.
	roomIDs := make([]string, 0, len(input.Allocations))
	roomSeen := map[string]bool{}
	for _, a := range input.Allocations {
		if a.RoomID == "" {
			fail(c, 422, "VALIDATION_ERROR", "Invalid allocation")
			return
		}
		if !roomSeen[a.RoomID] {
			roomSeen[a.RoomID] = true
			roomIDs = append(roomIDs, a.RoomID)
		}
	}
	sort.Strings(roomIDs)
	for _, id := range roomIDs {
		var locked string
		err = tx.QueryRow(ctx, `SELECT id FROM rooms WHERE id=$1 FOR UPDATE`, id).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(c, 404, "NOT_FOUND", "Room not found")
			return
		}
		if err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
	}
	for i := 0; i < count; i++ {
		id, e := newID()
		if e != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO bookings(id,owner_id,series_id) VALUES($1,$2,$3)`, id, user, series)
		if err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		o := occurrence{ID: id, OwnerID: user, SeriesID: series, Status: "booked", Allocations: make([]alloc, 0, len(input.Allocations))}
		for _, a := range input.Allocations {
			start, end := a.Start, a.End
			if input.Recurrence != nil {
				var valid bool
				start, valid = localShift(start, i*step, loc)
				if !valid {
					fail(c, 422, "VALIDATION_ERROR", "Invalid local time")
					return
				}
				end, valid = localShift(end, i*step, loc)
				if !valid {
					fail(c, 422, "VALIDATION_ERROR", "Invalid local time")
					return
				}
			}
			if a.RoomID == "" || booking.ValidateNew(start, end, now) != nil {
				fail(c, 422, "VALIDATION_ERROR", "Invalid allocation")
				return
			}
			var inactiveStart, inactiveEnd *time.Time
			err = tx.QueryRow(ctx, `SELECT inactive_start,inactive_end FROM rooms WHERE id=$1 FOR UPDATE`, a.RoomID).Scan(&inactiveStart, &inactiveEnd)
			if errors.Is(err, pgx.ErrNoRows) {
				fail(c, 404, "NOT_FOUND", "Room not found")
				return
			}
			if err != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			if inactiveStart != nil && inactiveStart.Before(end) && (inactiveEnd == nil || inactiveEnd.After(start)) {
				fail(c, 409, "BOOKING_CONFLICT", "Room unavailable")
				return
			}
			aid, e := newID()
			if e != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			_, err = tx.Exec(ctx, `INSERT INTO booking_allocations(id,booking_id,room_id,starts_at,ends_at,status) VALUES($1,$2,$3,$4,$5,'booked')`, aid, id, a.RoomID, start, end)
			if err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23P01" {
					fail(c, 409, "BOOKING_CONFLICT", "Room unavailable")
				} else {
					fail(c, 500, "INTERNAL_ERROR", "Internal error")
				}
				return
			}
			item := alloc{aid, a.RoomID, start, end, "booked"}
			o.Allocations = append(o.Allocations, item)
			state, _ := json.Marshal(item)
			hid, e := newID()
			if e != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
			_, err = tx.Exec(ctx, `INSERT INTO booking_history(id,booking_id,allocation_id,actor_id,action,after_state) VALUES($1,$2,$3,$4,'booked',$5::jsonb)`, hid, id, aid, user, string(state))
			if err != nil {
				fail(c, 500, "INTERNAL_ERROR", "Internal error")
				return
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(id,recipient_id,type,booking_id) SELECT gen_random_uuid()::text,id,'booking',$1 FROM users WHERE id=$2 OR role='admin'`, id, user)
		if err != nil {
			fail(c, 500, "INTERNAL_ERROR", "Internal error")
			return
		}
		occurrences = append(occurrences, o)
	}
	response, err = json.Marshal(gin.H{"data": gin.H{"series_id": series, "occurrences": occurrences}, "meta": gin.H{}})
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO booking_idempotency(user_id,key,payload,response,expires_at) VALUES($1,$2,$3::jsonb,$4,$5) ON CONFLICT(user_id,key) DO UPDATE SET payload=excluded.payload,response=excluded.response,expires_at=excluded.expires_at`, user, key, string(raw), response, receivedAt.Add(24*time.Hour))
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.Data(201, "application/json; charset=utf-8", response)
}
