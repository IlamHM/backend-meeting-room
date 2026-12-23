package api

import (
	"testing"
	"time"
)

func TestLocalShiftDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	tests := []struct {
		source string
		days   int
		valid  bool
	}{
		{"2027-03-13T07:30:00Z", 1, false},
		{"2027-11-06T05:30:00Z", 1, false},
		{"2027-03-13T08:30:00Z", 1, true},
	}
	for _, tt := range tests {
		source, _ := time.Parse(time.RFC3339, tt.source)
		_, valid := localShift(source, tt.days, loc)
		if valid != tt.valid {
			t.Errorf("%s: got %v", tt.source, valid)
		}
	}
}
