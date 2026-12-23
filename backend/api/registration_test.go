package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistrationRejectsInvalidRequestsWithoutDatabase(t *testing.T) {
	cases := []struct {
		body   string
		status int
	}{
		{`{`, 400},
		{`{"name":"A","username":"abc","password":"12345678","role":"admin"}`, 400},
		{`{"name":"A","username":"abc","password":"12345678"} {}`, 400},
		{`{"name":"A","username":"x","password":"12345678"}`, 422},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		New(noDB{}).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(tc.body)))
		if w.Code != tc.status {
			t.Errorf("body %s: got %d want %d", tc.body, w.Code, tc.status)
		}
	}
}

func TestIdentityEndpointsRequireAuthentication(t *testing.T) {
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/users?username=abc"} {
		w := httptest.NewRecorder()
		New(noDB{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d", path, w.Code)
		}
	}
}
