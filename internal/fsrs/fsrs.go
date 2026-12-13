package fsrs

import (
	"math"
	"time"
)

type Outcome int

const (
	Again Outcome = 1
	Good  Outcome = 3
)

type Card struct {
	Stability  float64
	Difficulty float64
	Due        time.Time
	LastReview time.Time
}

const (
	desiredRetention = 0.9
	maximumInterval  = 36500
	stabilityMin     = 0.001
	minDifficulty    = 1.0
	maxDifficulty    = 10.0
)

var w = [21]float64{
	0.212, 1.2931, 2.3065, 8.2956, 6.4133, 0.8334, 3.0194, 0.001, 1.8722, 0.1666,
	0.796, 1.4835, 0.0614, 0.2629, 1.6483, 0.6014, 1.8729, 0.5425, 0.0912, 0.0658,
	0.1542,
}

func (c Card) IsNew() bool {
	return c.LastReview.IsZero()
}

func Next(card Card, outcome Outcome, now time.Time) Card {
	switch elapsed := wholeDays(now.Sub(card.LastReview)); {
	case card.IsNew():
		card.Stability = max(w[outcome-1], stabilityMin)
		card.Difficulty = clampDifficulty(initialDifficulty(outcome))
	case elapsed < 1:
		card.Stability = shortTermStability(card.Stability, outcome)
		card.Difficulty = nextDifficulty(card.Difficulty, outcome)
	default:
		r := retrievability(card.Stability, max(elapsed, 0))
		card.Stability = max(nextStability(card, r, outcome), stabilityMin)
		card.Difficulty = nextDifficulty(card.Difficulty, outcome)
	}
	card.Due = now.Add(time.Duration(interval(card.Stability)) * 24 * time.Hour)
	card.LastReview = now
	return card
}

func wholeDays(d time.Duration) int {
	return int(math.Floor(d.Hours() / 24))
}

func decay() float64 {
	return -w[20]
}

func factor() float64 {
	return math.Pow(0.9, 1/decay()) - 1
}

func retrievability(stability float64, elapsedDays int) float64 {
	return math.Pow(1+factor()*float64(elapsedDays)/stability, decay())
}

func initialDifficulty(outcome Outcome) float64 {
	return w[4] - math.Exp(w[5]*float64(outcome-1)) + 1
}

func nextDifficulty(d float64, outcome Outcome) float64 {
	delta := -(w[6] * float64(outcome-3))
	damped := d + (10.0-d)*delta/9.0
	return clampDifficulty(w[7]*initialDifficulty(4) + (1-w[7])*damped)
}

func shortTermStability(s float64, outcome Outcome) float64 {
	increase := math.Exp(w[17]*(float64(outcome)-3+w[18])) * math.Pow(s, -w[19])
	if outcome != Again {
		increase = max(increase, 1.0)
	}
	return max(s*increase, stabilityMin)
}

func nextStability(card Card, r float64, outcome Outcome) float64 {
	s, d := card.Stability, card.Difficulty
	if outcome == Again {
		longTerm := w[11] * math.Pow(d, -w[12]) * (math.Pow(s+1, w[13]) - 1) * math.Exp((1-r)*w[14])
		shortTerm := s / math.Exp(w[17]*w[18])
		return min(longTerm, shortTerm)
	}
	return s * (1 + math.Exp(w[8])*(11-d)*math.Pow(s, -w[9])*(math.Exp((1-r)*w[10])-1))
}

func clampDifficulty(d float64) float64 {
	return min(max(d, minDifficulty), maxDifficulty)
}

func interval(stability float64) int {
	days := int(math.RoundToEven(stability / factor() * (math.Pow(desiredRetention, 1/decay()) - 1)))
	return min(max(days, 1), maximumInterval)
}
