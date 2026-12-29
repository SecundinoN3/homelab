package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeCluster struct {
	mu          sync.Mutex
	size, alive int
	scaled      []int
}

func (f *fakeCluster) replicas(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.size, nil
}

func (f *fakeCluster) pods(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.alive, nil
}

func (f *fakeCluster) scale(_ context.Context, n int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.size = n
	f.scaled = append(f.scaled, n)
	return nil
}

func (f *fakeCluster) history() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int{}, f.scaled...)
}

func fakeMinecraft(t *testing.T, online string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				in := bufio.NewReader(conn)
				hello, err := readHandshake(in)
				if err != nil {
					return
				}
				p, err := readPacket(in, maxLogin)
				if err != nil {
					return
				}
				if hello.next == nextStatus {
					conn.Write(newPacket(0, appendString(nil, `{"players":{"online":`+online+`}}`)))
					return
				}
				name, _ := loginName(p)
				io.WriteString(conn, "hi "+name+"\n")
				io.Copy(conn, in)
			}()
		}
	}()
	return l.Addr().String()
}

func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func open(t *testing.T, d *doorman) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go d.serve(ctx, l)
	return l.Addr().String()
}

func dial(t *testing.T, addr string, next int32, second []byte) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	hello := appendString(appendVarInt(nil, 800), "localhost")
	hello = appendVarInt(append(hello, 0x63, 0xdd), next)
	conn.Write(append(newPacket(0, hello), second...))
	return conn, bufio.NewReader(conn)
}

func join(t *testing.T, addr, name string) (net.Conn, *bufio.Reader) {
	t.Helper()
	return dial(t, addr, 2, newPacket(0, append(appendString(nil, name), make([]byte, 16)...)))
}

func readText(t *testing.T, in *bufio.Reader) string {
	t.Helper()
	p, err := readPacket(in, maxStatus)
	if err != nil {
		t.Fatal(err)
	}
	text, err := readString(p.body)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func TestJoiningWakesTheServer(t *testing.T) {
	c := &fakeCluster{}
	addr := open(t, &doorman{server: closedPort(t), idle: time.Hour, cluster: c})
	_, in := join(t, addr, "steve")
	if text := readText(t, in); !strings.Contains(text, "waking up") {
		t.Errorf("got message %q", text)
	}
	eventually(t, "server wakes", func() bool { h := c.history(); return len(h) == 1 && h[0] == 1 })
}

func TestLookingDoesNotWakeTheServer(t *testing.T) {
	c := &fakeCluster{}
	d := &doorman{server: closedPort(t), idle: time.Hour, cluster: c}
	conn, in := dial(t, open(t, d), nextStatus, newPacket(0, nil))
	text := readText(t, in)
	if !strings.Contains(text, "Asleep") || !strings.Contains(text, `"protocol":800`) {
		t.Errorf("got status %s", text)
	}
	ping := newPacket(1, []byte("12345678"))
	conn.Write(ping)
	pong := make([]byte, len(ping))
	if _, err := io.ReadFull(in, pong); err != nil || string(pong) != string(ping) {
		t.Errorf("got pong %x, %v", pong, err)
	}
	d.check(t.Context())
	if h := c.history(); len(h) != 0 {
		t.Errorf("server was scaled: %v", h)
	}
}

func TestStrangersCannotWakeTheServer(t *testing.T) {
	c := &fakeCluster{}
	d := &doorman{server: closedPort(t), idle: time.Hour, cluster: c, allowed: names("Steve, alex")}
	addr := open(t, d)
	_, in := join(t, addr, "bot")
	if text := readText(t, in); !strings.Contains(text, "not on the list") {
		t.Errorf("got message %q", text)
	}
	d.check(t.Context())
	if h := c.history(); len(h) != 0 {
		t.Errorf("server was scaled: %v", h)
	}
	join(t, addr, "sTEVE")
	eventually(t, "allowed player wakes it", func() bool { return len(c.history()) == 1 })
}

func TestNeverTwoServersOnOneWorld(t *testing.T) {
	c := &fakeCluster{alive: 1}
	d := &doorman{server: closedPort(t), idle: time.Hour, cluster: c, wanted: true}
	d.check(t.Context())
	if h := c.history(); len(h) != 0 {
		t.Fatalf("started a second server while the first was saving: %v", h)
	}
	c.mu.Lock()
	c.alive = 0
	c.mu.Unlock()
	d.check(t.Context())
	if h := c.history(); len(h) != 1 || h[0] != 1 {
		t.Fatalf("did not wake after the first server stopped: %v", h)
	}
}

func TestSleep(t *testing.T) {
	long := time.Now().Add(-time.Hour)
	tests := []struct {
		name     string
		online   string
		playing  int
		lastSeen time.Time
		sleeps   bool
	}{
		{"empty for long enough", "0", 0, long, true},
		{"empty for a moment", "0", 0, time.Now(), false},
		{"player connected through doorman", "0", 1, long, false},
		{"player connected another way", "1", 0, long, false},
		{"server leaves out the count", "null", 0, long, false},
		{"server gives a broken answer", "oops", 0, long, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeCluster{size: 1, alive: 1}
			d := &doorman{server: fakeMinecraft(t, tt.online), idle: time.Minute, cluster: c, playing: tt.playing, lastSeen: tt.lastSeen}
			d.check(t.Context())
			if slept := len(c.history()) == 1; slept != tt.sleeps {
				t.Errorf("slept = %v, want %v", slept, tt.sleeps)
			}
		})
	}
	t.Run("server still starting", func(t *testing.T) {
		c := &fakeCluster{size: 1, alive: 1}
		d := &doorman{server: closedPort(t), idle: time.Minute, cluster: c, lastSeen: long}
		d.check(t.Context())
		if h := c.history(); len(h) != 0 {
			t.Errorf("server was scaled: %v", h)
		}
	})
}

func TestOneBadAnswerDoesNotRestartTheCountdown(t *testing.T) {
	c := &fakeCluster{size: 1, alive: 1}
	d := &doorman{server: fakeMinecraft(t, "oops"), idle: time.Minute, cluster: c, lastSeen: time.Now().Add(-time.Hour)}
	d.check(t.Context())
	if len(c.history()) != 0 {
		t.Fatal("slept without knowing who is on")
	}
	d.server = fakeMinecraft(t, "0")
	d.check(t.Context())
	if len(c.history()) != 1 {
		t.Fatal("did not sleep once the server answered")
	}
}

func TestPlayingKeepsTheServerUp(t *testing.T) {
	c := &fakeCluster{size: 1, alive: 1}
	d := &doorman{server: fakeMinecraft(t, "0"), idle: 50 * time.Millisecond, cluster: c}
	conn, in := join(t, open(t, d), "steve")
	if got, _ := in.ReadString('\n'); got != "hi steve\n" {
		t.Fatalf("got %q", got)
	}
	io.WriteString(conn, "dig\n")
	if got, _ := in.ReadString('\n'); got != "dig\n" {
		t.Fatalf("got %q", got)
	}
	time.Sleep(100 * time.Millisecond)
	d.check(t.Context())
	if len(c.history()) != 0 {
		t.Fatal("went to sleep with a player on")
	}
	conn.Close()
	eventually(t, "sleeps after the player leaves", func() bool { d.check(t.Context()); return len(c.history()) == 1 })
}

func TestGarbageIsIgnored(t *testing.T) {
	c := &fakeCluster{}
	addr := open(t, &doorman{server: closedPort(t), idle: time.Hour, cluster: c})
	for _, text := range []string{"GET / HTTP/1.1\r\n\r\n", "\xfe\x01", "\xff\xff\xff\xff\xff\xff", "\x05\x00"} {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(conn, text)
		conn.Close()
	}
	join(t, addr, strings.Repeat("a", 40))
	time.Sleep(50 * time.Millisecond)
	if h := c.history(); len(h) != 0 {
		t.Errorf("server was scaled: %v", h)
	}
}

func TestKube(t *testing.T) {
	size := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "PATCH /apis/apps/v1/namespaces/games/deployments/mc/scale":
			var change struct{ Spec struct{ Replicas int } }
			json.NewDecoder(r.Body).Decode(&change)
			if r.Header.Get("Content-Type") != "application/merge-patch+json" {
				t.Errorf("content type %q", r.Header.Get("Content-Type"))
			}
			size = change.Spec.Replicas
			io.WriteString(w, `{}`)
		case "GET /apis/apps/v1/namespaces/games/deployments/mc/scale":
			if size == 0 {
				io.WriteString(w, `{"spec":{}}`)
				return
			}
			io.WriteString(w, `{"spec":{"replicas":1}}`)
		case "GET /api/v1/namespaces/games/pods":
			if r.URL.Query().Get("labelSelector") != "app=mc" {
				t.Errorf("selector %q", r.URL.RawQuery)
			}
			io.WriteString(w, `{"items":[{"status":{"phase":"Running"}},{"status":{"phase":"Failed"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	token := filepath.Join(t.TempDir(), "token")
	os.WriteFile(token, []byte("secret\n"), 0o600)
	k := newKube(api.Client(), api.URL, token, "games", "mc", "app=mc")
	for _, want := range []int{1, 0} {
		if err := k.scale(t.Context(), want); err != nil {
			t.Fatal(err)
		}
		if got, err := k.replicas(t.Context()); err != nil || got != want {
			t.Errorf("got %d replicas, %v; want %d", got, err, want)
		}
	}
	if got, err := k.pods(t.Context()); err != nil || got != 1 {
		t.Errorf("got %d pods, %v; want 1", got, err)
	}
	os.WriteFile(token, []byte("old"), 0o600)
	if _, err := k.replicas(t.Context()); err == nil {
		t.Error("a refused request was not reported")
	}
}
