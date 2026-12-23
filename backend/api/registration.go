package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type userProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

func register(c *gin.Context, db DB) {
	var input struct {
		Name     string `json:"name"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		fail(c, 400, "INVALID_REQUEST", "Invalid request")
		return
	}
	name, ok := validateRegistration(input.Name, input.Username, input.Password)
	if !ok {
		fail(c, 422, "VALIDATION_ERROR", "Invalid registration")
		return
	}
	id, err := newID()
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	var u userProfile
	err = db.QueryRow(c.Request.Context(), `INSERT INTO users(id,name,username,password_hash,role) VALUES($1,$2,$3,crypt($4,gen_salt('bf')),'user') RETURNING id,name,username,role`, id, name, input.Username, input.Password).Scan(&u.ID, &u.Name, &u.Username, &u.Role)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "users_username_key" {
		fail(c, 409, "USERNAME_TAKEN", "Username already used")
		return
	}
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": u, "meta": gin.H{}})
}

func currentUser(c *gin.Context, db DB) {
	id, _, ok := identity(c, db)
	if !ok {
		return
	}
	var u userProfile
	err := db.QueryRow(c.Request.Context(), `SELECT id,name,username,role FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Name, &u.Username, &u.Role)
	if err != nil {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(200, gin.H{"data": u, "meta": gin.H{}})
}

func lookupUser(c *gin.Context, db DB) {
	_, _, ok := identity(c, db)
	if !ok {
		return
	}
	username := c.Query("username")
	if username == "" {
		fail(c, 400, "INVALID_REQUEST", "Username required")
		return
	}
	var id, name, found string
	err := db.QueryRow(c.Request.Context(), `SELECT id,name,username FROM users WHERE username=$1`, username).Scan(&id, &name, &found)
	data := make([]gin.H, 0, 1)
	if err == nil {
		data = append(data, gin.H{"id": id, "name": name, "username": found})
	} else if err != pgx.ErrNoRows {
		fail(c, 500, "INTERNAL_ERROR", "Internal error")
		return
	}
	c.JSON(200, gin.H{"data": data, "meta": gin.H{"next_cursor": nil}})
}
