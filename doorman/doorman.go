package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

type cluster interface {
	replicas(ctx context.Context) (int, error)
	scale(ctx context.Context, replicas int) error
	pods(ctx context.Context) (int, error)
}

type doorman struct {
	server  string
	idle    time.Duration
	cluster cluster
	allowed map[string]bool

	mu       sync.Mutex
	playing  int
	lastSeen time.Time
	wanted   bool
	note     string
}

func (d *doorman) serve(ctx context.Context, listener net.Listener) {
	defer context.AfterFunc(ctx, func() { listener.Close() })()
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("accept: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go func() {
			defer conn.Close()
			d.greet(ctx, conn)
		}()
	}
}

func (d *doorman) greet(ctx context.Context, conn net.Conn) {
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	in := bufio.NewReader(conn)
	hello, err := readHandshake(in)
	if err != nil {
		return
	}

	if hello.next == nextStatus {
		if server, err := net.DialTimeout("tcp", d.server, 2*time.Second); err == nil {
			relay(conn, in, server, hello.raw)
			return
		}
		d.answerStatus(ctx, conn, in, hello)
		return
	}

	login, err := readPacket(in, maxLogin)
	if err != nil {
		return
	}
	name, err := loginName(login)
	if err != nil {
		return
	}

	d.enter()
	defer d.leave()
	if server, err := net.DialTimeout("tcp", d.server, 2*time.Second); err == nil {
		log.Printf("%q joined", name)
		relay(conn, in, server, append(hello.raw, login.raw...))
		log.Printf("%q left", name)
		return
	}

	if len(d.allowed) > 0 && !d.allowed[strings.ToLower(name)] {
		log.Printf("%q is not allowed to wake the server", name)
		refuse(conn, "The server is asleep, and you are not on the list to wake it.")
		return
	}
	log.Printf("%q wants to join", name)
	d.mu.Lock()
	d.wanted = true
	d.mu.Unlock()
	refuse(conn, "The server is waking up. Join again in about a minute.")
	d.check(ctx)
}

func (d *doorman) enter() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.playing++
}

func (d *doorman) leave() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.playing--
	d.lastSeen = time.Now()
}

func (d *doorman) watch(ctx context.Context, every time.Duration) {
	d.mu.Lock()
	d.lastSeen = time.Now()
	d.mu.Unlock()

	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.check(ctx)
		}
	}
}

func (d *doorman) check(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d.mu.Lock()
	defer d.mu.Unlock()

	replicas, err := d.cluster.replicas(ctx)
	if err != nil {
		log.Printf("read server size: %v", err)
		return
	}
	if replicas == 0 {
		if d.wanted {
			d.wake(ctx)
		}
		return
	}
	d.wanted = false
	d.maybeSleep(ctx)
}

func (d *doorman) wake(ctx context.Context) {
	pods, err := d.cluster.pods(ctx)
	if err != nil {
		log.Printf("count pods: %v", err)
		return
	}
	if pods > 0 {
		log.Print("waiting for the old server to finish saving")
		return
	}
	if err := d.cluster.scale(ctx, 1); err != nil {
		log.Printf("wake: %v", err)
		return
	}
	d.wanted = false
	d.lastSeen = time.Now()
	log.Print("server is waking up")
}

func (d *doorman) maybeSleep(ctx context.Context) {
	if d.playing > 0 {
		d.lastSeen = time.Now()
		return
	}
	if time.Since(d.lastSeen) < d.idle {
		return
	}
	online, err := playersOnline(d.server)
	switch {
	case errors.Is(err, errUnreachable):
		d.lastSeen = time.Now()
		d.say("staying up: the server is not answering yet")
		return
	case err != nil:
		d.say("staying up: could not count players, will keep trying: " + err.Error())
		return
	case online > 0:
		d.lastSeen = time.Now()
		d.say(fmt.Sprintf("staying up: the server says %d online", online))
		return
	}
	if err := d.cluster.scale(ctx, 0); err != nil {
		log.Printf("sleep: %v", err)
		return
	}
	d.note = ""
	log.Printf("nobody on for %s, server is going to sleep", d.idle)
}

func (d *doorman) say(note string) {
	if note != d.note {
		log.Print(note)
		d.note = note
	}
}

func (d *doorman) answerStatus(ctx context.Context, conn net.Conn, in *bufio.Reader, hello handshake) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	text := "Asleep. Join to wake it up."
	if replicas, err := d.cluster.replicas(ctx); err != nil {
		text = "Can't check on the server right now."
	} else if replicas > 0 {
		text = "Waking up. Try again in a minute."
	}
	sendStatus(conn, in, hello.version, text)
}

func relay(client net.Conn, in *bufio.Reader, server net.Conn, sent []byte) {
	defer server.Close()
	client.SetDeadline(time.Time{})
	if _, err := server.Write(sent); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(server, in)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(client, server)
		done <- struct{}{}
	}()
	<-done
}
