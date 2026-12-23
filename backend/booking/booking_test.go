package booking

import (
	"errors"
	"testing"
	"time"
)

func TestBoundaries(t *testing.T) {
	start := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	if Overlaps(start, end, end, end.Add(time.Hour)) {
		t.Fatal("adjacent intervals overlap")
	}
	if !Overlaps(start, end, end.Add(-time.Nanosecond), end.Add(time.Hour)) {
		t.Fatal("overlap missed")
	}
	if ValidateNew(start, end, start.Add(15*time.Minute)) == nil {
		t.Fatal("late booking accepted")
	}
	if ValidateNew(start, end, start.Add(15*time.Minute-time.Nanosecond)) != nil {
		t.Fatal("valid booking rejected")
	}
	if ValidateNew(start, end, end) == nil {
		t.Fatal("ended booking accepted")
	}
}

func TestCancelAtomicAndRetry(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	input := []Allocation{{End: now.Add(time.Hour), Status: Booked}, {End: now, Status: Booked}}
	_, changed, err := Cancel(input, now)
	if !errors.Is(err, ErrInvalidState) || changed || input[0].Status != Booked {
		t.Fatal("cancel must fail atomically")
	}
	result, changed, err := Cancel([]Allocation{{End: now, Status: Cancelled}}, now)
	if err != nil || changed || result[0].Status != Cancelled {
		t.Fatal("cancel retry must be a no-op")
	}
}

func TestCheckInDeadlineAndRetry(t *testing.T) {
	start := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	a := Allocation{Start: start, End: start.Add(10 * time.Minute), Status: Booked}
	if _, err := CheckIn(a, start.Add(-15*time.Minute-time.Nanosecond)); err == nil {
		t.Fatal("early check-in accepted")
	}
	checked, err := CheckIn(a, start.Add(-15*time.Minute))
	if err != nil || checked.Status != CheckedIn {
		t.Fatal("opening boundary rejected")
	}
	if _, err := CheckIn(a, a.End); err == nil {
		t.Fatal("deadline accepted")
	}
	if _, err := CheckIn(checked, a.End); err != nil {
		t.Fatal("successful retry rejected")
	}
}

func TestAggregate(t *testing.T) {
	for _, tc := range []struct {
		statuses []Allocation
		want     string
	}{
		{[]Allocation{{Status: Booked}, {Status: NoShow}}, "booked"},
		{[]Allocation{{Status: Cancelled}}, "cancelled"},
		{[]Allocation{{Status: NoShow}}, "no_show"},
		{[]Allocation{{Status: Cancelled}, {Status: NoShow}}, "closed_mixed"},
	} {
		if got := Aggregate(tc.statuses); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func TestReleaseNoShow(t *testing.T) {
	start := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, duration := range []time.Duration{10 * time.Minute, time.Hour} {
		a := Allocation{Start: start, End: start.Add(duration), Status: Booked}
		deadline := start.Add(15 * time.Minute)
		if a.End.Before(deadline) {
			deadline = a.End
		}
		if _, changed := ReleaseNoShow(a, deadline.Add(-time.Nanosecond)); changed {
			t.Fatal("released before deadline")
		}
		released, changed := ReleaseNoShow(a, deadline)
		if !changed || released.Status != NoShow {
			t.Fatal("not released at deadline")
		}
		if _, changed := ReleaseNoShow(released, deadline); changed {
			t.Fatal("retry changed released allocation")
		}
		a.Status = CheckedIn
		if _, changed := ReleaseNoShow(a, deadline); changed {
			t.Fatal("released checked-in allocation")
		}
	}
}
