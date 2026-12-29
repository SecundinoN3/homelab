package main

import (
	"math"
	"strings"

	"github.com/corentings/chess/v2"
)

const (
	brilliant  = "brilliant"
	great      = "great"
	best       = "best"
	excellent  = "excellent"
	good       = "good"
	inaccuracy = "inaccuracy"
	mistake    = "mistake"
	miss       = "miss"
	blunder    = "blunder"
)

func winChance(s score) float64 {
	if s.Forced {
		if s.Mate > 0 {
			return 100
		}
		return 0
	}
	return 100 / (1 + math.Exp(-0.00368208*float64(s.Pawns)))
}

func moveAccuracy(before, after float64) float64 {
	if after >= before {
		return 100
	}
	return max(0, min(100, 103.1668*math.Exp(-0.04354*(before-after))-3.1669))
}

func gameAccuracy(moves []float64) float64 {
	if len(moves) == 0 {
		return 0
	}
	sum, inverse := 0.0, 0.0
	for _, a := range moves {
		sum += a
		inverse += 1 / max(a, 1)
	}
	n := float64(len(moves))
	return (sum/n + n/inverse) / 2
}

type rating struct {
	before, after  float64
	second         float64
	hasSecond      bool
	playedBest     bool
	recapture      bool
	sacrifice      bool
	afterMistake   bool
	beforeOpponent float64
}

func rate(r rating) string {
	loss := r.before - r.after
	if (r.playedBest || loss < 2) && r.sacrifice && r.after >= 50 && r.before < 97 {
		return brilliant
	}
	if r.playedBest {
		if r.hasSecond && r.before-r.second >= 15 && !r.recapture {
			return great
		}
		return best
	}
	if loss >= 10 && r.afterMistake && r.after >= r.beforeOpponent-5 {
		return miss
	}
	switch {
	case loss < 2:
		return excellent
	case loss < 5:
		return good
	case loss < 10:
		return inaccuracy
	case loss < 20:
		return mistake
	}
	return blunder
}

var pieceValue = map[rune]int{'p': 1, 'n': 3, 'b': 3, 'r': 5, 'q': 9}

func material(pos *chess.Position, side chess.Color) int {
	total := 0
	pieces, _, _ := strings.Cut(pos.String(), " ")
	for _, c := range pieces {
		value := pieceValue[[]rune(strings.ToLower(string(c)))[0]]
		if (c >= 'A' && c <= 'Z') == (side == chess.White) {
			total += value
		} else {
			total -= value
		}
	}
	return total
}

func givesUpMaterial(before, after *chess.Position, reply []string) bool {
	if len(reply) < 2 {
		return false
	}
	side := before.Turn()
	pos := after
	for _, text := range reply[:2] {
		m, err := chess.UCINotation{}.Decode(pos, text)
		if err != nil {
			return false
		}
		pos = pos.Update(m)
	}
	return material(before, side)-material(pos, side) >= 2
}
