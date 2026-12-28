package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

const pageTop = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Wake</title>
<style>
:root { color-scheme: light dark }
body { font: 18px system-ui; display: grid; place-content: center; gap: 1.5rem; min-height: 90vh; text-align: center }
form { margin: 0 }
button { font: inherit; font-size: 1.5rem; width: 100%; padding: 1.5rem 3rem; border: 0; border-radius: 1rem; background: #1a7f4b; color: #fff }
button.off { background: #b3261e }
</style>
`

const wakeButton = `<form method="post" action="/wake"><button>Wake</button></form>`

const shutdownButton = `<form method="post" action="/shutdown" onsubmit="return confirm('Shut down the PC?')"><button class="off">Shut down</button></form>`

func donePage(msg string) string {
	return pageTop + "<p>" + msg + `</p><p><a href="/">Back</a></p>`
}

func requirePassword(password string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(password))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pass, _ := r.BasicAuth()
		got := sha256.Sum256([]byte(pass))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="wol"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newHandler(password string, send, shutdown func() error) http.Handler {
	html := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, body)
	}

	buttons := pageTop + wakeButton
	if shutdown != nil {
		buttons += shutdownButton
	}

	app := http.NewServeMux()
	app.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		html(w, buttons)
	})
	app.HandleFunc("POST /wake", func(w http.ResponseWriter, r *http.Request) {
		if err := send(); err != nil {
			log.Printf("wake failed: %v", err)
			http.Error(w, "failed to send packet: "+err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("magic packet sent, requested by %s", r.RemoteAddr)
		html(w, donePage("Magic packet sent."))
	})
	if shutdown != nil {
		app.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
			if err := shutdown(); err != nil {
				log.Printf("shutdown failed: %v", err)
				http.Error(w, "failed to shut down: "+err.Error(), http.StatusBadGateway)
				return
			}
			log.Printf("shutdown sent, requested by %s", r.RemoteAddr)
			html(w, donePage("Shutting down."))
		})
	}

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	root.Handle("/", http.NewCrossOriginProtection().Handler(requirePassword(password, app)))
	return root
}

func serve(listen, mac, addr, password, agentURL, agentToken string) error {
	if password == "" {
		return errors.New("WOL_PASSWORD must be set when using -listen")
	}
	if _, err := parseMAC(mac); err != nil {
		return err
	}
	var shutdown func() error
	if agentURL != "" {
		if agentToken == "" {
			return errors.New("WOL_AGENT_TOKEN must be set when using -agent-url")
		}
		if u, err := url.Parse(agentURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%q is not an http(s) URL", agentURL)
		}
		shutdown = func() error { return requestShutdown(agentURL, agentToken) }
	}
	srv := &http.Server{
		Addr:         listen,
		Handler:      newHandler(password, func() error { return wake(mac, addr) }, shutdown),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", listen)
	return srv.ListenAndServe()
}
