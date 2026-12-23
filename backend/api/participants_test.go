package api

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestIndividualWindowBoundaries(t *testing.T) {
	start := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	a := bookingAllocation{Start: start, End: start.Add(10 * time.Minute), Status: "booked"}
	for _, tc := range []struct {
		at   time.Time
		want bool
	}{{start.Add(-15*time.Minute - time.Nanosecond), false}, {start.Add(-15 * time.Minute), true}, {start.Add(10*time.Minute - time.Nanosecond), true}, {start.Add(10 * time.Minute), false}} {
		if got := individualWindow([]bookingAllocation{a}, tc.at); got != tc.want {
			t.Errorf("%v: got %v", tc.at, got)
		}
	}
	a.Status = "cancelled"
	if individualWindow([]bookingAllocation{a}, start) {
		t.Fatal("cancelled allocation accepted")
	}
	a.Status = "checked_in"
	a.End = start.Add(time.Hour)
	if individualWindow([]bookingAllocation{a}, start.Add(15*time.Minute)) {
		t.Fatal("deadline accepted")
	}
}

func TestParticipantRoutesRequireAuthentication(t *testing.T) {
	for _, tc := range []struct{ method, path string }{{"GET", "/api/v1/bookings/b/participants"}, {"POST", "/api/v1/bookings/b/participants"}, {"DELETE", "/api/v1/bookings/b/participants/u"}, {"PUT", "/api/v1/bookings/b/participants/me/response"}, {"POST", "/api/v1/bookings/b/participants/u/check-in"}} {
		w := httptest.NewRecorder()
		New(noDB{}).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 401 {
			t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
}
