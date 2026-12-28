# Homelab

A three-node k3s cluster on one small PC, and the things I build and run on it.

## Setup

```mermaid
flowchart LR
    phone["&nbsp;Phone&nbsp;"]
    subgraph host["&nbsp;Proxmox VE&nbsp;"]
        subgraph k3s[k3s cluster]
            cp1["&nbsp;cp1 (wol)&nbsp;"]
            w1["&nbsp;worker1 (minecraft)&nbsp;"]
            w2["&nbsp;worker2&nbsp;"]
        end
    end
    pc["&nbsp;Windows PC&nbsp;"]
    players["&nbsp;Players&nbsp;"]
    phone -->|"&nbsp;press button&nbsp;"| cp1
    players -->|"&nbsp;port 25565&nbsp;"| w1
    cp1 -->|"&nbsp;wake&nbsp;"| pc
    cp1 -->|"&nbsp;shut down&nbsp;"| pc
```

| Part | What I use |
|---|---|
| Hardware | Dell OptiPlex 7070 Micro (i7-9700T, 16 GB RAM, 512 GB SSD) |
| Hypervisor | Proxmox VE |
| Cluster | k3s on 3 VMs: 1 control plane, 2 workers |

## Projects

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

- **One copy, never two.** Two servers writing to the same world could corrupt it, so there is one replica and the `Recreate` strategy stops the old pod before starting a new one.
- **The world outlives the pod.** It is stored on a persistent volume, so restarts and upgrades keep it.
- **Backups run beside the server.** A second container in the pod backs up the world every 24 hours and deletes backups older than 7 days. It can read the world but not change it.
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
