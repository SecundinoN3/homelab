package main

import (
	"bytes"
	"flag"
	"fmt"
	"net"
	"os"
)

func magicPacket(mac net.HardwareAddr) []byte {
	packet := bytes.Repeat([]byte{0xFF}, 6)
	return append(packet, bytes.Repeat(mac, 16)...)
}

func parseMAC(s string) (net.HardwareAddr, error) {
	mac, err := net.ParseMAC(s)
	if err != nil {
		return nil, err
	}
	if len(mac) != 6 {
		return nil, fmt.Errorf("%q is not a 6-byte MAC address", s)
	}
	return mac, nil
}

func wake(macStr, addr string) error {
	mac, err := parseMAC(macStr)
	if err != nil {
		return err
	}

	conn, err := net.Dial("udp4", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = conn.Write(magicPacket(mac))
	return err
}

func main() {
	addr := flag.String("addr", "255.255.255.255:9", "broadcast address and UDP port")
	listen := flag.String("listen", "", "serve a wake button on this address (e.g. :8099) instead of sending once; needs WOL_PASSWORD")
	agentURL := flag.String("agent-url", "", "with -listen: add a Shutdown button that calls the agent at this URL (e.g. http://192.168.1.146:8098); needs WOL_AGENT_TOKEN")
	agent := flag.String("agent", "", "run on the PC itself: listen on this address (e.g. :8098) for shutdown requests; needs WOL_AGENT_TOKEN")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: wol [-addr host:port] [-listen host:port [-agent-url url]] <mac>")
		fmt.Fprintln(os.Stderr, "       wol -agent host:port")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *agent != "" {
		if flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		err := serveAgent(*agent, os.Getenv("WOL_AGENT_TOKEN"))
		fmt.Fprintln(os.Stderr, "wol:", err)
		os.Exit(1)
	}

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	if *listen != "" {
		err := serve(*listen, flag.Arg(0), *addr, os.Getenv("WOL_PASSWORD"), *agentURL, os.Getenv("WOL_AGENT_TOKEN"))
		fmt.Fprintln(os.Stderr, "wol:", err)
		os.Exit(1)
	}

	if err := wake(flag.Arg(0), *addr); err != nil {
		fmt.Fprintln(os.Stderr, "wol:", err)
		os.Exit(1)
	}
	fmt.Printf("magic packet sent to %s via %s\n", flag.Arg(0), *addr)
}
