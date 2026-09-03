package service

import (
	"testing"
	"time"
)

func TestNextOccurrence(t *testing.T) {
	location, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 3, 9, 0, 0, 0, location)
	next := nextOccurrence(now, "09:30", location).In(location)
	if next.Day() != 3 || next.Hour() != 9 || next.Minute() != 30 {
		t.Fatalf("unexpected next occurrence: %s", next)
	}

	now = time.Date(2026, 9, 3, 10, 0, 0, 0, location)
	next = nextOccurrence(now, "09:30", location).In(location)
	if next.Day() != 4 || next.Hour() != 9 || next.Minute() != 30 {
		t.Fatalf("expected next day, got %s", next)
	}
}
