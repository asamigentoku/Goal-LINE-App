package service

import "time"

const dateLayout = "2006-01-02"

// computeStreak はnowを含めて日付が連続している限り数える連続日数。
func computeStreak(dates []string, now time.Time) int {
	set := make(map[string]bool, len(dates))
	for _, d := range dates {
		set[d] = true
	}
	return computeStreakFromSet(set, now)
}

func computeStreakFromSet(set map[string]bool, now time.Time) int {
	streak := 0
	cursor := now
	for set[cursor.Format(dateLayout)] {
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
