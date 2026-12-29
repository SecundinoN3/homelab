package main

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"sync"
	"time"
)

type view struct {
	MC       mcStatus
	MCErr    error
	MCAt     time.Time
	Games    []review
	ChessErr error
}

type board struct {
	mu   sync.RWMutex
	view view
}

func (b *board) setMinecraft(status mcStatus, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.view.MC, b.view.MCErr, b.view.MCAt = status, err, time.Now()
}

func (b *board) setChess(games []review, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.view.Games, b.view.ChessErr = games, err
}

func (b *board) snapshot() view {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.view
}

func (b *board) home(w http.ResponseWriter, r *http.Request) {
	render(w, homePage, b.snapshot())
}

func (b *board) review(w http.ResponseWriter, r *http.Request) {
	for _, g := range b.snapshot().Games {
		if g.URL == r.URL.Query().Get("game") {
			render(w, reviewPage, g)
			return
		}
	}
	http.NotFound(w, r)
}

func render(w http.ResponseWriter, t *template.Template, data any) {
	var out bytes.Buffer
	if err := t.Execute(&out, data); err != nil {
		log.Printf("page: %v", err)
		http.Error(w, "could not build the page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	out.WriteTo(w)
}

var homePage = template.Must(template.New("home").Funcs(template.FuncMap{
	"date": func(unix int64) string { return time.Unix(unix, 0).Format("Jan 2, 3:04 PM") },
}).Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="15">
<title>Gamewatch</title>
<style>
:root { color-scheme: light dark }
body { font: 17px/1.5 system-ui; max-width: 44rem; margin: 2rem auto; padding: 0 1rem }
section { margin-bottom: 2.5rem }
.big { font-size: 1.6rem; margin: 0 }
.bad { color: #d64545 }
table { border-collapse: collapse; width: 100% }
th, td { text-align: left; padding: .45rem .6rem .45rem 0; border-bottom: 1px solid #8884 }
</style>
<h1>Gamewatch</h1>
<section>
<h2>Minecraft</h2>
{{if .MCAt.IsZero}}<p>Checking...</p>
{{else if .MCErr}}<p class="big bad">Can't reach the server</p><p>{{.MCErr}}</p>
{{else if eq .MC.Version.Name "asleep"}}<p class="big">Asleep, nobody is on</p><p>Checked {{.MCAt.Format "3:04:05 PM"}}</p>
{{else}}<p class="big">{{if .MC.Players.Online}}{{.MC.Players.Online}} of {{.MC.Players.Max}} online{{else}}Nobody is on{{end}}</p>
{{if .MC.Players.Sample}}<ul>{{range .MC.Players.Sample}}<li>{{.Name}}</li>{{end}}</ul>{{end}}
<p>Version {{.MC.Version.Name}}, checked {{.MCAt.Format "3:04:05 PM"}}</p>{{end}}
</section>
<section>
<h2>Chess</h2>
{{if .ChessErr}}<p class="bad">{{.ChessErr}}</p>{{end}}
{{if .Games}}<table>
<tr><th>Game</th><th>Against</th><th>Result</th><th>Accuracy</th><th>Blunders</th></tr>
{{range .Games}}<tr><td><a href="/review?game={{.URL}}">{{date .EndTime}}</a></td><td>{{.Opponent.Name}}</td><td>{{.Outcome}} as {{.Color}}</td><td>{{printf "%.1f" .Mine.Accuracy}}</td><td>{{index .Mine.Kinds "blunder"}}</td></tr>
{{end}}</table>
{{else if not .ChessErr}}<p>No analyzed games yet.</p>{{end}}
</section>
</html>
`))
