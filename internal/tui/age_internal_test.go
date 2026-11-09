package tui

import (
	"testing"
	"time"
)

func TestAgeRoundsDownToOneUnitOfAtMostThreeCells(t *testing.T) {
	now := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	const day, week = 24 * time.Hour, 7 * 24 * time.Hour
	for _, tc := range []struct {
		ago  time.Duration
		want string
	}{
		{0, "now"},
		{59 * time.Second, "now"},
		{60 * time.Second, "1m"},
		{59 * time.Minute, "59m"},
		{60 * time.Minute, "1h"},
		{23*time.Hour + 59*time.Minute, "23h"},
		{24 * time.Hour, "1d"},
		{6*day + 23*time.Hour, "6d"},
		{7 * day, "1w"},
		{51*week + 6*day, "51w"},
		{52 * week, "1y"},
		{3 * 365 * day, "3y"},
		{-5 * time.Minute, "now"},
	} {
		if got := age(now, now.Add(-tc.ago)); got != tc.want {
			t.Errorf("age %v: got %q, want %q", tc.ago, got, tc.want)
		}
	}
	if got := age(now, time.Time{}); got != "" {
		t.Errorf("zero time: got %q, want blank", got)
	}
}
