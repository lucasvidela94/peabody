package fsrs_test

import (
	"math"
	"testing"
	"time"

	"github.com/lucasvidela94/peabody/internal/fsrs"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type step struct {
	afterHours int
	outcome    fsrs.Outcome
	stability  float64
	difficulty float64
	due        string
}

const (
	good  = fsrs.Good
	again = fsrs.Again
)

func TestNextMatchesPyFSRS(t *testing.T) {
	cases := []struct {
		name  string
		steps []step
	}{
		{"first good", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
		}},
		{"first again", []step{
			{0, again, 0.212, 6.4133, "2026-01-02T12:00:00Z"},
		}},
		{"good then good on the due day", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{72, good, 13.826903694354568, 2.111214235785395, "2026-01-18T12:00:00Z"},
		}},
		{"good then good a week late", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{240, good, 25.10872016830931, 2.111214235785395, "2026-02-05T12:00:00Z"},
		}},
		{"good then again on the due day", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{72, again, 0.6368506992409603, 7.394502741279718, "2026-01-05T12:00:00Z"},
		}},
		{"good then good the same day", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{2, good, 2.3065, 2.111214235785395, "2026-01-03T14:00:00Z"},
		}},
		{"good then again the same day", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{2, again, 0.7750839828558984, 7.394502741279718, "2026-01-02T14:00:00Z"},
		}},
		{"a lapse after weeks of recall", []step{
			{0, good, 2.3065, 2.118103970459016, "2026-01-03T12:00:00Z"},
			{72, good, 13.826903694354568, 2.111214235785395, "2026-01-18T12:00:00Z"},
			{336, good, 49.97448567068601, 2.1043313908464483, "2026-03-06T12:00:00Z"},
			{1296, again, 2.9548562416342077, 7.389975788014609, "2026-02-27T12:00:00Z"},
			{1344, good, 6.540757813295686, 7.377814181523433, "2026-03-05T12:00:00Z"},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var card fsrs.Card
			for i, s := range tc.steps {
				card = fsrs.Next(card, s.outcome, t0.Add(time.Duration(s.afterHours)*time.Hour))
				if !near(card.Stability, s.stability) {
					t.Errorf("step %d: stability = %v, want %v", i, card.Stability, s.stability)
				}
				if !near(card.Difficulty, s.difficulty) {
					t.Errorf("step %d: difficulty = %v, want %v", i, card.Difficulty, s.difficulty)
				}
				if got := card.Due.Format(time.RFC3339); got != s.due {
					t.Errorf("step %d: due = %s, want %s", i, got, s.due)
				}
			}
		})
	}
}

func near(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}
