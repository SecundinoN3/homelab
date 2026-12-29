package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const positionTimeout = 60 * time.Second

type score struct {
	Pawns  int  `json:"pawns"`
	Mate   int  `json:"mate"`
	Forced bool `json:"forced"`
}

type line struct {
	score score
	moves []string
}

type evaluation struct {
	lines [2]line
}

func (e evaluation) best() line { return e.lines[0] }

type engine struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Scanner
}

func startEngine(ctx context.Context, path string) (*engine, error) {
	cmd := exec.CommandContext(ctx, path)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start stockfish: %w", err)
	}

	e := &engine{cmd: cmd, in: in, out: bufio.NewScanner(out)}
	defer e.killAfter(positionTimeout).Stop()

	for _, step := range []struct{ send, waitFor string }{
		{"uci", "uciok"},
		{"setoption name MultiPV value 2\nisready", "readyok"},
	} {
		if err := e.send(step.send); err != nil {
			e.close()
			return nil, err
		}
		if err := e.readUntil(step.waitFor, nil); err != nil {
			e.close()
			return nil, err
		}
	}
	return e, nil
}

func (e *engine) evaluate(fen string, depth int) (evaluation, error) {
	defer e.killAfter(positionTimeout).Stop()

	if err := e.send(fmt.Sprintf("ucinewgame\nposition fen %s\ngo depth %d", fen, depth)); err != nil {
		return evaluation{}, err
	}

	var ev evaluation
	err := e.readUntil("bestmove", func(text string) {
		if rank, l, ok := parseInfo(text); ok && rank <= len(ev.lines) {
			ev.lines[rank-1] = l
		}
	})
	return ev, err
}

func parseInfo(text string) (rank int, l line, ok bool) {
	f := strings.Fields(text)
	if len(f) == 0 || f[0] != "info" {
		return 0, line{}, false
	}
	rank = 1
	for i := 1; i < len(f); i++ {
		switch f[i] {
		case "string", "lowerbound", "upperbound":
			return 0, line{}, false
		case "multipv":
			if i+1 < len(f) {
				rank, _ = strconv.Atoi(f[i+1])
			}
		case "score":
			if i+2 >= len(f) {
				return 0, line{}, false
			}
			n, err := strconv.Atoi(f[i+2])
			if err != nil {
				return 0, line{}, false
			}
			if f[i+1] == "mate" {
				l.score = score{Mate: n, Forced: true}
			} else {
				l.score = score{Pawns: n}
			}
			ok = true
		case "pv":
			l.moves = f[i+1:]
			return rank, l, ok && rank > 0
		}
	}
	return rank, l, ok && rank > 0
}

func (e *engine) send(s string) error {
	_, err := io.WriteString(e.in, s+"\n")
	return err
}

func (e *engine) readUntil(prefix string, onLine func(string)) error {
	for e.out.Scan() {
		text := e.out.Text()
		if onLine != nil {
			onLine(text)
		}
		if strings.HasPrefix(text, prefix) {
			return nil
		}
	}
	if err := e.out.Err(); err != nil {
		return fmt.Errorf("stockfish: %w", err)
	}
	return fmt.Errorf("stockfish exited while waiting for %q", prefix)
}

func (e *engine) killAfter(d time.Duration) *time.Timer {
	return time.AfterFunc(d, func() { _ = e.cmd.Process.Kill() })
}

func (e *engine) close() {
	_ = e.in.Close()
	_ = e.cmd.Process.Kill()
	_ = e.cmd.Wait()
}
