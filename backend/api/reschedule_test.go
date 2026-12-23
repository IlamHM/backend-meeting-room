package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSeriesDateBoundary(t *testing.T) {
	first := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		date  string
		valid bool
	}{
		{"2026-12-31T17:00:00Z", true}, {"2027-04-01T16:59:00Z", true},
		{"2027-04-01T17:00:00Z", false}, {"2026-12-31T16:59:00Z", false},
	} {
		v, _ := time.Parse(time.RFC3339, tc.date)
		if got := seriesDateValid(first, "Asia/Jakarta", v); got != tc.valid {
			t.Errorf("%s: got %v", tc.date, got)
		}
	}
}

func TestRescheduleEndpointsInput(t *testing.T) {
	for _, tc := range []struct {
		method, path, body string
		auth               bool
		want               int
	}{
		{"PATCH", "/api/v1/bookings/b1", `{}`, false, 401},
		{"GET", "/api/v1/rooms/recommendations", ``, false, 401},
		{"PATCH", "/api/v1/bookings/b1", `{}`, true, 400},
		{"PATCH", "/api/v1/bookings/b1", `{"allocations":[{"id":"a","room_id":"r"},{"id":"a","room_id":"r"}]}`, true, 400},
		{"GET", "/api/v1/rooms/recommendations", ``, true, 400},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.auth {
			req.Header.Set("Authorization", "Bearer test")
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		New(identityDB{}).ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}
