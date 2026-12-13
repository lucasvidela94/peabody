package course

import (
	"fmt"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/store"
)

func StudyPrompt(topics []store.Topic, now time.Time) string {
	var b strings.Builder
	b.WriteString("Use the peabody skill. Study session.\n")
	due := Due(topics, now)
	focus, hasFocus := Focus(topics)
	if len(due) == 0 && !hasFocus {
		b.WriteString("Nothing is due and no topic is in progress: ask me what I want to learn.\n")
		return b.String()
	}
	if len(due) > 0 {
		names := make([]string, 0, len(due))
		for _, d := range due {
			names = append(names, fmt.Sprintf("%s (%s)", d.Subskill, d.Topic))
		}
		fmt.Fprintf(&b, "Reviews due: %s.\n", strings.Join(names, ", "))
		b.WriteString("Quiz each one cold, before any teaching, and record every answer with --recall.\n")
	}
	if hasFocus {
		fmt.Fprintf(&b, "Then offer to continue %s at %s (%d/5).\n", focus.Topic, focus.Subskill, focus.Level)
	}
	return b.String()
}
