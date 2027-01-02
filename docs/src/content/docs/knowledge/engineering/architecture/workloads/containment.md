---
type: Architecture
title: Containment
description: Limits for a workload with a fault or an attacker in it. Covers resource limits, rate limits, circuit breakers, a block of its network, and quarantine, which cuts it off and keeps forensic data. Also covers how to lift a quarantine, and what containment doesn't stop.
x-afakt-id: 01mag7azs2fn4a1n0158nztnmw
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:30:10Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:30:10Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 5}
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/space-for-the-computer.yaml
    - ../../../../../../requirements/supervisor/workload-fixed-size.yaml
    - ../../../../../../constraints/windows-vm-pause-disconnects.yaml
    - ../../security/controls/fixed-machine-size.md
    - ../../security/controls/stop-without-the-guest.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Containment

A workload can go wrong by accident, like a build that fills the memory or a loop that calls an API without a pause. It can also be hostile. Containment keeps the damage inside, in steps that grow with the problem. Limits apply all the time. Then come circuit breakers and a block of the network, and at the end the **quarantine**, which cuts the workload off from everything and keeps forensic data.

**The host enforces each step, and none needs the guest's help.** Everything that a workload sends or receives goes through its own proxy, so one place sees it all. Because each workload has its own supervisor and proxy, a limit for one doesn't slow down another.

[Workload model](model.md) defines the terms.

## Steps

| Step | Trigger | Effect | Ends |
| --- | --- | --- | --- |
| Limit | Always on | More than the limit waits or fails | Never |
| Throttle | A rate over its limit | New traffic waits | When the rate drops |
| Circuit breaker | A destination that keeps failing | New connections to it fail at once | After a pause and one successful try |
| Egress block | Policy, an operator, or a breaker that opens again and again | The network is off. Commands still work | When an operator lifts it |
| Quarantine | An operator, policy, or a guest that breaks the protocol three times in 10 minutes | All connections end, in both directions | With the instance, or when an operator lifts it |

The egress block, the quarantine, and the emergency stop act on the [instance](instances.md#owners). Owned workloads are no exception.

Each time a block or a quarantine starts or ends, afakt writes an [audit record](../audit/actions.md#life-of-a-workload) with the workload and the launch. An alarm about it comes from a [fault report](../fdir/reports.md), while telemetry gets only the count. If a circuit breaker opens, there's no such record, because nobody decided anything. The record of each connection that it refuses says so.

## Resource limits

| Resource | Limit | Enforced by |
| --- | --- | --- |
| CPUs and memory of the guest | The size in the spec | Hypervisor |
| Memory of the hypervisor process | The guest's memory and 256 MiB on Linux (proposed), without swap | cgroup |
| Processes of the hypervisor | 64 on Linux (proposed) | cgroup |
| Memory of the proxy | [A limit of the workload](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload), 256 MiB by default | cgroup on Linux, a [job object](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) on Windows, at whose limit the supervisor ends the proxy, and a limit of the system on macOS |
| Threads of the proxy | A limit on Linux only | cgroup |
| Disks | The size of each, from the spec | The virtual disk |
| Free space on the host | `create` and `run` refuse below 10 GiB | The worker. On `main` today, the workload service that both local commands and the worker use |
| Calls into the guest | 16 at a time, and 16 live commands, without main processes | Proxy |
| Output of one command | 16 MiB in the guest | Guest |
| Time | `lease.ttl`, `lease.idleTimeout`, and `activeDeadline` | Supervisor |

- **Threads on macOS and Windows are an accepted gap.** A proxy under the guest's control can start threads until its memory limit stops it. In tests with 1,000 threads, other programs on the host ran as before.
- **The sum of all limits can be more than the host has.** Disks only take the space they use. The worker checks the free space before it starts a workload. On `main` today, the worker runs that check through the same workload service that local commands use.
- **On Linux, the kernel ends a hypervisor process that goes over its memory limit.** The supervisor and the proxy are in other cgroups, so they stay up and report the reason.

## Traffic limits

**The proxy enforces the [limits of a workload](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload),** such as its open connections and the new ones each second. The server's configuration has the defaults, and a workload's spec can replace them. For each limit, RFC-0019 gives a value and what it ends. People can set them from [a later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) on, and protection against the other attacks there comes in another. After those, afakt gets the limits for traffic by the agent profile and the circuit breakers below.

| Where | Limit |
| --- | --- |
| The guest-proxy connection | Streams, bytes in flight, and frames per second. The last one stops known floods of HTTP/2, such as [rapid resets](https://nvd.nist.gov/vuln/detail/CVE-2023-44487), endless headers, pings, and settings. [VM control API](vm-control-api.md) has the numbers |
| All traffic of a workload | Bytes per second in each direction, new connections per second, open connections, name lookups per second, and packets per second for the User Datagram Protocol (UDP) |
| Destinations | Different ones per minute. A high number looks like a scan |
| One destination | A circuit breaker |
| Traffic that afakt decrypts anyway: models, tools, name lookups over HTTPS, and hosts that get a credential | Requests per second for each service, and a breaker on errors. Models also have a budget for tokens and cost |
| The host | A fair share for each workload |
| The server | [Its own limits](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-in-the-server), on what only it can count, such as its memory for model requests and the signatures |

A token bucket enforces each rate. It allows short bursts and holds the average. More than that waits, and the wait travels back through HTTP/2 flow control until the program in the guest blocks. For UDP, the proxy drops packets instead.

### Circuit breakers

A breaker stops a workload from hammering a destination that's down.

| State | New connections |
| --- | --- |
| Closed | Go through. Failures in a row count |
| Open | Fail at once, until a pause is over |
| Half open | One goes through as a test. If it works, the breaker closes. If not, it opens again |

- **What counts as a failure:** a connection that fails, resets, or times out, and a failed encryption handshake. Those are visible without decrypting anything.
- **HTTP errors count only for traffic that afakt decrypts anyway,** such as model requests. For those, 5xx and 429 responses count too, and the breaker follows `Retry-After`.
- **For other hosts, policy can mark a destination as `inspect`.** The proxy then decrypts that traffic, and the breaker sees its HTTP errors as well. It's never on by default, and each destination needs a rule of its own, because programs that pin a certificate fail. See [Network policies](network-policies.md).

**What a program sees** while a breaker is open depends on the destination:

| Destination | Answer |
| --- | --- |
| One with `inspect` | HTTP status `503` from the proxy, with `Retry-After` set to the rest of the pause. A program that follows this header tries again at the right time |
| Models | An error that the harness understands. See [Network credentials](network-credentials.md) |
| Any other | A connection that opens and resets at once. The proxy can't put an answer into an encrypted connection |

## Egress block

The block turns the network off and leaves the instance running. An operator can still use `exec` to look around. An order comes through the supervisor, and the proxy acts on it. A proxy that doesn't answer within 1 second gets killed.

- New connections, UDP streams, and name lookups get a `403`.
- Open connections end with a reset.
- `exec`, file transfers, logs, and the owner's previews and port forwards go on. Shares with people outside (`external` and `public`) are off until the block ends (proposed). See [Network ingress](network-ingress.md#egress-block).

Model requests stop too (proposed), and a launch then fails with an error that says so.

## Quarantine

Quarantine assumes the worst: an attacker controls the guest, root included. The instance is then `Quarantined`, so no launch or command can get in. [Phases](instances.md#phases) has the phases around it. Unlike an egress block, which leaves the command connection open, quarantine closes that connection too.

![The server tells the worker to quarantine a workload, and the worker tells the supervisor. The supervisor writes the quarantine flag and pauses the virtual machine. It refuses connections, while the server revokes the launch and its rights. It kills the proxy and saves memory and disks. At the end, it destroys the virtual machine or keeps it paused.](./containment.d2)

1. **Set the flag.** The supervisor writes to its folder that the workload is in quarantine, and the server writes it to the record. This comes before everything else, so a crash can't undo it.
2. **Pause** the virtual machine through the hypervisor. A guest can't refuse that. The supervisor waits for 500 milliseconds (proposed). If the pause fails or takes longer, it skips the save. It destroys the machine and records the reason.
3. **Refuse connections** from this machine, whatever they show.
4. **Revoke the rights** at the server. It revokes the launch, which ends its requests to models and tools. The [instance's tokens](../../../rfcs/0023-spiffe-identities/lifecycle.md#the-end-of-an-instance) stop working, and the server revokes each token that it requested for the instance. Meanwhile, the supervisor goes on with the next step.
5. **Kill the proxy.** That ends all traffic and the session with the guest in one step, without the `GOAWAY` message of HTTP/2, which would only warn the guest. Open calls fail.
6. **Save memory and disks** for the investigation. The guest has no part in it.
7. **Destroy** the virtual machine, or keep it paused. After a destroy, the instance is `Lost`, with the reason `Quarantined`, and the workload is [`Blocked`](instances.md#phases).

- **The server disables all published ports of the workload** as soon as it knows about the quarantine, even if it can't save that yet. It closes their connections and ends the preview sessions, without waiting for the host. See [Network ingress](network-ingress.md#quarantine).
- **It never waits for a record.** The [audit record](../audit/actions.md#life-of-a-workload) comes after the workload has lost its connections, and says which steps worked. If the disk is full, the steps still happen.
- **A full disk never delays the pause,** even when the supervisor can't write the flag.
- **It never uses `shutdown`,** because that asks the guest.
- **It works without the server.** The supervisor can start it, and tells the server afterwards.
- **An operator or a policy can choose to keep the machine paused.** Without that choice, step 7 destroys it (proposed).
- **A paused machine uses its memory until somebody ends it with `delete`,** or its `lease.ttl` runs out. At that point, the supervisor destroys it without asking the guest, but keeps the forensic data (proposed). The instance is then `Lost`, with the reason `Quarantined`, as after step 7. After a `delete`, the workload goes away too.
- **The idle timeout stands still** during a quarantine (proposed).

### Quarantine flag

The quarantine flag is a small file that only the supervisor writes, and a field in the server's record. Before each accept, the supervisor reads it. A worker or a server that takes over the workload also reads it first. That way, a quarantine outlasts a restart of the worker or the server.

**Unknown counts as quarantined.** If the supervisor can't read the file, or the file and the record differ, the workload is in quarantine. A mistake in that direction loses an instance. In the other direction, it frees an attacker.

If the proxy crashes on its own while a quarantine starts, a lock in the supervisor puts the two in order. [Supervision](supervision.md#dead-processes) has the rule.

### Direction of connections

The guest always connects to the host, and never the other way around. That isn't what makes the connection trustworthy. The socket belongs to one virtual machine, so the supervisor knows which machine is on the other end, whoever connected. It can't know whether the software in there is still honest. The direction has other advantages:

- **The guest has no listener** for the host, so there's one less thing in it to attack.
- **Cutting a workload off is simple.** The supervisor kills the proxy, where each connection ends, and refuses new ones. Nothing in the guest has to take part.
- **A guest can't come back by itself** after a pause or from a saved copy, because the supervisor chooses which connections to accept.

### Forensic data

| Kept | Where |
| --- | --- |
| Memory of the guest | On the host, in a folder that only the operator can read (proposed) |
| All disks | The same |
| The journal of calls, frozen at step 5. afakt doesn't have one yet, and [Supervision](supervision.md) proposes it | The same |
| Logs and audit records | At their usual place |

The memory can contain secrets of the workload. Nobody should mount the disks on a host, because a hostile file system can attack the kernel that reads it. Look at them in another virtual machine.

If the save fails, the destroy happens anyway, and the record says why.

### Afterwards

**After a destroy, the instance never runs again.** An attacker may have written to the disks, so the server [doesn't create another one](instances.md#phases) until an operator allows it. The other choice is to delete the workload. The destroy moves its [published ports](network-ingress.md#quarantine) from `disabled` to `waiting`.

The forensic data stays until an operator deletes the workload.

### Lift a quarantine

**Lifting a quarantine waits for the [second session](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps).** A quarantine kills the proxy, and a guest signs in once for each boot. Until then, the only way on is to end the instance.

With the second session, after a false alarm, an operator can lift the quarantine of a workload whose machine remains paused, and accepts the risk that an attacker is still inside. There's no other way back.

1. The server checks the policy and writes an audit record. Then it clears the quarantine in the workload's record.
2. Through the worker, the request gets to the supervisor. It clears the flag and starts a new proxy, which gets its values from the server again. From then on, the supervisor accepts connections from this machine.
3. The virtual machine runs on. Because its connection has closed, the guest agent connects again, to the new proxy (proposed). The first call then sets the guest's clock, because it can have the time from before the pause.
4. After that, the server restores the state from before the quarantine. If an agent launch ran in it, the agents layer then ends the instance, because step 4 of the quarantine has revoked that launch. The guest saves its files first.

- **A second sign-in isn't possible today.** The port of the virtual machine closes [after the sign-in](../../security/controls/one-connection-per-boot.md). To allow another one, the port may only open while there's no session, and for a limited time. A second session never exists beside the first.
- **How the guest shows that it's still the same boot** belongs to the design of the second session. With [RFC-0023](../../../rfcs/0023-spiffe-identities/index.md), the guest has no secret to show.
- **Published ports stay `disabled`** until their owner confirms each one. Shares don't come back. The guest was suspect, so nothing that it showed opens again by itself.
- **A crash halfway through leaves the workload in quarantine,** because the file and the record then differ.
- **If the guest doesn't come back within 30 seconds,** the instance is `Lost`, as after any broken session. The host's timer for that stands still during the quarantine, and starts at the lift with the full 30 seconds (proposed). Otherwise, it would have run out long before.

**The guest's watchdog can get in the way.** This is the timer with which a guest shuts itself down after 30 seconds without the host, as [Supervision](supervision.md#unresponsive-guest) describes. A paused guest can't run it. Whether the guest's clock goes on during a pause depends on the hypervisor. In a test with one of them, it did. What happens then depends on the session before the pause:

- **The session was fine.** The pause comes before the proxy and its connection end, so the timer wasn't running. The guest notices the closed connection when it runs again, and has the full 30 seconds.
- **The session had already broken.** The timer was running, and may be over as soon as the machine continues. The guest shuts down before it can connect, and the instance is `Lost`. [Open questions](#open-questions) has a way around that.

A quarantine that ends with a destroy doesn't have this problem, because that guest never runs again.

## When containment itself fails

| Failure | Result |
| --- | --- |
| The supervisor doesn't answer within 1 second | The worker kills it, and the virtual machine ends with it. There's no copy of the memory then |
| The worker is down | The server's request waits. The supervisor's own triggers and time limits still work |
| The pause fails | Destroy, and a record of the reason |
| The supervisor crashes between two steps | The virtual machine ends with it. The next worker finds the flag and reports the instance as `Lost`, with the reason `Quarantined`. It changes nothing in the folder |
| On Windows, a pause drops the guest's connection | The supervisor knows that it paused, and doesn't treat this as a crash |

## What it doesn't stop

- **Data that leaves through an allowed connection.** Limits slow that down. A workload with open network access can send what it can read, to any public address. UDP on port 443 can send anything.
- **Another site behind an allowed address.** Different sites share one address. After connecting to an allowed name, a program can request a different site from the same server, inside the encryption. Rules about names protect the host and the private network. They don't keep data in.
- **Lies.** A hostile guest can report a successful test. Only the host's own observations are reliable.
- **A proxy that the guest took over.** The limits, the rules, and the egress block are its work, so they [no longer hold](../../../rfcs/0019-workload-trust-boundary/threat-model.md#a-compromised-proxy). A quarantine and a destroy still do, because the supervisor doesn't ask the proxy.
- **An attack on the hypervisor.** The confinement of the host's processes is the next layer. See [VM hardening](vm-hardening.md).

### A profile that keeps data in

Some workloads may only talk to approved sites. For them, a list of names isn't enough. Such a profile (proposed, for later) needs all these controls:

- **The proxy decrypts every allowed destination.** On each request, it compares the name in `:authority` or `Host`, and the one from the handshake, with the rule. A connection left open across repeated requests doesn't get around that.
- **What the proxy can't read fails.** Traffic that isn't HTTP, or that's broken, doesn't pass.
- **There's no other path.** Connections to plain addresses, names that aren't on the list, UDP streams, and IP streams fail.
- **Public services for encrypted name lookups fail** (by name and by address). That covers lookups over HTTPS and over Transport Layer Security (TLS).

[Network policies](network-policies.md) has the rules for it. Even then, an allowed site can receive data.

## Tests that have to pass

- The supervisor crashes between each pair of steps of a quarantine. The virtual machine is gone, and the next worker reports the instance as `Lost`, with the reason `Quarantined`.
- A worker and a server restart during a quarantine. Both read the flag before they do anything.
- A program connects during a quarantine. The supervisor refuses it. After an operator lifts the quarantine, with a second session, the guest agent gets in again.
- The guest floods the guest-proxy connection when the quarantine starts. The supervisor still cuts the workload off in the usual time.
- The disk or the file for audit records is full. The quarantine isn't slower, and the workload remains cut off.
- The save fails. The supervisor destroys the machine and records why.
- A pause that takes longer than 500 milliseconds causes the supervisor to destroy the virtual machine (proposed).
- The proxy crashes right before and right after the supervisor sets the flag.
- During an egress block, new connections get a `403`, and commands still work.

## In the first iteration

On `main`, the first iteration has these limits:

- **The limits on CPU, memory, and disks** are there. On `main`, CPU and memory have fixed sizes, and `--disk` sets the scratch and workspace disk sizes.
- **A workload can connect to every public address,** with at most 64 connections open and 64 new ones in any second. There's no limit on speed or on the number of bytes, and no circuit breaker.
- **There's no egress block.** afakt can't take the network away from a running workload yet.
- **There's no quarantine.** `delete` kills the virtual machine without asking the guest, and also deletes its files. That's also how to cut off its connections.
- **Time limits don't exist** for local workloads on `main`.

## Open questions

- **What are the default numbers for traffic and breakers?** Nobody has measured any. Recommendation: start with generous limits that only log. Set real ones after some weeks of data. For the breaker, start with five failures in a row and a pause of 30 seconds.
- **How does afakt save the memory of a paused machine on Linux?** Freezing the hypervisor process from outside probably prevents it from answering its own API, which is what saves the memory. Recommendation: test it while keeping the freeze as step 2, because it needs nothing from a process that may be hostile. If the save doesn't work then, unfreeze the process after step 5, and have its API pause the machine and save the memory, with a time limit. The guest runs on for a moment, but it has no connection left. Until that's tested, a quarantine on Linux keeps the disks only.
- **What does the watchdog do if its timer was running before a pause?** Recommendation: when its time is over, the guest agent tries to connect one last time before it shuts down. Nobody has tested a running timer across a pause. That has to happen on all three hypervisors before anyone can lift a quarantine.
- **How long does afakt keep forensic data?** Recommendation: until an operator deletes it, with a warning when it takes up much space.
- **Can Hyper-V save the memory of a machine?** [An interface for it](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcssavecomputesystem) exists. One test failed with an access error, and a later one with other rights worked. Recommendation: test it with the service that manages virtual machines, before Windows workers run code that nobody trusts.
