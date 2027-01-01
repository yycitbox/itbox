package jobpass

import (
	"testing"
	"time"
)

func at(t *testing.T, zone, value string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	v, err := time.ParseInLocation("2006-01-02 15:04", value, loc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNextRunAfterMissedDaysIsInTheFuture(t *testing.T) {
	due, now := at(t, "UTC", "2027-01-01 17:00"), at(t, "UTC", "2027-01-04 09:00")
	got, ok := Next(due, now, "UTC", true)
	if want := at(t, "UTC", "2027-01-04 17:00"); !ok || !got.Equal(want) {
		t.Fatal(got, ok)
	}
}

func TestNextRunKeepsLocalTimeAcrossClockChange(t *testing.T) {
	const zone = "America/Edmonton"
	due := at(t, zone, "2027-03-13 17:00")
	got, ok := Next(due.UTC(), due.Add(time.Minute), zone, true)
	if want := at(t, zone, "2027-03-14 17:00"); !ok || !got.Equal(want) {
		t.Fatal(got, ok)
	}
}

func TestNextRunOneTimeHasNone(t *testing.T) {
	now := time.Now()
	if _, ok := Next(now, now, "UTC", false); ok {
		t.Fatal("a one-time job has no next run")
	}
}
