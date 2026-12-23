package api

import (
	"testing"
	"time"
)

func TestReminderDueWindow(t *testing.T) {
	start := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before window", start.Add(-15*time.Minute - time.Nanosecond), false},
		{"window opens", start.Add(-15 * time.Minute), true},
		{"before start", start.Add(-time.Nanosecond), true},
		{"at start", start, false},
		{"after start", start.Add(time.Minute), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := reminderDue(tc.now, start); got != tc.want {
				t.Errorf("reminderDue() = %v, want %v", got, tc.want)
			}
		})
	}
}
