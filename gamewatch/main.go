package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/corentings/chess/v2/opening"
)

func main() {
	user := flag.String("user", "", "Chess.com username (required)")
	mc := flag.String("mc", "", "Minecraft server address, like 192.168.1.10:25565 (required)")
	listen := flag.String("listen", "127.0.0.1:8090", "address for the dashboard")
	engine := flag.String("engine", "stockfish", "path to the Stockfish program")
	path := flag.String("store", "games.json", "file where chess results are saved")
	games := flag.Int("games", 10, "how many recent chess games to show")
	workers := flag.Int("workers", max(1, runtime.NumCPU()/2), "how many Stockfish copies to run")
	depth := flag.Int("depth", 16, "how deep Stockfish thinks")
	flag.Parse()

	if *user == "" || *mc == "" || *games < 1 || *workers < 1 || *depth < 1 {
		flag.Usage()
		os.Exit(2)
	}

	results, err := openStore(*path)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	book, err := opening.DefaultBook()
	if err != nil {
		log.Fatal(err)
	}

	board := &board{}
	chess := &chessWatcher{
		user: *user, engine: *engine, games: *games, workers: *workers, depth: *depth,
		store: results, board: board, book: book,
	}

	var wg sync.WaitGroup
	wg.Go(func() { every(ctx, 10*time.Minute, chess.check) })
	wg.Go(func() {
		every(ctx, 15*time.Second, func(ctx context.Context) {
			status, err := pingMinecraft(ctx, *mc)
			board.setMinecraft(status, err)
		})
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", board.home)
	mux.HandleFunc("GET /review", board.review)
	srv := &http.Server{Addr: *listen, Handler: mux, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	wg.Go(func() {
		<-ctx.Done()
		quit, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(quit)
	})

	log.Printf("dashboard on http://%s", *listen)
	err = srv.ListenAndServe()
	stop()
	wg.Wait()
	if !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func every(ctx context.Context, wait time.Duration, check func(context.Context)) {
	ticker := time.NewTicker(wait)
	defer ticker.Stop()
	for {
		check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
