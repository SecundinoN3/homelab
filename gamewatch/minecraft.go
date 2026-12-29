package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

const maxStatusSize = 1 << 20

type mcStatus struct {
	Version struct {
		Name string `json:"name"`
	} `json:"version"`
	Players struct {
		Online int `json:"online"`
		Max    int `json:"max"`
		Sample []struct {
			Name string `json:"name"`
		} `json:"sample"`
	} `json:"players"`
}

func pingMinecraft(ctx context.Context, addr string) (mcStatus, error) {
	var status mcStatus
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return status, err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return status, fmt.Errorf("bad port %q", portText)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", addr)
	if err != nil {
		return status, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	if _, err := conn.Write(statusRequest(host, uint16(port))); err != nil {
		return status, err
	}

	body, err := readStatus(bufio.NewReader(conn))
	if err != nil {
		return status, fmt.Errorf("read status: %w", err)
	}
	return status, json.Unmarshal(body, &status)
}

func statusRequest(host string, port uint16) []byte {
	hello := []byte{0}
	hello = appendVarInt(hello, -1)
	hello = appendVarInt(hello, int32(len(host)))
	hello = append(hello, host...)
	hello = binary.BigEndian.AppendUint16(hello, port)
	hello = appendVarInt(hello, 1)

	packet := appendVarInt(nil, int32(len(hello)))
	packet = append(packet, hello...)
	return append(packet, 1, 0)
}

func readStatus(r *bufio.Reader) ([]byte, error) {
	size, err := readVarInt(r)
	if err != nil {
		return nil, err
	}
	if size < 1 || size > maxStatusSize {
		return nil, fmt.Errorf("unexpected packet size %d", size)
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(r, packet); err != nil {
		return nil, err
	}

	body := bytes.NewReader(packet)
	id, err := readVarInt(body)
	if err != nil {
		return nil, err
	}
	if id != 0 {
		return nil, fmt.Errorf("unexpected packet id %d", id)
	}
	length, err := readVarInt(body)
	if err != nil {
		return nil, err
	}
	if length < 0 || int(length) > body.Len() {
		return nil, fmt.Errorf("unexpected text length %d", length)
	}
	text := make([]byte, length)
	_, err = io.ReadFull(body, text)
	return text, err
}

func appendVarInt(b []byte, n int32) []byte {
	return binary.AppendUvarint(b, uint64(uint32(n)))
}

func readVarInt(r io.ByteReader) (int32, error) {
	var n uint32
	for i := 0; i < 5; i++ {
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
