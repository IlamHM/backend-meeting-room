// Package booking contains the core allocation state transitions.
package booking

import (
	"errors"
	"time"
)

type Status string

const (
	Booked    Status = "booked"
	CheckedIn Status = "checked_in"
	Cancelled Status = "cancelled"
	NoShow    Status = "no_show"
)

var ErrInvalidState = errors.New("invalid allocation state")
var ErrInvalidInterval = errors.New("invalid allocation interval")

type Allocation struct {
	Start  time.Time
	End    time.Time
	Status Status
}

// Overlaps uses half-open intervals; adjacent bookings do not overlap.
func Overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

// ValidateNew checks the server-time booking window.
func ValidateNew(start, end, now time.Time) error {
	if !start.Before(end) || !end.After(now) || !now.Before(start.Add(15*time.Minute)) {
		return ErrInvalidInterval
	}
	return nil
}

// Cancel validates the complete selection before changing any allocation.
// The return value indicates whether at least one state changed.
func Cancel(allocations []Allocation, now time.Time) ([]Allocation, bool, error) {
	result := append([]Allocation(nil), allocations...)
	changed := false
	for i := range result {
		a := &result[i]
		if a.Status == Cancelled {
			continue
		}
		if (a.Status != Booked && a.Status != CheckedIn) || !a.End.After(now) {
			return nil, false, ErrInvalidState
		}
		a.Status = Cancelled
		changed = true
	}
	return result, changed, nil
}

// CheckIn allows successful retries even after the deadline.
func CheckIn(a Allocation, now time.Time) (Allocation, error) {
	if a.Status == CheckedIn {
		return a, nil
	}

	deadline := a.Start.Add(15 * time.Minute)
	if a.End.Before(deadline) {
		deadline = a.End
	}
	if a.Status != Booked || now.Before(a.Start.Add(-15*time.Minute)) || !now.Before(deadline) {
		return a, ErrInvalidState
	}
	a.Status = CheckedIn
	return a, nil
}

// ReleaseNoShow releases booked allocations at or after their deadline.
// Persistence must serialize this transition with check-in for each allocation.
func ReleaseNoShow(a Allocation, now time.Time) (Allocation, bool) {
	deadline := a.Start.Add(15 * time.Minute)
	if a.End.Before(deadline) {
		deadline = a.End
	}
	if a.Status != Booked || now.Before(deadline) {
		return a, false
	}
	a.Status = NoShow
	return a, true
}

// Aggregate derives the occurrence status without treating elapsed time as a state.
func Aggregate(allocations []Allocation) string {
	if len(allocations) == 0 {
		return ""
	}
	allCancelled, allNoShow := true, true
	for _, a := range allocations {
		if a.Status == Booked || a.Status == CheckedIn {
			return "booked"
		}
		allCancelled = allCancelled && a.Status == Cancelled
		allNoShow = allNoShow && a.Status == NoShow
	}
	if allCancelled {
		return "cancelled"
	}
	if allNoShow {
		return "no_show"
	}
	return "closed_mixed"
}
