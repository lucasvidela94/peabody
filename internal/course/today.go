package course

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/mastery"
	"github.com/lucasvidela94/peabody/internal/store"
)

const (
	TargetLevel      = 4
	minutesPerReview = 3
)

type DueItem struct {
	Topic    string    `json:"topic"`
	Subskill string    `json:"subskill"`
	Level    int       `json:"level"`
	Due      time.Time `json:"due"`
	Status   string    `json:"status"`
}

type FocusItem struct {
	Topic    string `json:"topic"`
	Subskill string `json:"subskill"`
	Level    int    `json:"level"`
}

func scheduled(topics []store.Topic, now time.Time) []DueItem {
	var out []DueItem
	for _, t := range topics {
		for i := range t.Subskills {
			sub := &t.Subskills[i]
			if sub.LastReview.IsZero() {
				continue
			}
			out = append(out, DueItem{
				Topic:    t.Name,
				Subskill: sub.Name,
				Level:    mastery.Level(toMastery(sub.Evidence)),
				Due:      sub.Due,
				Status:   status(sub, now),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Due.Before(out[j].Due) })
	return out
}

func Due(topics []store.Topic, now time.Time) []DueItem {
	out := []DueItem{}
	for _, item := range scheduled(topics, now) {
		if daysBetween(now, item.Due) <= 0 {
			out = append(out, item)
		}
	}
	return out
}

func nextReview(topics []store.Topic, now time.Time) (DueItem, bool) {
	for _, item := range scheduled(topics, now) {
		if daysBetween(now, item.Due) > 0 {
			return item, true
		}
	}
	return DueItem{}, false
}

func Focus(topics []store.Topic) (FocusItem, bool) {
	t, ok := mostRecent(topics)
	if !ok {
		return FocusItem{}, false
	}
	var best *FocusItem
	for i := range t.Subskills {
		sub := &t.Subskills[i]
		level := mastery.Level(toMastery(sub.Evidence))
		if sub.LastReview.IsZero() {
			return FocusItem{Topic: t.Name, Subskill: sub.Name, Level: level}, true
		}
		if level < TargetLevel && (best == nil || level < best.Level) {
			best = &FocusItem{Topic: t.Name, Subskill: sub.Name, Level: level}
		}
	}
	if best == nil {
		return FocusItem{}, false
	}
	return *best, true
}

func mostRecent(topics []store.Topic) (store.Topic, bool) {
	var best store.Topic
	var bestAt time.Time
	found := false
	for _, t := range topics {
		at := t.CreatedAt
		for i := range t.Subskills {
			for _, e := range t.Subskills[i].Evidence {
				if e.At.After(at) {
					at = e.At
				}
			}
		}
		if !found || !at.Before(bestAt) {
			best, bestAt, found = t, at, true
		}
	}
	return best, found
}

func RenderDue(items []DueItem) string {
	if len(items) == 0 {
		return "Nothing due today.\n"
	}
	var b strings.Builder
	noun := "reviews"
	if len(items) == 1 {
		noun = "review"
	}
	fmt.Fprintf(&b, "%d %s due (~%d min)\n", len(items), noun, len(items)*minutesPerReview)
	topicW, subW := 0, 0
	for _, it := range items {
		topicW = max(topicW, len([]rune(it.Topic)))
		subW = max(subW, len([]rune(it.Subskill)))
	}
	for _, it := range items {
		fmt.Fprintf(&b, "  %s  %s  %s\n", pad(it.Topic, topicW), pad(it.Subskill, subW), it.Status)
	}
	return b.String()
}

func Nudge(topics []store.Topic, now time.Time) string {
	due := Due(topics, now)
	if len(due) == 0 {
		return ""
	}
	names := make([]string, 0, len(due))
	for i, item := range due {
		if i == 3 {
			names = append(names, fmt.Sprintf("and %d more", len(due)-i))
			break
		}
		names = append(names, fmt.Sprintf("%s (%s)", item.Subskill, item.Topic))
	}
	noun := "reviews"
	if len(due) == 1 {
		noun = "review"
	}
	return fmt.Sprintf("%d %s due: %s.\n", len(due), noun, strings.Join(names, ", "))
}

func RenderHome(topics []store.Topic, now time.Time) string {
	if len(topics) == 0 {
		return "No topics yet. Start one from your agent: \"teach me <topic>\".\n"
	}
	var b strings.Builder
	due := Due(topics, now)
	focus, hasFocus := Focus(topics)
	if len(due) > 0 {
		b.WriteString(RenderDue(due))
	} else {
		b.WriteString("Nothing due today.")
		if next, ok := nextReview(topics, now); ok {
			fmt.Fprintf(&b, " Next review: %s (%s) in %dd.", next.Subskill, next.Topic, daysBetween(now, next.Due))
		}
		b.WriteString("\n")
		if hasFocus {
			fmt.Fprintf(&b, "Continue %s: %s is at %d/5.\n", focus.Topic, focus.Subskill, focus.Level)
		}
	}
	if len(due) > 0 || hasFocus {
		b.WriteString("\n→ peabody study\n")
	}
	return b.String()
}
