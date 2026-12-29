package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	listen := flag.String("listen", ":25565", "address players connect to")
	server := flag.String("server", "minecraft:25565", "address of the real Minecraft server")
	namespace := flag.String("namespace", "minecraft", "namespace of the Minecraft deployment")
	deployment := flag.String("deployment", "minecraft", "name of the Minecraft deployment")
	selector := flag.String("selector", "app=minecraft", "label that finds the Minecraft pods")
	idle := flag.Duration("idle", 15*time.Minute, "how long the server stays up with nobody on")
	players := flag.String("players", "", "names allowed to wake the server, separated by commas (empty means anyone)")
	flag.Parse()

	cluster, err := inCluster(*namespace, *deployment, *selector)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	d := &doorman{server: *server, idle: *idle, cluster: cluster, allowed: names(*players)}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}

	go d.watch(ctx, 5*time.Second)
	log.Printf("listening on %s, server sleeps after %s with nobody on", *listen, *idle)
	d.serve(ctx, listener)
}

func names(list string) map[string]bool {
	allowed := map[string]bool{}
	for name := range strings.SplitSeq(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			allowed[strings.ToLower(name)] = true
		}
	}
	return allowed
}
