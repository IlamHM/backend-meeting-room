package api

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// validateRegistration validates the wire values and returns the trimmed name.
func validateRegistration(name, username, password string) (string, bool) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 100 {
		return "", false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	if len(username) < 3 || len(username) > 32 {
		return "", false
	}
	for _, c := range username {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return "", false
		}
	}
	if !utf8.ValidString(password) || len(password) < 8 || len(password) > 72 {
		return "", false
	}
	return name, true
}
