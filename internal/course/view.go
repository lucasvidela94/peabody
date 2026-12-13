package course

import (
	"fmt"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/mastery"
	"github.com/lucasvidela94/peabody/internal/store"
)

type TopicView struct {
	Name      string         `json:"name"`
	Project   string         `json:"project,omitempty"`
	Percent   int            `json:"percent"`
	Subskills []SubskillView `json:"subskills"`
}

type SubskillView struct {
	Name     string         `json:"name"`
	Level    int            `json:"level"`
	Status   string         `json:"status"`
	Due      *time.Time     `json:"due,omitempty"`
	Notes    []string       `json:"notes"`
	Evidence []EvidenceView `json:"evidence"`
}

type EvidenceView struct {
	Level  int       `json:"level"`
	Passed bool      `json:"passed"`
	Recall bool      `json:"recall"`
	Quote  string    `json:"quote"`
	At     time.Time `json:"at"`
}

func Summarize(t store.Topic, now time.Time) TopicView {
	v := TopicView{Name: t.Name, Project: t.Project}
	total := 0
	for i := range t.Subskills {
		sub := &t.Subskills[i]
		level := mastery.Level(toMastery(sub.Evidence))
		total += level
		view := SubskillView{Name: sub.Name, Level: level, Status: status(sub, now), Notes: []string{}, Evidence: []EvidenceView{}}
		if !sub.LastReview.IsZero() {
			due := sub.Due
			view.Due = &due
		}
		for _, n := range sub.Notes {
			view.Notes = append(view.Notes, n.Text)
		}
		for _, e := range sub.Evidence {
			view.Evidence = append(view.Evidence, EvidenceView(e))
		}
		v.Subskills = append(v.Subskills, view)
	}
	if len(t.Subskills) > 0 {
		v.Percent = total * 100 / (mastery.MaxLevel * len(t.Subskills))
	}
	return v
}

func status(sub *store.Subskill, now time.Time) string {
	switch days := daysBetween(now, sub.Due); {
	case len(sub.Evidence) == 0:
		return "not started"
	case sub.LastReview.IsZero():
		return "learning"
	case days < 0:
		return fmt.Sprintf("overdue %dd", -days)
	case days == 0:
		return "due today"
	default:
		return fmt.Sprintf("review in %dd", days)
	}
}

func toMastery(evidence []store.Evidence) []mastery.Evidence {
	out := make([]mastery.Evidence, 0, len(evidence))
	for _, e := range evidence {
		m := mastery.Evidence{Level: e.Level, Outcome: mastery.Fail, Kind: mastery.Prompted}
		if e.Passed {
			m.Outcome = mastery.Pass
		}
		if e.Recall {
			m.Kind = mastery.Recall
		}
		out = append(out, m)
	}
	return out
}

func RenderMap(v TopicView) string {
	width := len([]rune(v.Name)) - 2
	for _, s := range v.Subskills {
		width = max(width, len([]rune(s.Name)))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s  %d%%\n", pad(v.Name, width+2), bar(v.Percent*10/100), v.Percent)
	for _, s := range v.Subskills {
		fmt.Fprintf(&b, "  %s  %s  %d/5  %s\n", pad(s.Name, width), bar(s.Level*2), s.Level, s.Status)
	}
	return b.String()
}

func RenderTopics(views []TopicView) string {
	width := 0
	for _, v := range views {
		width = max(width, len([]rune(v.Name)))
	}
	var b strings.Builder
	for _, v := range views {
		line := fmt.Sprintf("%s  %s  %d%%", pad(v.Name, width), bar(v.Percent*10/100), v.Percent)
		if v.Project != "" {
			line = fmt.Sprintf("%s  %s  %s%s", pad(v.Name, width), bar(v.Percent*10/100), pad(fmt.Sprintf("%d%%", v.Percent), 5), v.Project)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func bar(filled int) string {
	return strings.Repeat("█", filled) + strings.Repeat("·", 10-filled)
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-len([]rune(s)), 0))
}
