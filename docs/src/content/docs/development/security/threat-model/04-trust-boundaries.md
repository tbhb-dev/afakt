---
type: Threat Model
title: "Trust boundaries"
sidebar:
  order: 4
description: afakt's trust zones, the crossings between them and how strong each is, the guarantees the host makes whatever the guest does, and the implicit trust assumptions.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-20"
---

# Phase 4: Trust boundaries

This phase follows MAESTRO's trust boundary analysis (playbook 06, phase 4). Strength ratings judge the design as written. **Strong** means the crossing has authentication and authorization, plus validation, encryption, and logging. **Moderate** lacks some of these, and **Weak** lacks most.

![Trust zones and the crossings between them](./trust-zones.d2)

## Trust zones

| Zone | Trust |
| --- | --- |
| Z0 Internet and forge | Untrusted |
| Z1 Guest microVM: harness, containers, Docker, s6 as the init process, `afakt-guest-agent`, `afakt-container-init`, guest root | Untrusted. One zone, where any process acts as the boot's agent. Hardening inside it slows an attacker but isn't a boundary ([below](#inside-the-guest)) |
| Z2 Guest-written artifacts: the patch, `commit-msg.md`, `/output`, `pr-review.json`, parked disks, exported images | Hostile data. A host never mounts or parses them |
| Z3 `afakt-workload`, one per workload | Trusted. Keeps the guest-link key and its SPIFFE Verifiable Identity Document (SVID) in memory, along with the proxy CA key and the broker token |
| Z4 Worker | Trusted infrastructure. Vouches for workloads it placed, and no others |
| Z5 afakt server | Trusted. Issues each identity and makes each authorization decision |
| Z6 Secret store and CA keys | Privileged |
| Z7 Temporal, Postgres, NATS | Trusted backing services |
| Z8 Operator clients | Trusted once authenticated |
| Z9 Preview and editor origins | Untrusted, one origin per publication |
| Z10 Model providers, Model Context Protocol (MCP) upstreams, and the image registry | External |
| Z11 CI and release | Trusted. Each host runs the binaries it releases as trusted code |

## Inside the guest

Z1 is one trust zone. An agent there can run as root. A hostile guest can replace any process in it, including the guest kernel's view of processes. Nothing inside the guest is a boundary, and no host guarantee rests on it. The host knows what it put there and nothing more. It knows which agent the boot runs, and which credentials it brokers for that agent from that workload.

The design still hardens the guest. Hardening keeps an agent from damaging its own run by accident, and it slows and exposes a malicious one:

- **Landlock.** `afakt-container-init` applies a Landlock ruleset to each task. The ruleset stops writes outside the work folders and connects to ports outside the agent's lists. It also stops connects to the guest's own listeners and to abstract Unix sockets. Signals, `ptrace`, and terminal access aimed at other tasks stop too. From version 9 of the Landlock Application Binary Interface (ABI), it also stops Unix sockets on paths. User Datagram Protocol (UDP) traffic outside the lists stops too.
- **Seccomp.** The default profile stops nested user namespaces and `io_uring`. Chrome's own sandbox can't run in a task, and neither can rootless containers, so Chrome runs with `--no-sandbox`. That moves no zone, because its renderer was always in Z1.
- **Cgroup cleanup.** When a task ends, `afakt-container-init` stops each process in its cgroup.

Root in the VM can undo each of these.

### The Docker socket

In a workload with Docker, `dockerd` runs in the VM as root, with its socket mounted into the workload container. **A task with access to the socket can act as root in the VM.** With and without Landlock, a spike measured this through `dockerd`:

| Step | Task alone | Through `dockerd` |
| --- | --- | --- |
| Write the VM's `/etc` | Denied | `docker run -v /:/host` wrote it |
| Connect to a guest-agent listener | Denied by Landlock | `--network host` connected |
| Capabilities | None | `--privileged` gave each capability |
| Keep running after the task ends | Killed with its cgroup | Detached containers kept running |

Docker is a profile permission that implies root in the VM. It doesn't change a zone, a crossing, or a guarantee, because Z1 already includes guest root.

### The init process

s6 is the guest's init process, with containerd and `afakt-guest-agent` under it. Guest root can stop or replace any of them. That doesn't change a zone or a rating, because no host guarantee rests on s6. Inside Z1, two effects matter:

- **Availability.** A guest-agent crash loses the session and restarts the agent. The guest keeps running.
- **The egress capture fails closed** across a restart. The guest refuses each captured connect until the agent is back. None goes to its real destination.

## Crossings

| ID | Crossing | Authentication | Authorization | Validation | Encrypted | Logged | Strength |
| --- | --- | --- | --- | --- | --- | --- | --- |
| TB1 | Guest → `afakt-workload` guest link | A per-boot token with a keyed hash over the Transport Layer Security (TLS) exporter, and a pinned per-boot certificate | `afakt-workload` refuses streams from an older boot | A frame guard and session shape checks, plus deadlines | TLS 1.3, hybrid post-quantum | The audit ledger records guard trips | Strong |
| TB2 | Guest egress → internet | Guest link (TB1) | Cedar per connection, after a fixed deny list | Canonical destinations, each resolved once. The mediator dials the address it checked | End to end | The audit ledger, before the dial | Moderate: confidentiality depends on the profile |
| TB3 | Guest DNS → resolver | Guest link (TB1) | Cedar per name | Synthetic addresses. The resolver drops Encrypted Client Hello (ECH) records | DNS over HTTPS through the guest link | Audit ledger | Moderate: names aren't a confidentiality control |
| TB4 | Guest → model proxy → gateway → provider | The supervisor SVID, and the server's binding of the boot to its agent | A per-request account binding and a route table, plus a spend cap | A strict HTTP/1.1 head, authority agreement, a count of credential fields, and caps | TLS on each link | A request record, without content | Strong |
| TB5 | Guest ↔ control API and tunnels | TB1 | The host calls these methods. The guest can't call them | A 64 KiB cap and strict JSON, plus schemas and host-issued tunnel IDs | TLS (TB1) | The audit ledger records each violation | Moderate |
| TB6 | Guest-initiated reverse calls | TB1 | Allowed while the host has a call open | Typed | TLS | Partial | Moderate |
| TB7 | Forge broker | The workload CA ends the guest's TLS | `git-upload-pack` on one repository, while the host allows it | A method and path allowlist | TLS both sides | Audit ledger | Strong |
| TB8 | Agent Client Protocol (ACP) relay → session owner | Supervisor link | The session owner decodes the stream. It doesn't offer client capabilities | Hostile-input rules | TLS | Transcript | Moderate |
| TB9 | Guest patch → committer → forge push | The worker link, and the forge write token | The committer applies the patch to its own mirror at the recorded start commit | A byte cap at read and `git apply --check`, plus path set equality | TLS | Audit ledger | Moderate |
| TB10 | Builder output → workspace image → later guests | Recorded digest | A branch image serves its own commit and no other | Tracked-file check | No | Build record | Moderate |
| TB11 | Client → API | Authenticated principal | Cedar on each request | Request schemas | TLS, or a Unix socket | The server records the actor | Strong |
| TB12 | Worker ↔ server | Mutual TLS, and the enrollment key | The server derives the ID from the grant and its records | Version handshake | TLS | Audit ledger | Strong |
| TB13 | Supervisor ↔ server | Mutual TLS. The server checks each certificate signing request against placement and boot | The server binds the boot's agent live. A newer connection fences an older one | Per-workload limits | TLS | Audit ledger | Strong |
| TB14 | Worker ↔ `afakt-workload` local socket | Authenticated peer | Fenced epoch | Typed | Local | Audit ledger | Moderate |
| TB15 | Operator sign-in capture → secret store | The server's Unix socket, as the OS user | The socket and no other path | Screen-model masking and a length check, plus pinned harness versions | Local | Logs leave out the body | Moderate |
| TB16 | Gateway → native harness refresh homes | Local | Per-secret lock | A proxy allows refresh hosts and refuses others | TLS upstream | A warning with the secret ID | Moderate |
| TB17 | Forge webhook → server | A keyed signature per repository, with its secret in the secret store | Repository registry | Signature check | TLS | Build record | Moderate |
| TB18 | Image registry → worker pulls | A Cosign signature for guest images, and a digest for workload images | The server specifies the digest | A digest per blob. A utility guest converts untrusted layers | TLS | The worker records the digest | Strong for guest images, Moderate for workload images |
| TB19 | Browser → preview or editor → guest | A handoff code that works once, then a `__Host-` cookie | Cedar `open` on each request | Host rewrite, and a fetch-metadata gate | TLS | Per publication and session | Strong |
| TB20 | Server and workers → Temporal, Postgres, NATS | Authenticated per service | Per-service grants | n/a | TLS | Service logs | Moderate |
| TB21 | Gateway → MCP upstreams | The gateway's own credential per upstream, never the harness's | The agent's tool table and tool approvals. Cedar checks at list and at call | The fixed deny list on each resolved address, and an origin pin with no redirects. The echo check runs on results | TLS | Intent before dispatch, outcome after | Strong |
| TB22 | Merge → release → host update → trusted binaries | Signed tags, and Cosign keyless signatures | Branch protection, and review on main | The updater verifies the signature before it switches | TLS | Release records | Moderate |
| TB23 | Guest telemetry and output → collector → alarms → agent responder | The worker endpoint stamps the agent | The responder acts within its entitlements | Evidence by reference, never inline | TLS | Alarm history | Moderate |
| TB24 | Guest → MCP proxy → MCP gateway | TB1 and the supervisor SVID, with the boot's agent bound | The agent's tool table and tool approvals. Cedar checks at list and at call | A strict HTTP/1.1 head and authority agreement. Strict JSON-RPC, header and body agreement, and caps | TLS | Intent before dispatch, outcome after | Strong |
| TB25 | Guest → API proxy → afakt REST API (`af` and any other client in the guest) | TB1, and the supervisor SVID that `afakt-workload` injects. The server binds the boot's agent. The guest never stores an API credential, and the proxy strips any the guest sends | Cedar on each request, by the agent's entitlements | Request schemas. The server refuses unknown routes and never falls back to an infrastructure identity | TLS | The server records the actor | Strong |

## Host guarantees

Each guarantee is true whatever the guest does. Phase 6 builds an attack tree for each one, with breaking it as the goal.

| ID | Guarantee |
| --- | --- |
| G1 | Real credentials stay out of guests, models, and MCP tools. A guest receives the guest-link token and harness tokens that grant nothing, plus per-agent API-key placeholders. The MCP gateway stores each upstream credential |
| G2 | A guest process can't act as the worker or the supervisor |
| G3 | The server's records give a request its identity, and the guest has no say |
| G4 | Each byte from a guest leaves through its own `afakt-workload`, past the fixed deny list |
| G5 | A guest has no push path. Checkpoint commits remain in the guest, and the committer makes the commit that leaves, from its own mirror |
| G6 | No host mounts or parses a disk a guest wrote |
| G7 | The host enforces caps as it reads |
| G8 | A VM serves one workload, and each disk attaches by recorded digest or generation |
| G9 | A parked disk leaves a host encrypted, with its key on the server |
| G10 | A guest's claims never permit a host action |
| G11 | Quarantine severs a workload whatever the guest does, and an unknown state counts as quarantined |
| G12 | Guest claims, such as process identity, can narrow access but never widen it |
| G13 | Guest input can't panic or starve the host, and each message has a deadline |
| G14 | Workers boot verified images and refuse others |
| G15 | A guest boot runs one principal from start to finish. Changing the agent needs a new boot, and the server refuses streams from an older boot before the new one gets any access |
| G16 | The server fixes an agent's entitlements when it creates the agent. Each check refuses what either that snapshot or the current policy refuses |

## Agent boundary crossings

- **An agent has no identity of its own inside the guest.** Its identity is the server's binding of the boot to that agent (TB4, TB13, TB24). The server ignores what the agent claims.
- **The control plane through the API and MCP proxies alone.** `af` calls the REST API through the API proxy (TB25), and the harness calls afakt's MCP server through the MCP proxy (TB24, TB21). Both act with the agent's fixed entitlements. Until the boot ends, a compromised guest can act as that agent within those entitlements. It can't take the injected identity out of the guest.
- **Output crosses as data.** Patches and reviews cross into workflows, and so does `/output`. The committer also pushes patches to the forge (TB9). Their meaning, such as “approve,” becomes authority when a workflow posts it, and not before.
- **Confused deputies to watch:**
  - the committer, which signs any patch that passes its checks
  - the posting step, which posts the verdict in `pr-review.json`, whatever it says
  - the gateway, which spends from the account bound to the agent
  - afakt's REST API and MCP server, which run operations on the agent's behalf

## Implicit trust assumptions

| ID | Assumption | Relied on by |
| --- | --- | --- |
| IT1 | The operator's network admits the operator's devices and services, and refuses others | TB11, TB19, TB20 |
| IT2 | The supervisor socket admits its worker and no other process | TB14 |
| IT3 | The worker and server run alone under their host accounts | TB14, the enrollment key |
| IT4 | A workflow posts a review after checking the head commit and the verdict's origin, and not before | TB9 |
| IT5 | Default-branch code passed review, so its images may serve other commits | TB10 |
| IT6 | Harness releases, ACP adapters, and base images match what their publishers built | TB18, Z1 |
| IT7 | A guest never gets a network interface | G4 |
| IT8 | Content in `/context` and the repository is data to the model. This is false by nature, because models don't separate instructions from data | TA1 |
| IT9 | Text a guest wrote is data to an agent responder | TB23 |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
