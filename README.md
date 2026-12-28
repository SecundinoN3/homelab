# Homelab

A three-node k3s cluster on one small PC, and the software I write to run on it.

## Setup

```mermaid
flowchart LR
    phone[Phone on home Wi-Fi]
    subgraph host[Dell OptiPlex 7070 Micro, Proxmox VE]
        subgraph k3s[k3s cluster]
            cp1[cp1: control plane, wol app]
            w1[worker 1]
            w2[worker 2]
        end
    end
    pc[Windows PC, wol agent]
    phone -->|password, port 30099| cp1
    cp1 -->|magic packet, UDP broadcast| pc
    cp1 -->|shutdown request with token| pc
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
