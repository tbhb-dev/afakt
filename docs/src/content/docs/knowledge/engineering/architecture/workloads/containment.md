---
type: Architecture
title: Containment
description: Limits for a workload with a fault or an attacker in it. Covers resource limits, rate limits, circuit breakers, a block of its network, and quarantine, which cuts it off and keeps the evidence.
x-afakt-id: 01mag7azs2fn4a1n0158nztnmw
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T01:41:43Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T01:41:43Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Containment

A workload can go wrong by accident, like a build that fills the memory or a loop that calls an API without a pause. It can also be hostile. Containment keeps the damage inside, in steps that grow with the problem. Limits apply all the time. Then come breakers and a block of the network, and at the end the **quarantine**, which cuts the workload off from everything and keeps the evidence.

**The host enforces each step, and none needs the guest's help.** Everything that a workload sends or receives goes through its own supervisor and proxy, so one place sees it all. Because each workload has its own pair of processes, a limit for one doesn't slow down another.

[Workload model](model.md) defines the terms.

## Steps

| Step | Trigger | Effect | Ends |
| --- | --- | --- | --- |
| Limit | Always on | More than the limit waits or fails | Never |
| Throttle | A rate over its limit | New traffic waits | When the rate drops |
| Breaker | A destination that keeps failing | New connections to it fail at once | After a pause and one successful try |
| Egress block | Policy, an operator, or a repeated trip | The network is off. Commands still work | When an operator lifts it |
| Quarantine | An operator, policy, or a guest that breaks the protocol three times in 10 minutes | All connections end, in both directions | Never. The workload ends |

Each trip, block, and quarantine makes an audit record with the workload and the launch.

## Resource limits

| Resource | Limit | Enforced by |
| --- | --- | --- |
| CPUs and memory of the guest | The size in the spec | Hypervisor |
| Memory of the hypervisor process | The guest's memory and 256 MiB on Linux (proposed), without swap | cgroup |
| Processes of the hypervisor | 64 on Linux (proposed) | cgroup |
| Memory of the proxy | A fixed limit | cgroup on Linux, a [job object](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) on Windows, and a limit of the system on macOS |
| Threads of the proxy | A limit on Linux only | cgroup |
| Disks | The size of each, from the spec | The virtual disk |
| Free space on the host | `create` refuses below 10 GiB (proposed) | Worker |
| Calls into the guest | 16 at a time, and 16 live commands | Proxy |
| Output of one command | 16 MiB in the guest | Guest |
| Time | `ttl`, `idle_timeout`, and `active_deadline` | Supervisor |

- **Threads on macOS and Windows are an accepted gap.** A proxy under the guest's control can start threads until its memory limit stops it. In tests with 1,000 threads, other programs on the host ran as before.
- **The sum of all limits can be more than the host has.** Disks only take the space they use. The worker looks at the free space before it takes a workload.
- **On Linux, the kernel ends a hypervisor process that goes over its memory limit.** The supervisor and the proxy are in other cgroups, so they stay up and report the reason.

## Traffic limits

| Where | Limit |
| --- | --- |
| The hop | Streams, bytes in flight, and frames per second. [Control API](vm-control-api.md) has the numbers |
| All traffic of a workload | Bytes per second in each direction, new connections per second, open connections, name lookups per second, and packets per second for the User Datagram Protocol (UDP) |
| Destinations | Different ones per minute. A high number looks like a scan |
| One destination | A circuit breaker |
| afakt's own services, such as models | Requests per second, a token budget, and a breaker on errors |
| The host | A fair share for each workload |
| The server | The same limits again for each supervisor link, in case a supervisor is under attack itself |

A token bucket enforces each rate. It allows short bursts and holds the average. More than that waits, and the wait travels back through HTTP/2 flow control until the program in the guest blocks. For UDP, the proxy drops packets instead.

The limits come from the agent profile, and later from policy. A change applies to running workloads.

### Circuit breakers

A breaker stops a workload from hammering a destination that's down.

| State | New connections |
| --- | --- |
| Closed | Go through. Failures in a row count |
| Open | Fail at once, until a pause is over |
| Half open | One goes through as a test. If it works, the breaker closes. If not, it opens again |

- **What counts as a failure:** a connection that fails, resets, or times out, and a failed encryption handshake. Those are visible without decrypting anything.
- **HTTP errors count only for traffic that afakt decrypts anyway,** such as model requests. For those, 5xx and 429 responses count too, and the breaker follows `Retry-After`.
- **For other hosts, policy can mark a destination as `inspect`.** The proxy then decrypts that traffic. It's never on by default, because programs that pin a certificate fail. See [Network policies](network-policies.md).

## Egress block

The block turns the network off and leaves the workload running. An operator can still use `exec` to look around.

- New connections, UDP streams, and name lookups get a `403`.
- Open connections end with a reset.
- `exec`, file transfers, logs, and ports that people opened into the workload go on.

Model requests stop too (proposed), and a launch then fails with an error that says so.

## Quarantine

Quarantine assumes the worst: an attacker controls the guest, root included. It's final for the workload.

![The server tells the worker to quarantine a workload, and the worker tells the supervisor. The supervisor writes the latch and pauses the virtual machine. It refuses connections and closes all streams, while the server revokes the launch. After closing the session with the proxy, it saves memory and disks. At the end, it destroys the virtual machine.](./containment.d2)

1. **Latch.** The supervisor writes to its folder that the workload is in quarantine, and the server writes it to the record. This comes before everything else, so a crash can't undo it.
2. **Pause** the virtual machine through the hypervisor. A guest can't refuse that. The supervisor waits for 500 milliseconds (proposed). After that it skips the save and destroys the machine.
3. **Refuse connections** from this machine, whatever token they present.
4. **Close all streams** to the network and to the server. The server revokes the launch, which ends its model requests.
5. **Close the session** with the guest, without a goodbye message. Open calls fail with the reason `quarantined`.
6. **Save memory and disks** for the investigation. The guest has no part in it.
7. **Destroy** the virtual machine.

- **It never waits for a record.** Each step writes an audit record by itself. If the disk is full, the step still happens.
- **It never uses `shutdown`,** because that asks the guest.
- **It works without the server.** The supervisor can start it, and tells the server afterwards.
- **An operator can keep the machine paused** instead of destroying it. It then uses its memory until somebody ends it.

### Latch

The latch is a small file that only the supervisor writes, and a field in the server's record. Before each accept, the supervisor reads it. A worker or a server that takes over the workload also reads it first.

**Unknown counts as quarantined.** If the supervisor can't read the file, or the file and the record differ, the workload is in quarantine. A mistake in that direction loses a workload. In the other direction, it frees an attacker.

If the proxy crashes while a quarantine starts, a lock in the supervisor puts the two in order. [Supervision](supervision.md) has the rule.

### Evidence

| Kept | Where |
| --- | --- |
| Memory of the guest | On the host, in a folder that only the operator can read (proposed) |
| All disks | The same |
| The journal of calls, frozen at step 4 | The same |
| Logs and audit records | At their usual place |

The memory can contain secrets of the workload. Nobody should mount the disks on a host, because a hostile file system can attack the kernel that reads it. Look at them in another virtual machine.

If the save fails, the destroy happens anyway, and the record says why.

### Afterwards

**A quarantined workload doesn't come back.** Its successor is a new workload, with a new ID and new keys, from the last parked copy of the workspace that an operator considers good. What the attacker wrote before that copy is still in it, so somebody has to choose.

After a false alarm, an operator may want to go on in place. afakt can't do that yet, because the guest needs a new token for the hop, and everything that could deliver one is inside the suspect guest or closed. Until there's an answer, afakt has no command for it.

## When containment itself fails

| Failure | Result |
| --- | --- |
| The supervisor doesn't answer within 1 second | The worker kills it, and the virtual machine ends with it. There's no copy of the memory then |
| The worker is down | The server's request waits. The supervisor's own triggers and time limits still work |
| The pause fails | Destroy, and a record of the reason |
| The supervisor crashes between two steps | The virtual machine ends with it. The next worker finds the latch, and doesn't start anything from this folder |
| On Windows, a pause drops the guest's connection | The supervisor knows that it paused, and doesn't treat this as a crash |

## What it doesn't stop

- **Data that leaves through an allowed connection.** Limits slow that down. A workload with open network access can send what it can read.
- **Lies.** A hostile guest can report a successful test. Only the host's own observations are reliable.
- **An attack on the hypervisor.** The confinement of the host's processes is the next layer. See [Virtual machine hardening](vm-hardening.md).

## In the first iteration

- **The limits on CPU, memory, and disks** are there, with fixed sizes.
- **There's no network,** so traffic limits, breakers, and the block have nothing to do yet.
- **There's no quarantine.** `delete` kills the virtual machine without asking the guest, and also deletes its files.
- **Time limits don't exist** for local workloads.

## Open questions

- **What are the default numbers for traffic and breakers?** Nobody has measured any. Recommendation: start with generous limits that only log. Set real ones after a few weeks of data. For the breaker, start with five failures in a row and a pause of 30 seconds.
- **Can an operator release a workload from quarantine in place?** Recommendation: no, until a safe way to deliver new keys exists. Start a new workload from a good copy.
- **How long does afakt keep the evidence?** Recommendation: until an operator deletes it, with a warning when it takes up much space.
- **Can Hyper-V save the memory of a machine?** [An interface for it](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcssavecomputesystem) exists. One test failed with an access error, and a later one with other rights worked. Recommendation: test it with the service that manages virtual machines, before Windows workers run code that nobody trusts.
