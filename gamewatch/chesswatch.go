package main

import (
	"context"
	"log"

	"github.com/corentings/chess/v2/opening"
)

type chessWatcher struct {
	user    string
	engine  string
	games   int
	workers int
	depth   int
	store   *store
	board   *board
	book    *opening.BookECO
}

func (c *chessWatcher) check(ctx context.Context) {
	c.board.setChess(c.store.recent(c.user, c.games), nil)
	err := c.analyzeNew(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		log.Printf("chess: %v", err)
	}
	c.board.setChess(c.store.recent(c.user, c.games), err)
}

func (c *chessWatcher) analyzeNew(ctx context.Context) error {
	games, err := fetchGames(ctx, c.user, c.games)
	if err != nil {
		return err
	}

	var fresh []apiGame
	for _, g := range games {
		if !c.store.has(g.URL) {
			fresh = append(fresh, g)
		}
	}
	if len(fresh) == 0 {
		return nil
	}

	pool, err := newPool(ctx, c.engine, c.workers, c.depth)
	if err != nil {
		return err
	}
	defer pool.close()

	for _, g := range fresh {
		result, err := analyzeGame(ctx, pool, c.book, g, c.user)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			log.Printf("chess: skipping %s: %v", g.URL, err)
			continue
		}
		if err := c.store.add(result); err != nil {
			return err
		}
		c.board.setChess(c.store.recent(c.user, c.games), nil)
	}
	return nil
}
