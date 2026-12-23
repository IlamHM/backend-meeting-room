package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type DB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func New(db DB) http.Handler {
	r := gin.New()
	r.Use(gin.Recovery())
	r.POST("/api/v1/auth/register", func(c *gin.Context) { register(c, db) })
	r.GET("/api/v1/auth/me", func(c *gin.Context) { currentUser(c, db) })
	r.GET("/api/v1/users", func(c *gin.Context) { lookupUser(c, db) })
	r.GET("/api/v1/rooms", func(c *gin.Context) { listRooms(c, db) })
	r.POST("/api/v1/rooms", func(c *gin.Context) { createRoom(c, db) })
	r.PATCH("/api/v1/rooms/:id", func(c *gin.Context) { patchRoom(c, db) })
	r.GET("/api/v1/rooms/recommendations", func(c *gin.Context) { recommendRooms(c, db) })
	r.POST("/api/v1/bookings", func(c *gin.Context) { createBooking(c, db) })
	r.GET("/api/v1/bookings", func(c *gin.Context) { listBookings(c, db) })
	r.GET("/api/v1/bookings/:id", func(c *gin.Context) { bookingDetail(c, db) })
	r.PATCH("/api/v1/bookings/:id", func(c *gin.Context) { reschedule(c, db) })
	r.GET("/api/v1/bookings/:id/history", func(c *gin.Context) { bookingHistory(c, db) })
	r.GET("/api/v1/bookings/:id/participants", func(c *gin.Context) { participants(c, db, "list") })
	r.POST("/api/v1/bookings/:id/participants", func(c *gin.Context) { participants(c, db, "invite") })
	r.DELETE("/api/v1/bookings/:id/participants/:user_id", func(c *gin.Context) { participants(c, db, "remove") })
	r.PUT("/api/v1/bookings/:id/participants/me/response", func(c *gin.Context) { participants(c, db, "response") })
	r.POST("/api/v1/bookings/:id/participants/:user_id/check-in", func(c *gin.Context) { participants(c, db, "checkin") })
	r.GET("/api/v1/notifications", func(c *gin.Context) { listNotifications(c, db) })
	r.PATCH("/api/v1/notifications/:id", func(c *gin.Context) { readNotification(c, db) })
	r.POST("/api/v1/bookings/:id/cancel", func(c *gin.Context) { changeBooking(c, db, false) })
	r.POST("/api/v1/bookings/:id/check-in", func(c *gin.Context) { changeBooking(c, db, true) })
	r.POST("/api/v1/auth/login", func(c *gin.Context) {
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&input); err != nil || input.Username == "" || input.Password == "" {
			fail(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request")
			return
		}
		var userID string
		err := db.QueryRow(c.Request.Context(), `SELECT id FROM users WHERE username=$1 AND password_hash=crypt($2,password_hash)`, input.Username, input.Password).Scan(&userID)
		if err == pgx.ErrNoRows {
			fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Invalid credentials")
			return
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
			return
		}
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
			return
		}
		token := base64.RawURLEncoding.EncodeToString(raw[:])
		hash := sha256.Sum256([]byte(token))
		var saved string
		err = db.QueryRow(c.Request.Context(), `INSERT INTO sessions (token_hash,user_id,expires_at) VALUES ($1,$2,now()+interval '1 hour') RETURNING user_id`, hash[:], userID).Scan(&saved)
		if err != nil {
			fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"access_token": token, "token_type": "Bearer", "expires_in": 3600}, "meta": gin.H{}})
	})
	r.GET("/api/v1/rooms/:id", func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") || len(strings.TrimPrefix(header, "Bearer ")) == 0 {
			fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication required")
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")
		hash := sha256.Sum256([]byte(token))
		var userID string
		err := db.QueryRow(c.Request.Context(), "SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at > now()", hash[:]).Scan(&userID)
		if err == pgx.ErrNoRows {
			fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication required")
			return
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
			return
		}
		var room struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Capacity int    `json:"capacity"`
		}
		var start, end *time.Time
		err = db.QueryRow(c.Request.Context(), "SELECT id, name, capacity, inactive_start, inactive_end FROM rooms WHERE id=$1", c.Param("id")).Scan(&room.ID, &room.Name, &room.Capacity, &start, &end)
		if err == pgx.ErrNoRows {
			fail(c, http.StatusNotFound, "NOT_FOUND", "Room not found")
			return
		}
		if err != nil {
			fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal error")
			return
		}
		var inactive any
		if start != nil {
			inactive = gin.H{"start": start, "end": end}
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": room.ID, "name": room.Name, "capacity": room.Capacity, "inactive_period": inactive}, "meta": gin.H{}})
	})
	return r
}

func fail(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "details": gin.H{}}})
}
