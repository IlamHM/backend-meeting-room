package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type identityDB struct{}
type identityRow struct{}

func (identityDB) QueryRow(context.Context, string, ...any) pgx.Row { return identityRow{} }
func (identityRow) Scan(dest ...any) error {
	*dest[0].(*string) = "user1"
	*dest[1].(*string) = "user"
	return nil
}

func TestBookingManagementRequiresAuthentication(t *testing.T) {
	for _, tc := range []struct{ method, path string }{{"GET", "/api/v1/bookings"}, {"GET", "/api/v1/bookings/b1"}, {"POST", "/api/v1/bookings/b1/cancel"}, {"POST", "/api/v1/bookings/b1/check-in"}} {
		w := httptest.NewRecorder()
		New(noDB{}).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 401 {
			t.Errorf("%s %s: got %d", tc.method, tc.path, w.Code)
		}
	}
}
func TestBookingManagementRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/v1/bookings?limit=101", "", 400}, {"GET", "/api/v1/bookings?cursor=!!!", "", 400}, {"GET", "/api/v1/bookings?owner_id=other", "", 403},
		{"POST", "/api/v1/bookings/b1/cancel", `{}`, 400}, {"POST", "/api/v1/bookings/b1/cancel", `{"all":true,"allocation_ids":["a"]}`, 400}, {"POST", "/api/v1/bookings/b1/cancel", `{"allocation_ids":["a","a"]}`, 400}, {"POST", "/api/v1/bookings/b1/check-in", `{}`, 400},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		New(identityDB{}).ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
}
