package course

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lucasvidela94/peabody/internal/mastery"
	"github.com/lucasvidela94/peabody/internal/store"
)

type WeekStat struct {
	Week   string `json:"week"`
	Checks int    `json:"checks"`
	Pass   int    `json:"pass"`
}

type SubskillStat struct {
	Topic    string `json:"topic"`
	Subskill string `json:"subskill"`
	Level    int    `json:"level"`
	Cold     int    `json:"cold"`
	Pass     int    `json:"pass"`
}

type StatsView struct {
	Cold       int            `json:"cold"`
	ColdPass   int            `json:"cold_pass"`
	Reviews    int            `json:"reviews"`
	ReviewPass int            `json:"review_pass"`
	Weeks      []WeekStat     `json:"weeks"`
	Subskills  []SubskillStat `json:"subskills"`
}

func Stats(topics []store.Topic, now time.Time) StatsView {
	v := StatsView{Weeks: []WeekStat{}, Subskills: []SubskillStat{}}
	weeks := map[string]*WeekStat{}
	var keys []string
	for _, t := range topics {
		for i := range t.Subskills {
			sub := &t.Subskills[i]
			stat := SubskillStat{Topic: t.Name, Subskill: sub.Name, Level: mastery.Level(toMastery(sub.Evidence))}
			recalls := 0
			for _, e := range sub.Evidence {
				if !e.Recall {
					continue
				}
				stat.Cold++
				v.Cold++
				if e.Passed {
					stat.Pass++
					v.ColdPass++
				}
				recalls++
				if recalls > 1 {
					v.Reviews++
					if e.Passed {
						v.ReviewPass++
					}
				}
				key := weekKey(e.At, now.Location())
				w, ok := weeks[key]
				if !ok {
					w = &WeekStat{Week: key}
					weeks[key] = w
					keys = append(keys, key)
				}
				w.Checks++
				if e.Passed {
					w.Pass++
				}
			}
			if stat.Cold > 0 {
				v.Subskills = append(v.Subskills, stat)
			}
		}
	}
	sort.Strings(keys)
	if len(keys) > 8 {
		keys = keys[len(keys)-8:]
	}
	for _, k := range keys {
		v.Weeks = append(v.Weeks, *weeks[k])
	}
	return v
}

func weekKey(at time.Time, loc *time.Location) string {
	year, week := at.In(loc).ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}

func RenderStats(v StatsView) string {
	if v.Cold == 0 {
		return "No cold checks yet. Start a topic from your agent: \"teach me <topic>\".\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Cold checks: %d · %d pass (%d%%)\n", v.Cold, v.ColdPass, pct(v.ColdPass, v.Cold))
	if v.Reviews > 0 {
		fmt.Fprintf(&b, "Reviews:     %d · %d pass (%d%%)\n", v.Reviews, v.ReviewPass, pct(v.ReviewPass, v.Reviews))
	}
	if len(v.Weeks) > 0 {
		b.WriteString("\n")
		fmt.Fprintf(&b, "%-8s  %4s  %4s\n", "week", "cold", "pass")
		for _, w := range v.Weeks {
			fmt.Fprintf(&b, "%-8s  %4d  %4d\n", w.Week, w.Checks, w.Pass)
		}
	}
	if len(v.Subskills) > 0 {
		subW, topicW := len("subskill"), len("topic")
		for _, s := range v.Subskills {
			subW = max(subW, len([]rune(s.Subskill)))
			topicW = max(topicW, len([]rune(s.Topic)))
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "%s  %s  %5s  %4s  %4s\n", pad("subskill", subW), pad("topic", topicW), "level", "cold", "pass")
		for _, s := range v.Subskills {
			fmt.Fprintf(&b, "%s  %s  %5s  %4d  %4d\n", pad(s.Subskill, subW), pad(s.Topic, topicW), fmt.Sprintf("%d/%d", s.Level, mastery.MaxLevel), s.Cold, s.Pass)
		}
	}
	return b.String()
}

func pct(part, total int) int {
	if total == 0 {
		return 0
	}
	return part * 100 / total
}
