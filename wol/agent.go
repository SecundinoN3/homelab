package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func agentHandler(token string, shutdown func() error) http.Handler {
	want := sha256.Sum256([]byte(token))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, r *http.Request) {
		given, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(given))
		if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err := shutdown(); err != nil {
			log.Printf("shutdown failed: %v", err)
			http.Error(w, "shutdown failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("shutting down, requested by %s", r.RemoteAddr)
		fmt.Fprintln(w, "shutting down")
	})
	return mux
}

func shutdownPC() error {
	if runtime.GOOS != "windows" {
		return errors.New("the agent can only shut down Windows")
	}
	return exec.Command("shutdown", "/s", "/t", "0").Run()
}

func serveAgent(listen, token string) error {
	if token == "" {
		return errors.New("WOL_AGENT_TOKEN must be set when using -agent")
	}
	srv := &http.Server{
		Addr:         listen,
		Handler:      agentHandler(token, shutdownPC),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("agent listening on %s", listen)
	return srv.ListenAndServe()
}

func requestShutdown(agentURL, token string) error {
	req, err := http.NewRequest("POST", strings.TrimSuffix(agentURL, "/")+"/shutdown", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the PC (is it already off?): %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("agent answered %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}
