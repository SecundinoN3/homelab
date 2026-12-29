package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

var apiBase = "https://api.chess.com/pub"

var httpClient = &http.Client{Timeout: 30 * time.Second}

type player struct {
	Username string `json:"username"`
	Result   string `json:"result"`
	Rating   int    `json:"rating"`
}

type apiGame struct {
	URL       string `json:"url"`
	PGN       string `json:"pgn"`
	Rules     string `json:"rules"`
	EndTime   int64  `json:"end_time"`
	TimeClass string `json:"time_class"`
	White     player `json:"white"`
	Black     player `json:"black"`
}

func fetchGames(ctx context.Context, user string, limit int) ([]apiGame, error) {
	var list struct {
		Archives []string `json:"archives"`
	}
	u := fmt.Sprintf("%s/player/%s/games/archives", apiBase, url.PathEscape(strings.ToLower(user)))
	if err := getJSON(ctx, u, &list); err != nil {
		return nil, fmt.Errorf("list months: %w", err)
	}

	var games []apiGame
	for i := len(list.Archives) - 1; i >= 0 && len(games) < limit; i-- {
		var month struct {
			Games []apiGame `json:"games"`
		}
		if err := getJSON(ctx, list.Archives[i], &month); err != nil {
			return nil, fmt.Errorf("get month: %w", err)
		}
		for _, g := range month.Games {
			if g.Rules == "chess" && g.PGN != "" {
				games = append(games, g)
			}
		}
	}

	sort.Slice(games, func(a, b int) bool { return games[a].EndTime > games[b].EndTime })
	if len(games) > limit {
		games = games[:limit]
	}
	return games, nil
}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "gamewatch (personal project)")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", u, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
