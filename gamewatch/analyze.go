package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/corentings/chess/v2"
	"github.com/corentings/chess/v2/opening"
)

const (
	reviewVersion = 2
	lineLength    = 6
)

type step struct {
	San string `json:"san"`
	Uci string `json:"uci"`
	Fen string `json:"fen"`
}

type move struct {
	step
	Kind     string  `json:"kind"`
	Score    score   `json:"score"`
	White    float64 `json:"white"`
	Before   float64 `json:"before"`
	After    float64 `json:"after"`
	Accuracy float64 `json:"accuracy"`
	Best     []step  `json:"best"`
}

type side struct {
	Name     string         `json:"name"`
	Rating   int            `json:"rating"`
	Accuracy float64        `json:"accuracy"`
	Kinds    map[string]int `json:"kinds"`
}

type review struct {
	Version int     `json:"version"`
	URL     string  `json:"url"`
	User    string  `json:"user"`
	Color   string  `json:"color"`
	Outcome string  `json:"outcome"`
	EndTime int64   `json:"end_time"`
	Speed   string  `json:"speed"`
	Opening string  `json:"opening"`
	White   side    `json:"white"`
	Black   side    `json:"black"`
	Start   string  `json:"start"`
	First   score   `json:"first"`
	Chance  float64 `json:"chance"`
	Moves   []move  `json:"moves"`
}

func (r review) Mine() side {
	if r.Color == "white" {
		return r.White
	}
	return r.Black
}

func (r review) Opponent() side {
	if r.Color == "white" {
		return r.Black
	}
	return r.White
}

func analyzeGame(ctx context.Context, p *pool, book *opening.BookECO, g apiGame, user string) (review, error) {
	load, err := chess.PGN(strings.NewReader(g.PGN))
	if err != nil {
		return review{}, fmt.Errorf("read PGN: %w", err)
	}
	game := chess.NewGame(load)
	positions, played := game.Positions(), game.Moves()
	if len(positions) != len(played)+1 {
		return review{}, fmt.Errorf("got %d positions for %d moves", len(positions), len(played))
	}

	r := review{
		Version: reviewVersion,
		URL:     g.URL,
		User:    strings.ToLower(user),
		EndTime: g.EndTime,
		Speed:   g.TimeClass,
		White:   side{Name: g.White.Username, Rating: g.White.Rating, Kinds: map[string]int{}},
		Black:   side{Name: g.Black.Username, Rating: g.Black.Rating, Kinds: map[string]int{}},
		Start:   positions[0].String(),
	}
	switch {
	case strings.EqualFold(g.White.Username, user):
		r.Color, r.Outcome = "white", outcome(g.White.Result)
	case strings.EqualFold(g.Black.Username, user):
		r.Color, r.Outcome = "black", outcome(g.Black.Result)
	default:
		return review{}, fmt.Errorf("%s did not play in this game", user)
	}

	fens := make([]string, len(positions))
	for i, pos := range positions {
		fens[i] = pos.String()
	}
	evals, err := p.evaluateAll(ctx, fens)
	if err != nil {
		return review{}, err
	}

	bookMoves := 0
	if o := book.Find(played); o != nil {
		r.Opening = o.Title()
		bookMoves = len(strings.Fields(o.PGN()))
	}

	r.First = forWhite(evals[0].best().score, positions[0].Turn())
	r.Chance = whiteChance(evals[0].best().score, positions[0].Turn())
	accuracies := map[chess.Color][]float64{}

	for i, m := range played {
		before, after := positions[i], positions[i+1]
		options, reply := evals[i], evals[i+1].best()
		turn := before.Turn()
		uci := chess.UCINotation{}.Encode(before, m)

		info := rating{
			before:     winChance(options.best().score),
			after:      100 - winChance(reply.score),
			playedBest: len(options.best().moves) > 0 && options.best().moves[0] == uci,
			sacrifice:  givesUpMaterial(before, after, reply.moves),
		}
		if i+2 < len(positions) && !info.sacrifice {
			if answer := evals[i+2].best().moves; len(answer) > 0 {
				taken := chess.UCINotation{}.Encode(after, played[i+1])
				info.sacrifice = givesUpMaterial(before, after, []string{taken, answer[0]})
			}
		}
		if info.playedBest {
			info.after = max(info.after, info.before)
		}
		if second := options.lines[1]; len(second.moves) > 0 {
			info.second, info.hasSecond = winChance(second.score), true
		}
		if i > 0 {
			previous := r.Moves[i-1]
			info.recapture = previous.Uci[2:4] == uci[2:4]
			info.afterMistake = previous.Kind == mistake || previous.Kind == blunder
			info.beforeOpponent = 100 - previous.Before
		}

		kind := rate(info)
		if i < bookMoves {
			kind = "book"
		}
		next := move{
			step:     step{San: chess.AlgebraicNotation{}.Encode(before, m), Uci: uci, Fen: fens[i+1]},
			Kind:     kind,
			Score:    forWhite(reply.score, after.Turn()),
			White:    whiteChance(reply.score, after.Turn()),
			Before:   info.before,
			After:    info.after,
			Accuracy: moveAccuracy(info.before, info.after),
			Best:     readLine(before, options.best().moves),
		}
		r.Moves = append(r.Moves, next)
		accuracies[turn] = append(accuracies[turn], next.Accuracy)
		if turn == chess.White {
			r.White.Kinds[kind]++
		} else {
			r.Black.Kinds[kind]++
		}
	}
	r.White.Accuracy = gameAccuracy(accuracies[chess.White])
	r.Black.Accuracy = gameAccuracy(accuracies[chess.Black])
	return r, nil
}

func forWhite(s score, turn chess.Color) score {
	if turn == chess.Black {
		s.Pawns, s.Mate = -s.Pawns, -s.Mate
	}
	return s
}

func whiteChance(s score, turn chess.Color) float64 {
	if turn == chess.Black {
		return 100 - winChance(s)
	}
	return winChance(s)
}

func readLine(pos *chess.Position, moves []string) []step {
	steps := []step{}
	for _, text := range moves[:min(lineLength, len(moves))] {
		m, err := chess.UCINotation{}.Decode(pos, text)
		if err != nil {
			break
		}
		san := chess.AlgebraicNotation{}.Encode(pos, m)
		pos = pos.Update(m)
		steps = append(steps, step{San: san, Uci: text, Fen: pos.String()})
	}
	return steps
}

func outcome(result string) string {
	switch result {
	case "win":
		return "won"
	case "agreed", "repetition", "stalemate", "insufficient", "50move", "timevsinsufficient":
		return "drew"
	}
	return "lost"
}
