---
type: RFC Page
title: Defenses against a compromised proxy
description: Each defense of today's design that expects a guest to control the workload proxy, with its place and whether it stays, the new text of the requirement, and what two processes still give.
x-afakt-id: 01mb38ej23ekgtm0rnqwvgsmbc
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Compromised proxy, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Defenses against a compromised proxy

This table comes from a search through the architecture, the RFCs, the requirements, the constraints, and the security pages. **Goes** means that a defense only helps after a compromise. **Stays** means that it has another reason, which the last column names.

| | Defense | Where | Then | Reason |
| --- | --- | --- | --- | --- |
| 1 | The goal that a guest gains nothing from a compromise but the sight of its own traffic | [VM hardening](../../engineering/architecture/workloads/vm-hardening.md#goals) | **Changes** | It gets the network and the workload's credentials, but neither a file nor a program |
| 2 | The supervisor checks each connection a second time, and connects | [Network egress](../../engineering/architecture/workloads/network-egress.md#decision-on-the-host), [supervision](../../engineering/architecture/workloads/supervision.md#supervisor-and-proxy), VM hardening, building blocks | **Goes** | The proxy has the one check, and connects |
| 3 | The supervisor resolves names, and keeps the table of virtual addresses | Network egress | **Changes** | The table and the check move to the proxy. The server's resolver answers |
| 4 | The supervisor copies the bytes of each connection through pipes | Supervision, [macOS](../../engineering/architecture/workloads/macos-vmm.md#connection-to-the-guest), [Windows](../../engineering/architecture/workloads/windows-vmm.md#proxy), VM hardening | **Goes** | A hostile proxy could point a passed socket elsewhere. Now it may connect anywhere |
| 5 | The proxy on Windows has its own connection type over pipes | Windows | **Goes** | With a network, ordinary sockets have to work there. That's a [trial](steps.md#trials) |
| 6 | The supervisor encrypts the connection to the server, and the proxy opens the streams in it | [Identity](../../engineering/architecture/workloads/identity.md#certificate-of-a-supervisor), network egress, [VM control API](../../engineering/architecture/workloads/vm-control-api.md#from-the-guest-to-the-server) | **Goes** | Each process has a connection and encrypts it itself |
| 7 | The supervisor has an identity and a certificate at the server | Identity | **Stays** | It gets the credentials with it. The proxy gets a certificate too |
| 8 | The supervisor's own requests use a separate interface | Identity | **Changes** | They go over the supervisor-server connection. A flood on the proxy-server connection then can't hold up a credential that somebody takes back |
| 9 | The server gives a connection no rights beyond its one workload | Identity | **Stays** | A guest that turns the proxy against the server mustn't get to another workload |
| 10 | The server signs each revision of the rules | [Network policies](../../engineering/architecture/workloads/network-policies.md#rules-for-a-running-workload) | **Goes** | The connection's encryption protects them on the way, and the proxy itself applies them |
| 11 | A signed heartbeat each minute | Network policies | **Goes** | It shows a proxy that holds rules back. HTTP/2's `PING` shows a connection that's down |
| 12 | The rules expire after 5 minutes without news | Network policies, [network ingress](../../engineering/architecture/workloads/network-ingress.md#check-on-the-host) | **Stays** | The connection can break. A right that somebody took away must end anyway. The values of credentials get the same limit |
| 13 | The supervisor repeats the server's check of the rules' types | Network policies | **Goes** | The proxy reads them once, and refuses what it can't read |
| 14 | All connections close if an audit receipt is 5 minutes late | Network policies, [writing audit records](../../engineering/architecture/audit/writing.md#a-worker-without-a-connection), the requirement [`audit-silent-server`](../../../../../requirements/supervisor/audit-silent-server.yaml) | **Goes** | It's there for a proxy that passes on rules and holds back records. An alarm remains, with the limit on the file |
| 15 | Audit records go through the proxy, which could hold them back | Writing audit records | **Goes** | The supervisor sends them on the supervisor-server connection |
| 16 | The server signs its receipts | Writing audit records, the requirement [`audit-until-receipt`](../../../../../requirements/supervisor/audit-until-receipt.yaml) | **Changes** | A plain answer over the connection is enough. Records still stay until it arrives |
| 17 | A signing key for each chain of records, and signed checkpoints | [Integrity of the audit log](../../engineering/architecture/audit/integrity.md#checkpoints) | **Changes** | Numbers and fingerprints stay, because a damaged disk or an old backup has to show. The checkpoint loses its signature, and still shows a missing end |
| 18 | A record is on the disk before a connection opens | Writing audit records, the requirement [`audit-before-connection`](../../../../../requirements/supervisor/audit-before-connection.yaml) | **Stays** | A crash must not lose what a workload sent out |
| 19 | The supervisor signs a certificate for each name that the proxy decrypts | [Network credentials](../../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy) | **Changes** | The supervisor still makes the authority, because its certificate belongs in the boot files. The proxy gets the key and signs |
| 20 | The authority's certificate lists its names | Network credentials | **Stays** | A mistake then can't decrypt a site that nobody listed, because programs in the guest refuse it |
| 21 | The launch token goes from the server to the supervisor and on to the proxy | [Agent identity](../../engineering/architecture/agents/identity.md#the-launch-token) | **Stays** | A credential takes the same path. The token says which launch is asking |
| 22 | The server matches each brokered request again | An older RFC-0009, the requirement [`brokered-match-own-record`](../../../../../requirements/server/brokered-match-own-record.yaml) | **Goes** | The proxy matches. The server checks the entry when it gives the value out |
| 23 | The server looks up the name in an entry and calls the site, after a check of its address | An older RFC-0009 | **Goes** | The proxy does, with the same dialer as for everything else |
| 24 | The server reads heads that a guest wrote for any site | An older RFC-0009 | **Goes** | That exposure disappears. Model requests stay |
| 25 | A key for each boot in every brokered request | An older RFC-0009, the requirement [`brokered-boot-key`](../../../../../requirements/server/brokered-boot-key.yaml) | **Goes** | The connection's certificate says the same |
| 26 | No process on the host has a secret of a service | Network credentials, the requirement [`brokered-secret-outside-host`](../../../../../requirements/server/brokered-secret-outside-host.yaml) | **Changes** | It still applies to model accounts and signing keys, and to the key of a GitHub App |
| 27 | Destroy, pause, quarantine, and changes to the lease come only through the control socket | Supervision, VM hardening, [lifecycle](../../engineering/architecture/workloads/lifecycle.md) | **Stays** | They have to work while the proxy hangs or a connection is down |
| 28 | The lease, the time limits, and the quarantine flag are in the supervisor | Supervision, VM hardening | **Stays** | The same. A proxy that hangs can't watch a clock |
| 29 | A destroy waits for nobody | Supervision, VM hardening | **Stays** | The guest and the hypervisor can hang too |
| 30 | A small fixed set of messages between the two processes, with size limits and an hour of random ones as a test | Supervision, VM hardening | **Changes** | The set and the limits stay, because a guest writes the text in a log line or a record. The supervisor no longer treats each message as an attack, and the hour goes |
| 31 | The supervisor picks the file names and limits the sizes | Supervision, VM hardening | **Stays** | The proxy has no files, and the text comes from a guest |
| 32 | The proxy's sandbox, and no virtual machine without it | VM hardening, the pages of the three systems | **Changes** | It's the last line of defense, so it stays. It now allows a [network](processes.md#the-sandbox-on-each-system) |
| 33 | The proxy tests its sandbox at each start on macOS and Windows | macOS, Windows, VM hardening | **Changes** | It tries a file and a program. The tries of addresses go |
| 34 | A hostile program takes the proxy's place in a test on each system | [VM hardening](../../engineering/architecture/workloads/vm-hardening.md#tests) | **Changes** | Files, programs, other processes, and memory stay in it, because the sandbox protects these. Forbidden addresses go |
| 35 | On macOS, the worker kills a proxy that runs on without its supervisor | Supervision, macOS | **Stays** | One that hangs does the same, and it has a network and credentials |
| 36 | The supervisor's own sandbox on macOS allows every outgoing connection | macOS | **Changes** | It needs only the server's address and socket |
| 37 | A quarantine closes the streams one by one, and then the session | [Containment](../../engineering/architecture/workloads/containment.md#quarantine) | **Changes** | Killing the proxy ends them all |
| 38 | The server applies each traffic limit again, in case a supervisor is under attack | Containment | **Changes** | The repeated rates go. The server keeps [what only it can count](denial-of-service.md#limits-in-the-server), such as its memory and the signatures |
| 39 | The supervisor checks a published port and its generation before the proxy opens it | [Network ingress](../../engineering/architecture/workloads/network-ingress.md#check-on-the-host) | **Changes** | The proxy checks it. It guards against late requests |
| 40 | The proxy passes on the guest's word about a process, and the supervisor uses it in the rules | [Process identity](../../engineering/architecture/workloads/process-identity.md#process-information) | **Changes** | The proxy uses it itself. A report still never gives a right, because it comes from the guest |
| 41 | The proxy removes a guest's credentials from requests to afakt's own names | [Identity](../../engineering/architecture/workloads/identity.md#from-the-workload-to-the-server) | **Stays** | The guest is hostile |
| 42 | The process that reads a workload's data has no keys and no network | The requirement [`confined-reader`](../../../../../requirements/supervisor/confined-reader.yaml), approved | **Changes** | [New text](#the-new-requirement) |

**In sum, 13 of the 42 defenses go, 17 change, and 12 stay.** The constraints don't have one, because they're facts about other systems.

## The new requirement

The process that reads a workload's data now needs keys and a network for its work. This text replaces the one in `confined-reader.yaml`:

```yaml
x-afakt-ears:
  system: supervisor
  shall: read a workload's data only in a process that can't open the person's files or start a program
x-afakt-reason: >-
  The program that reads a hostile workload's data is the likeliest way out. It connects
  for the workload and has its credentials, so a guest that takes it over gets those. It
  mustn't get the person's account.
x-afakt-verification:
  file:
    method: test
    level: part
    platforms: [macOS, Linux, Windows]
    shows: A hostile stand-in for the process can't open a file of the person or of another workload.
  program:
    method: test
    level: part
    platforms: [macOS, Linux, Windows]
    shows: It can't start a program.
  process:
    method: test
    level: part
    platforms: [macOS, Linux, Windows]
    shows: It can't read the memory of another process, or the arguments that one started with.
```

The cases `key` and `network` go. **The operator approved the old text, so they have to approve this one before a build relies on it.** They already decided that this process connects to sites and holds the credentials, and that contradicts the old text. Until then, the old text stays in the file.

## Two processes

**The split has three uses even without a compromise:**

- **A crash or a hang stays in one of them.** The proxy reads hostile data all day, so it's the one that hits a bug or its memory limit. The supervisor is still there then. It ends the machine and writes down how the instance ended. It also still answers a `delete`.
- **A flood can't delay the end.** The supervisor doesn't share memory, processors, or a connection with the guest's traffic.
- **The sandbox fits.** The supervisor needs files, the hypervisor, and on Linux another program. One process for both jobs couldn't give those up, and then there would be no last line of defense.

The second process takes [8.5 to 15 MiB of memory](../../engineering/architecture/workloads/supervision.md#supervisor-and-proxy) for each workload. Copying each byte between the two also cost speed. On Linux, uploads ran at 89 instead of 98 MiB/s. That price goes away.
