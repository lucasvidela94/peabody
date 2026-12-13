package mastery_test

import (
	"testing"

	"github.com/lucasvidela94/peabody/internal/mastery"
)

func pass(level int, kind mastery.Kind) mastery.Evidence {
	return mastery.Evidence{Level: level, Outcome: mastery.Pass, Kind: kind}
}

func fail(level int, kind mastery.Kind) mastery.Evidence {
	return mastery.Evidence{Level: level, Outcome: mastery.Fail, Kind: kind}
}

const (
	recall   = mastery.Recall
	prompted = mastery.Prompted
)

func atThree() []mastery.Evidence {
	return []mastery.Evidence{pass(3, prompted), pass(3, recall)}
}

func TestLevel(t *testing.T) {
	cases := []struct {
		name     string
		evidence []mastery.Evidence
		want     int
	}{
		{"no evidence is unaware", nil, 0},
		{"one recall pass is not enough", []mastery.Evidence{pass(3, recall)}, 0},
		{"two prompted passes earn nothing", []mastery.Evidence{pass(3, prompted), pass(3, prompted)}, 0},
		{"two passes with one recall earn the level", []mastery.Evidence{pass(3, prompted), pass(3, recall)}, 3},
		{"a pass at a higher level counts toward a lower one", []mastery.Evidence{pass(4, recall), pass(2, prompted)}, 2},
		{"the highest level backed by two passes wins", []mastery.Evidence{pass(2, recall), pass(2, prompted), pass(4, recall), pass(4, prompted)}, 4},
		{"one prompted fail keeps the level", append(atThree(), fail(3, prompted)), 3},
		{"two prompted fails in a row drop one level", append(atThree(), fail(3, prompted), fail(3, prompted)), 2},
		{"a pass between fails breaks the streak", append(atThree(), fail(3, prompted), pass(3, prompted), fail(3, prompted)), 3},
		{"one failed recall drops one level", append(atThree(), fail(3, recall)), 2},
		{"a failed recall below the level also drops it", append(atThree(), fail(1, recall)), 2},
		{"a fail above the level changes nothing", append(atThree(), fail(4, recall), fail(4, recall)), 3},
		{"passes before a drop must be earned again", append(atThree(), fail(3, recall), pass(3, prompted)), 2},
		{"after a drop the level is earned back", append(atThree(), fail(3, recall), pass(3, prompted), pass(3, recall)), 3},
		{"a drop below unaware stops at zero", []mastery.Evidence{fail(0, recall)}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mastery.Level(tc.evidence); got != tc.want {
				t.Fatalf("Level = %d, want %d", got, tc.want)
			}
		})
	}
}
