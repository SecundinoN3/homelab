package main

import (
	"context"
	"sync"
)

type job struct {
	index int
	fen   string
	reply chan<- jobResult
}

type jobResult struct {
	index int
	eval  evaluation
	err   error
}

type pool struct {
	jobs  chan job
	path  string
	depth int
	wg    sync.WaitGroup
}

func newPool(ctx context.Context, path string, workers, depth int) (*pool, error) {
	p := &pool{jobs: make(chan job), path: path, depth: depth}
	for i := 0; i < workers; i++ {
		e, err := startEngine(ctx, path)
		if err != nil {
			p.close()
			return nil, err
		}
		p.wg.Add(1)
		go p.work(ctx, e)
	}
	return p, nil
}

func (p *pool) work(ctx context.Context, e *engine) {
	defer p.wg.Done()
	defer func() {
		if e != nil {
			e.close()
		}
	}()

	for j := range p.jobs {
		var ev evaluation
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			if e == nil {
				if e, err = startEngine(ctx, p.path); err != nil {
					e = nil
					continue
				}
			}
			if ev, err = e.evaluate(j.fen, p.depth); err == nil {
				break
			}
			e.close()
			e = nil
		}
		j.reply <- jobResult{j.index, ev, err}
	}
}

func (p *pool) evaluateAll(ctx context.Context, fens []string) ([]evaluation, error) {
	reply := make(chan jobResult, len(fens))

	go func() {
		for i, fen := range fens {
			p.jobs <- job{i, fen, reply}
		}
	}()

	evals := make([]evaluation, len(fens))
	var firstErr error
	for range fens {
		r := <-reply
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
		evals[r.index] = r.eval
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return evals, firstErr
}

func (p *pool) close() {
	close(p.jobs)
	p.wg.Wait()
}
