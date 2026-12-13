package mastery

type Outcome int

const (
	Pass Outcome = iota
	Fail
)

type Kind int

const (
	Prompted Kind = iota
	Recall
)

type Evidence struct {
	Level   int
	Outcome Outcome
	Kind    Kind
}

const MaxLevel = 5

func Level(evidence []Evidence) int {
	floor, streak := 0, 0
	var window []Evidence
	for _, e := range evidence {
		current := max(floor, earned(window))
		if e.Outcome == Pass {
			streak = 0
			window = append(window, e)
			continue
		}
		if e.Level > current {
			continue
		}
		streak++
		if e.Kind == Recall || streak >= 2 {
			floor, streak, window = max(current-1, 0), 0, nil
		}
	}
	return max(floor, earned(window))
}

func earned(evidence []Evidence) int {
	for level := MaxLevel; level > 0; level-- {
		passes, recalled := 0, false
		for _, e := range evidence {
			if e.Outcome == Pass && e.Level >= level {
				passes++
				recalled = recalled || e.Kind == Recall
			}
		}
		if passes >= 2 && recalled {
			return level
		}
	}
	return 0
}
