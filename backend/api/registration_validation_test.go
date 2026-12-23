package api

import (
	"strings"
	"testing"
)

func TestValidateRegistration(t *testing.T) {
	tests := []struct {
		name, username, password, want string
		valid                          bool
	}{
		{"  Nama 世界  ", "User.1", "password", "Nama 世界", true},
		{strings.Repeat("界", 100), "abc", strings.Repeat("x", 72), strings.Repeat("界", 100), true},
		{" ", "abc", "password", "", false},
		{strings.Repeat("界", 101), "abc", "password", "", false},
		{"A\nB", "abc", "password", "", false},
		{"Name", "ab", "password", "", false},
		{"Name", "abc ", "password", "", false},
		{"Name", "éabc", "password", "", false},
		{"Name", "abc", "short", "", false},
		{"Name", "abc", strings.Repeat("x", 73), "", false},
	}
	for _, tc := range tests {
		got, valid := validateRegistration(tc.name, tc.username, tc.password)
		if got != tc.want || valid != tc.valid {
			t.Errorf("validateRegistration(%q, %q): got %q, %v; want %q, %v", tc.name, tc.username, got, valid, tc.want, tc.valid)
		}
	}
}
