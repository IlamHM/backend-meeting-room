package api

import (
	"net/http/httptest"
	"testing"
)

func TestEventEndpointsRequireAuthentication(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/bookings/b1/history"}, {"GET", "/api/v1/notifications"}, {"PATCH", "/api/v1/notifications/n1"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			New(noDB{}).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != 401 {
				t.Fatalf("status = %d", w.Code)
			}
		})
	}
}
