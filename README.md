# Homelab

A three-node k3s cluster on one small PC, and the things I build and run on it.

## Setup

```mermaid
flowchart LR
    phone["&nbsp;Phone&nbsp;"]
    players["&nbsp;Players&nbsp;"]
    subgraph host["&nbsp;Proxmox VE&nbsp;"]
        subgraph k3s[k3s cluster]
            gamewatch["&nbsp;gamewatch&nbsp;"]
            wol["&nbsp;wol&nbsp;"]
            doorman["&nbsp;doorman&nbsp;"]
            minecraft["&nbsp;minecraft&nbsp;"]
        end
    end
    pc["&nbsp;Windows PC&nbsp;"]
    phone --> gamewatch
    phone --> wol
    players --> doorman
    gamewatch --> doorman
    doorman --> minecraft
    wol --> pc
```

| Part | What I use |
|---|---|
| Hardware | Dell OptiPlex 7070 Micro (i7-9700T, 16 GB RAM, 512 GB SSD) |
| Hypervisor | Proxmox VE |
| Cluster | k3s on 3 VMs: 1 control plane, 2 workers |

## Projects

| Project | What it does |
|---|---|
| [doorman](doorman) | Puts the Minecraft server to sleep when nobody is on, and wakes it when someone joins |
| [gamewatch](gamewatch) | Shows who is on Minecraft and reviews my chess games with Stockfish |
| [wol](wol) | Turns my PC on and off from my phone |
| [minecraft](minecraft) | The Minecraft server and its backups |

### [doorman](doorman): a Minecraft server that sleeps

The Minecraft server reserves about 4.6 GB of the 16 GB in this PC, even when nobody is playing. Doorman is a small Go proxy that sits in front of it, reserves 16 MB, and turns it on only when it is needed.

1. A player joins while the server is asleep.
2. Doorman reads their name from the Minecraft login, asks Kubernetes for one replica, and tells the player to come back in about a minute.
3. Once the server is up, doorman passes traffic straight through.
4. After 15 minutes with nobody on, doorman scales the server back to zero.

**Design choices**

- **Never two servers on one world.** Scaling to zero and back can start a new pod while the old one is still saving. Doorman waits until the old pod is gone before it starts another.
- **It stays up when unsure.** Before it sleeps, doorman also asks Minecraft how many players are on. If the answer is missing or unclear, the server stays up and the log says why.
- **Looking doesn't wake it.** Refreshing the server list gets an "Asleep" message. Only a real join starts the server.
- **Very few permissions.** Its Kubernetes role can read and change the size of one deployment, and list pods in one namespace. Nothing else.
- **No client library.** It makes three kinds of Kubernetes API calls, so it uses the standard library instead of a large dependency.

**Known limits**

- The first player to join a sleeping server has to join twice.
- All players connect through doorman, so restarting it disconnects everyone.

**Test it**

```
cd doorman
go test ./...
```

`test.yaml` deploys doorman with a throwaway Minecraft server on port 25566, so changes can be tried without touching the real world.

**Deploy it**

The Minecraft server below has to be deployed first. The image is loaded by hand onto `cp1`.

```
cd doorman
docker build -t doorman:0.1.1 .
docker save doorman:0.1.1 | ssh <user>@<cp1> sudo k3s ctr images import -
kubectl apply -f doorman.yaml
```

### [gamewatch](gamewatch): one page for my games

A Go service that shows who is on the Minecraft server and reviews my recent Chess.com games move by move, with accuracy scores, an evaluation graph, and the better move for each mistake.

**Design choices**

- **One goroutine per game.** Chess and Minecraft are checked on separate timers, so a slow or broken one doesn't hold up the other.
- **A pool of Stockfish workers.** Each worker owns one Stockfish process and takes positions from a shared channel. If Stockfish crashes or hangs, the worker starts a new one and tries again.
- **Reviews are saved with a version number.** Finished games are not analyzed twice, and results from an older format are redone instead of crashing the program.
- **It never wakes the server.** It asks doorman who is on, so checking the page is free.

**Known limits**

- Move ratings and accuracy use public formulas, so they won't match Chess.com exactly.
- The page has no password, so it is only meant for a trusted home network.

**Deploy it**

```
cd gamewatch
docker build -t gamewatch:0.1.0 .
docker save gamewatch:0.1.0 | ssh <user>@<cp1> sudo k3s ctr images import -

cp gamewatch.example.yaml gamewatch.yaml
```

Put your Chess.com username in `gamewatch.yaml`, then:

```
kubectl apply -f gamewatch.yaml
```

The page is then at `http://<any node IP>:8090`.

### [wol](wol): turn my PC on and off from my phone

A Go program with no dependencies outside the standard library. One binary has three modes:

| Mode | Command | What it does |
|---|---|---|
| Send once | `wol <mac>` | Sends one Wake-on-LAN packet |
| Server | `wol -listen :8099 <mac>` | Serves a page with Wake and Shut down buttons |
| Agent | `wol -agent :8098` | Runs on the PC and shuts it down when asked |

**Design choices**

- **Host networking.** Wake-on-LAN is a broadcast, and broadcasts from the pod network don't reach the home network. The pod uses `hostNetwork: true`.
- **`Recreate` instead of a rolling update.** The pod owns a port on its node, so the old pod has to stop before the new one starts.
- **Protection against other websites.** Browsers remember the login, so a malicious page could try to press the buttons. Cross-origin requests are rejected.
- **Small and locked down.** The image is built from `scratch` and runs as a non-root user with a read-only filesystem and no capabilities.

**Known limits**

- Traffic is plain HTTP, so it is only meant for a trusted home network.
- The image is imported by hand onto `cp1`, so the pod can only run on that node.

**Test it**

```
cd wol
go test ./...
```

**Deploy it**

Before the last command, replace the `YOUR_...` values in `wol.yaml` with your own.
The same agent token goes in `WOL_AGENT_TOKEN` on the PC running the agent.

```
cd wol
docker build -t wol:0.3.0 .
docker save wol:0.3.0 | ssh <user>@<cp1> sudo k3s ctr images import -

kubectl create secret generic wol \
  --from-literal=password='...' \
  --from-literal=agent-token='...'

cp wol.example.yaml wol.yaml
kubectl apply -f wol.yaml
```

The buttons are then at `http://<cp1 IP>:30099`.

### [minecraft](minecraft): a game server with daily backups

A vanilla Minecraft server for a few players, using the [itzg/minecraft-server](https://github.com/itzg/docker-minecraft-server) image.

**Design choices**

- **Players come in through doorman.** The service is only reachable inside the cluster, so the server can be turned off without players losing the address.
- **One copy, never two.** Two servers writing to the same world could corrupt it, so there is one replica and the `Recreate` strategy stops the old pod before starting a new one.
- **The world outlives the pod.** It is stored on a persistent volume, so restarts and upgrades keep it.
- **Backups run beside the server.** A second container in the pod backs up the world 2 minutes after each start and every 24 hours after that. It keeps at most 10 backups, for up to 7 days. It can read the world but not change it.
- **Time to start and stop.** A startup probe allows up to 10 minutes to boot before the liveness probe takes over. The server gets 90 seconds to save before it is stopped.
- **Memory with headroom.** Java gets 4 GB and the container limit is 5 GB, because Java also uses memory outside its heap.

**Known limits**

- The world and its backups are on the same physical SSD. A dead drive would lose both, so the next step is copying backups to another machine.
- The volumes are local to `worker1`, so the server can't move to another node.
- The backup image uses the `latest` tag instead of a pinned version.

**Deploy it**

```
kubectl create namespace minecraft
kubectl create secret generic rcon -n minecraft --from-literal=password='...'
kubectl apply -f minecraft/minecraft.yaml
```

The whitelist is on, so each player has to be added:

```
kubectl exec -n minecraft deploy/minecraft -c minecraft -- rcon-cli whitelist add <player>
```
