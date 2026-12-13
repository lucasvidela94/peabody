package course

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/fsrs"
	"github.com/lucasvidela94/peabody/internal/mastery"
	"github.com/lucasvidela94/peabody/internal/store"
)

type Evidence struct {
	Level  int
	Passed bool
	Recall bool
	Quote  string
}

func Record(ctx context.Context, s *store.Store, topic, subskill string, e Evidence, now time.Time) error {
	if strings.TrimSpace(e.Quote) == "" {
		return errors.New("evidence needs --quote: the learner's own words, verbatim")
	}
	if e.Level < 0 || e.Level > mastery.MaxLevel {
		return fmt.Errorf("--level must be 0-%d, got %d", mastery.MaxLevel, e.Level)
	}
	sub, err := find(ctx, s, topic, subskill)
	if err != nil {
		return err
	}
	err = s.AddEvidence(ctx, sub.ID, store.Evidence{Level: e.Level, Passed: e.Passed, Recall: e.Recall, Quote: e.Quote, At: now})
	if err != nil || !e.Recall {
		return err
	}
	if !e.Passed && sub.LastReview.IsZero() {
		return nil
	}
	outcome := fsrs.Again
	if e.Passed {
		outcome = fsrs.Good
	}
	card := fsrs.Next(fsrs.Card{Stability: sub.Stability, Difficulty: sub.Difficulty, LastReview: sub.LastReview}, outcome, now)
	return s.Schedule(ctx, sub.ID, card.Stability, card.Difficulty, card.Due, card.LastReview)
}

func Note(ctx context.Context, s *store.Store, topic, subskill, text string, now time.Time) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("note needs the misconception as text")
	}
	sub, err := find(ctx, s, topic, subskill)
	if err != nil {
		return err
	}
	return s.AddNote(ctx, sub.ID, text, now)
}

func find(ctx context.Context, s *store.Store, topic, subskill string) (store.Subskill, error) {
	t, err := s.Topic(ctx, topic)
	if err != nil {
		return store.Subskill{}, err
	}
	names := make([]string, 0, len(t.Subskills))
	for i := range t.Subskills {
		sub := &t.Subskills[i]
		if sub.Name == subskill {
			return *sub, nil
		}
		names = append(names, sub.Name)
	}
	return store.Subskill{}, fmt.Errorf("%w: %q is not in %q (subskills: %s)", store.ErrNoSubskill, subskill, topic, strings.Join(names, ", "))
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func daysBetween(from, to time.Time) int {
	return int(math.Round(startOfDay(to.In(from.Location())).Sub(startOfDay(from)).Hours() / 24))
}
