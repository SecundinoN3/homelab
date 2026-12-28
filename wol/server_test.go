package main

import (
	"bytes"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWakeSendsMagicPacket(t *testing.T) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := wake("aa:bb:cc:dd:ee:ff", conn.LocalAddr().String()); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 500)
	n, _, err := conn.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	want := append(bytes.Repeat([]byte{0xff}, 6), bytes.Repeat([]byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}, 16)...)
	if !bytes.Equal(buf[:n], want) {
		t.Fatalf("wrong packet: %x", buf[:n])
	}
}

func TestHandler(t *testing.T) {
	tests := []struct {
		name, method, path, password, site string
		status, sent, off                  int
	}{
		{"health needs no password", "GET", "/healthz", "", "", 200, 0, 0},
		{"no password", "POST", "/wake", "", "", 401, 0, 0},
		{"wrong password", "POST", "/wake", "nope", "", 401, 0, 0},
		{"page", "GET", "/", "pw", "", 200, 0, 0},
		{"GET does not wake", "GET", "/wake", "pw", "", 405, 0, 0},
		{"other website", "POST", "/wake", "pw", "cross-site", 403, 0, 0},
		{"wake", "POST", "/wake", "pw", "same-origin", 200, 1, 0},
		{"shutdown needs password", "POST", "/shutdown", "", "", 401, 0, 0},
		{"GET does not shut down", "GET", "/shutdown", "pw", "", 405, 0, 0},
		{"other website can't shut down", "POST", "/shutdown", "pw", "cross-site", 403, 0, 0},
		{"shutdown", "POST", "/shutdown", "pw", "same-origin", 200, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sent, off := 0, 0
			h := newHandler("pw", func() error { sent++; return nil }, func() error { off++; return nil })
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.password != "" {
				req.SetBasicAuth("me", tt.password)
			}
			if tt.site != "" {
				req.Header.Set("Sec-Fetch-Site", tt.site)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.status || sent != tt.sent || off != tt.off {
				t.Errorf("got status %d, sent %d, off %d; want %d, %d, %d", rec.Code, sent, off, tt.status, tt.sent, tt.off)
			}
		})
	}
}

func TestNoShutdownButtonWithoutAgent(t *testing.T) {
	h := newHandler("pw", func() error { return nil }, nil)
	req := httptest.NewRequest("GET", "/", nil)
	req.SetBasicAuth("me", "pw")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "/shutdown") {
		t.Error("Shutdown button shown without an agent")
	}

	req = httptest.NewRequest("POST", "/shutdown", nil)
	req.SetBasicAuth("me", "pw")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("POST /shutdown without an agent: got %d, want 404", rec.Code)
	}
}

func TestShutdownThroughAgent(t *testing.T) {
	off := 0
	agent := httptest.NewServer(agentHandler("tok", func() error { off++; return nil }))
	defer agent.Close()

	if err := requestShutdown(agent.URL, "wrong"); err == nil {
		t.Error("wrong token accepted")
	}
	if off != 0 {
		t.Fatal("shut down with wrong token")
	}
	if err := requestShutdown(agent.URL+"/", "tok"); err != nil {
		t.Fatal(err)
	}
	if off != 1 {
		t.Errorf("shut down %d times, want 1", off)
	}
}

func TestAgentRejectsTokenWithoutBearer(t *testing.T) {
	off := 0
	h := agentHandler("tok", func() error { off++; return nil })
	req := httptest.NewRequest("POST", "/shutdown", nil)
	req.Header.Set("Authorization", "tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 || off != 0 {
		t.Errorf("got status %d, off %d; want 401, 0", rec.Code, off)
	}
}

func TestServeRejectsBadConfig(t *testing.T) {
	mac := "aa:bb:cc:dd:ee:ff"
	if serve("127.0.0.1:0", mac, "127.0.0.1:9", "", "", "") == nil {
		t.Error("empty password accepted")
	}
	if serve("127.0.0.1:0", "CHANGE_ME", "127.0.0.1:9", "pw", "", "") == nil {
		t.Error("bad MAC accepted")
	}
	if serve("127.0.0.1:0", mac, "127.0.0.1:9", "pw", "http://192.168.1.146:8098", "") == nil {
		t.Error("agent URL without token accepted")
	}
	if serve("127.0.0.1:0", mac, "127.0.0.1:9", "pw", "192.168.1.146:8098", "tok") == nil {
		t.Error("agent URL without http:// accepted")
	}
	if serveAgent("127.0.0.1:0", "") == nil {
		t.Error("agent without token accepted")
	}
}
