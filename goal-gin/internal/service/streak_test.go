package service

import (
	"testing"
	"time"
)

func TestComputeStreakCountsConsecutiveDaysEndingToday(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	dates := []string{"2026-09-04", "2026-09-03", "2026-09-02"}
	if got := computeStreak(dates, now); got != 3 {
		t.Fatalf("expected streak of 3, got %d", got)
	}
}

func TestComputeStreakBreaksOnGap(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	dates := []string{"2026-09-04", "2026-09-02"}
	if got := computeStreak(dates, now); got != 1 {
		t.Fatalf("expected streak of 1 (gap on 09-03), got %d", got)
	}
}

func TestComputeStreakZeroWhenTodayMissing(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	dates := []string{"2026-09-03", "2026-09-02"}
	if got := computeStreak(dates, now); got != 0 {
		t.Fatalf("expected streak of 0 when today has no check-in, got %d", got)
	}
}

func TestOrDefault(t *testing.T) {
	if got := orDefault("", "fallback"); got != "fallback" {
		t.Fatalf("expected fallback, got %q", got)
	}
	if got := orDefault("value", "fallback"); got != "value" {
		t.Fatalf("expected value, got %q", got)
	}
}
