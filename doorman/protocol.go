package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

const (
	nextStatus   = 1
	maxHandshake = 1024
	maxLogin     = 1024
	maxStatus    = 1 << 20
)

var errUnreachable = errors.New("server is not reachable")

type packet struct {
	id   int32
	body *bytes.Reader
	raw  []byte
}

type handshake struct {
	version int32
	next    int32
	raw     []byte
}

func readPacket(in *bufio.Reader, limit int32) (packet, error) {
	size, err := readVarInt(in)
	if err != nil {
		return packet{}, err
	}
	if size < 1 || size > limit {
		return packet{}, fmt.Errorf("unexpected packet size %d", size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(in, data); err != nil {
		return packet{}, err
	}
	body := bytes.NewReader(data)
	id, err := readVarInt(body)
	return packet{id: id, body: body, raw: append(appendVarInt(nil, size), data...)}, err
}

func readHandshake(in *bufio.Reader) (handshake, error) {
	p, err := readPacket(in, maxHandshake)
	if err != nil {
		return handshake{}, err
	}
	if p.id != 0 {
		return handshake{}, fmt.Errorf("unexpected packet id %d", p.id)
	}
	version, err := readVarInt(p.body)
	if err != nil {
		return handshake{}, err
	}
	if _, err := readString(p.body); err != nil {
		return handshake{}, err
	}
	if _, err := io.CopyN(io.Discard, p.body, 2); err != nil {
		return handshake{}, err
	}
	next, err := readVarInt(p.body)
	if err != nil {
		return handshake{}, err
	}
	if next < 1 || next > 3 {
		return handshake{}, fmt.Errorf("unexpected next step %d", next)
	}
	return handshake{version: version, next: next, raw: p.raw}, nil
}

func loginName(p packet) (string, error) {
	if p.id != 0 {
		return "", fmt.Errorf("unexpected packet id %d", p.id)
	}
	name, err := readString(p.body)
	if err != nil {
		return "", err
	}
	if len(name) == 0 || len(name) > 16 {
		return "", errors.New("bad player name")
	}
	return name, nil
}

func refuse(conn net.Conn, reason string) {
	text, _ := json.Marshal(map[string]string{"text": reason})
	conn.Write(newPacket(0, appendString(nil, string(text))))
}

func sendStatus(conn net.Conn, in *bufio.Reader, version int32, text string) {
	if p, err := readPacket(in, maxHandshake); err != nil || p.id != 0 {
		return
	}
	status, _ := json.Marshal(map[string]any{
		"version":     map[string]any{"name": "asleep", "protocol": version},
		"players":     map[string]any{"online": 0, "max": 0},
		"description": map[string]string{"text": text},
	})
	conn.Write(newPacket(0, appendString(nil, string(status))))

	if ping, err := readPacket(in, maxHandshake); err == nil && ping.id == 1 {
		conn.Write(ping.raw)
	}
}

func playersOnline(addr string) (int, error) {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return 0, errUnreachable
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))

	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return 0, err
	}
	hello := appendVarInt(nil, -1)
	hello = appendString(hello, host)
	hello = binary.BigEndian.AppendUint16(hello, uint16(port))
	hello = appendVarInt(hello, nextStatus)
	if _, err := conn.Write(append(newPacket(0, hello), newPacket(0, nil)...)); err != nil {
		return 0, err
	}

	p, err := readPacket(bufio.NewReader(conn), maxStatus)
	if err != nil {
		return 0, err
	}
	text, err := readString(p.body)
	if err != nil {
		return 0, err
	}
	var status struct {
		Players struct {
			Online *int `json:"online"`
		} `json:"players"`
	}
	if err := json.Unmarshal([]byte(text), &status); err != nil {
		return 0, err
	}
	if status.Players.Online == nil {
		return 0, errors.New("server did not say who is online")
	}
	return *status.Players.Online, nil
}

func newPacket(id int32, body []byte) []byte {
	data := append(appendVarInt(nil, id), body...)
	return append(appendVarInt(nil, int32(len(data))), data...)
}

func appendString(b []byte, s string) []byte {
	return append(appendVarInt(b, int32(len(s))), s...)
}

func readString(r *bytes.Reader) (string, error) {
	size, err := readVarInt(r)
	if err != nil {
		return "", err
	}
	if size < 0 || int(size) > r.Len() {
		return "", fmt.Errorf("unexpected text length %d", size)
	}
	text := make([]byte, size)
	_, err = io.ReadFull(r, text)
	return string(text), err
}

func appendVarInt(b []byte, n int32) []byte {
	return binary.AppendUvarint(b, uint64(uint32(n)))
}

func readVarInt(r io.ByteReader) (int32, error) {
	var n uint32
	for i := range 5 {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		n |= uint32(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return int32(n), nil
		}
	}
	return 0, errors.New("number is too long")
}
