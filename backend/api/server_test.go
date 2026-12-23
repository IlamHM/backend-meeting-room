package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type noDB struct{}

func (noDB) QueryRow(context.Context, string, ...any) pgx.Row { panic("unexpected database access") }

func TestRoomRequiresAuthentication(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rooms/r1", nil)
	w := httptest.NewRecorder()
	New(noDB{}).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestRoomListRequiresAuthentication(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rooms", nil)
	w := httptest.NewRecorder()
	New(noDB{}).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestRoomCreationRequiresAuthentication(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/rooms", strings.NewReader(`{"name":"A","capacity":4}`))
	w := httptest.NewRecorder()
	New(noDB{}).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestRoomPatchRequiresAuthentication(t *testing.T) {
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/rooms/r1", strings.NewReader(`{"name":"A"}`))
	w := httptest.NewRecorder()
	New(noDB{}).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestLoginRejectsInvalidInput(t *testing.T) {
	for _, body := range []string{`{`, `{}`, `{"username":"user"}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		New(noDB{}).ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body %q: status = %d", body, w.Code)
		}
	}
}
