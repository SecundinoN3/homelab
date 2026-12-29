package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

type store struct {
	path  string
	games map[string]review
}

func openStore(path string) (*store, error) {
	s := &store{path: path, games: map[string]review{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	for url, raw := range saved {
		var g struct {
			Version int `json:"version"`
		}
		if err := json.Unmarshal(raw, &g); err != nil || g.Version != reviewVersion {
			continue
		}
		var r review
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		s.games[url] = r
	}
	return s, nil
}

func (s *store) has(url string) bool {
	return s.games[url].Version == reviewVersion
}

func (s *store) add(g review) error {
	s.games[g.URL] = g
	data, err := json.Marshal(s.games)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *store) recent(user string, limit int) []review {
	var out []review
	for _, g := range s.games {
		if g.Version == reviewVersion && strings.EqualFold(g.User, user) {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].EndTime > out[b].EndTime })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
