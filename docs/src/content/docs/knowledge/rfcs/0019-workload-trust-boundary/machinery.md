---
type: RFC Page
title: Machinery for a hostile proxy
description: Each piece of today's design that expects a guest to control the workload proxy, with its place and its fate.
x-afakt-id: 01mb38ej23ekgtm0rnqwvgsmbc
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Machinery, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Machinery for a hostile proxy

This table comes from a search through the architecture, the RFCs, the requirements, the constraints, and the security pages. **Stays** means that a piece has a reason besides a hostile proxy, and the last column names it.

| | Piece | Where | Fate | Reason |
| --- | --- | --- | --- | --- |
| 1 | The supervisor checks each connection a second time, and connects | [Network egress](../../engineering/architecture/workloads/network-egress.md#decision-on-the-host), [supervision](../../engineering/architecture/workloads/supervision.md#supervisor-and-proxy), [VM hardening](../../engineering/architecture/workloads/vm-hardening.md#goals), building blocks | **Goes** | The proxy has the one check, and connects |
| 2 | The supervisor resolves names, and keeps the table of virtual addresses | Network egress | **Changes** | The table and the check move to the proxy. The server's resolver answers |
| 3 | The supervisor copies the bytes of each connection through pipes | Supervision, [macOS](../../engineering/architecture/workloads/macos-vmm.md#connection-to-the-guest), [Windows](../../engineering/architecture/workloads/windows-vmm.md#proxy), VM hardening | **Goes** | A hostile proxy could point a passed socket elsewhere. Now it may connect anywhere |
| 4 | The proxy on Windows has its own connection type over pipes | Windows | **Goes** | With a network, ordinary sockets have to work there. That's a [trial](steps.md#trials) |
| 5 | The supervisor encrypts the link, and the proxy opens the streams in it | [Identity](../../engineering/architecture/workloads/identity.md#certificate-of-a-supervisor), network egress, [VM control API](../../engineering/architecture/workloads/vm-control-api.md#from-the-guest-to-the-server) | **Goes** | One process does both |
| 6 | The supervisor has an identity and a certificate at the server | Identity | **Changes** | They belong to the proxy. The supervisor talks to the worker only |
| 7 | An interface of its own on the link for requests of the supervisor | Identity | **Goes** | The supervisor sends none |
| 8 | The server gives a link no rights beyond its one workload | Identity | **Stays** | A trick that turns the proxy against the server mustn't get to another workload |
| 9 | The server signs each revision of the rules | [Network policies](../../engineering/architecture/workloads/network-policies.md#rules-for-a-running-workload) | **Goes** | The link's encryption protects them on the way, and the proxy itself applies them |
| 10 | A signed heartbeat each minute | Network policies | **Changes** | It's a plain message |
| 11 | The rules expire after 5 minutes without news | Network policies, [network ingress](../../engineering/architecture/workloads/network-ingress.md#check-on-the-host) | **Stays** | The link can break. A right that somebody took away must end anyway. Credentials get the same limit |
| 12 | The supervisor repeats the server's check of the rules' types | Network policies | **Changes** | The proxy checks them once when it loads them, because a server of another version could send something else |
| 13 | All connections close if an audit receipt is 5 minutes late | Network policies, [writing audit records](../../engineering/architecture/audit/writing.md#a-worker-without-a-connection), the requirement [`audit-silent-server`](../../../../../requirements/supervisor/audit-silent-server.yaml) | **Goes** | It's there for a proxy that passes on rules and holds back records. An alarm remains, with the limit on the file |
| 14 | The server signs its receipts | Writing audit records, the requirement [`audit-until-receipt`](../../../../../requirements/supervisor/audit-until-receipt.yaml) | **Changes** | A plain answer over the link is enough. Records still stay until it arrives |
| 15 | A signing key for each chain of records, and signed checkpoints | [Integrity of the audit log](../../engineering/architecture/audit/integrity.md#checkpoints) | **Changes** | Numbers and fingerprints stay, because a damaged disk or an old backup has to show. The checkpoint loses only its signature. It still shows a missing end |
| 16 | A record is on the disk before a connection opens | Writing audit records, the requirement [`audit-before-connection`](../../../../../requirements/supervisor/audit-before-connection.yaml) | **Stays** | A crash must not lose what a workload sent out. The proxy writes the content, and the supervisor stores it |
| 17 | The supervisor signs a certificate for each name that the proxy decrypts | [Network credentials](../../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy) | **Goes** | The proxy makes the authority and keeps its key |
| 18 | The authority's certificate lists its names | Network credentials | **Stays** | A mistake then can't decrypt a host that nobody listed, because programs in the guest refuse it |
| 19 | The launch token goes from the server to the supervisor and on to the proxy | [Agent identity](../../engineering/architecture/agents/identity.md#the-launch-token) | **Changes** | The proxy gets it over the link. The token itself stays, because it says which launch is asking |
| 20 | The server matches each brokered request again | [RFC-0009](../0009-credential-brokering/proxy.md#who-adds-the-credential), the requirement [`brokered-match-own-record`](../../../../../requirements/server/brokered-match-own-record.yaml) | **Goes** | The proxy matches. The server checks the entry when it gives the value |
| 21 | The server resolves a brokered host and calls it, after a check of its address | RFC-0009 | **Goes** | The proxy does, with the same dialer as for everything else |
| 22 | The server reads heads that a guest wrote for any site | [RFC-0009](../0009-credential-brokering/security.md#the-servers-parser) | **Goes** | That exposure disappears. Model requests stay |
| 23 | A key for each boot in every brokered request | RFC-0009, the requirement [`brokered-boot-key`](../../../../../requirements/server/brokered-boot-key.yaml) | **Changes** | The link's certificate says the same |
| 24 | No process on a workload's computer has a secret of a service | Network credentials, the requirement [`brokered-secret-outside-host`](../../../../../requirements/server/brokered-secret-outside-host.yaml) | **Changes** | It still applies to model accounts and signing keys, and to the key of a GitHub App |
| 25 | Destroy, pause, quarantine, and changes to the lease come only through the control socket | Supervision, VM hardening, [lifecycle](../../engineering/architecture/workloads/lifecycle.md) | **Stays** | They have to work while the proxy hangs or the link is down |
| 26 | The lease, the time limits, and the quarantine flag are in the supervisor | Supervision, VM hardening | **Stays** | The same. A proxy that hangs can't watch a clock |
| 27 | A destroy waits for nobody | Supervision, VM hardening | **Stays** | The guest and the hypervisor can hang too |
| 28 | A small fixed set of messages between the two processes, which has size limits and a fuzz test | Supervision, VM hardening | **Stays** | The pipe is a part of the sandbox. Without limits, it would be the way out. The set changes |
| 29 | The supervisor picks the file names and limits the sizes | Supervision, VM hardening | **Stays** | The sandbox has no files |
| 30 | The proxy's sandbox, and no virtual machine without it | VM hardening, the pages of the three systems | **Stays,** and changes | It's the one backstop. It now allows a [network](processes.md#the-sandbox-on-each-system) |
| 31 | The proxy tests its sandbox at each start on macOS and Windows | macOS, Windows, VM hardening | **Changes** | A connection to the computer itself still has to fail. A test on public addresses goes |
| 32 | A hostile program takes the proxy's place in a test on each system | [VM hardening](../../engineering/architecture/workloads/vm-hardening.md#tests) | **Changes** | Files, programs, other processes, and limits stay in it. Forbidden addresses go, apart from the computer itself where a system can refuse it |
| 33 | On macOS, the worker kills a proxy that runs on without its supervisor | Supervision, macOS | **Stays** | One that hangs does the same, and it now has a network |
| 34 | The supervisor's own sandbox on macOS allows every outgoing connection | macOS | **Changes** | It needs only the server's address and socket |
| 35 | A quarantine closes the streams one by one, and then the session | [Containment](../../engineering/architecture/workloads/containment.md#quarantine) | **Changes** | Killing the proxy ends them all |
| 36 | The server applies the traffic limits again, in case a supervisor is under attack | Containment | **Stays** | One workload mustn't take the whole server from the others |
| 37 | The supervisor checks a published port and its generation before the proxy opens it | [Network ingress](../../engineering/architecture/workloads/network-ingress.md#check-on-the-host) | **Changes** | The proxy checks it. It guards against late requests |
| 38 | The proxy passes on the guest's word about a process, and the supervisor uses it in the rules | [Process identity](../../engineering/architecture/workloads/process-identity.md#process-information) | **Changes** | The proxy uses it itself. A report still never gives a right, because it comes from the guest |
| 39 | The proxy removes a guest's credentials from requests to afakt's own names | [Identity](../../engineering/architecture/workloads/identity.md#from-the-workload-to-the-server) | **Stays** | The guest is hostile |
| 40 | The process that reads a workload's data has no network | The requirement [`confined-reader`](../../../../../requirements/supervisor/confined-reader.yaml), approved | **Changes** | It has no files and no programs. The operator's ruling of 2026-12-30 replaces the rest |

**In sum, 11 of the 40 pieces go, 16 change, and 13 stay.** The constraints don't have such a piece, because they're facts about other systems. Some of them now matter for the sandbox on Linux. Landlock [doesn't know addresses](../../../../../constraints/landlock-no-addresses.yaml) and needs [one rule for each port](../../../../../constraints/landlock-single-ports.yaml). Its limits also [depend on the kernel's age](../../../../../constraints/landlock-versions.yaml).

## The cost of the pieces that go

**Copying had a price that nobody has fully measured.** On Linux, uploads ran at [89 instead of 98 MiB/s](../../engineering/architecture/workloads/supervision.md#supervisor-and-proxy), and a measurement of the CPU time with 100 streams was still open. Neither matters now. The second process still takes 8.5 to 15 MiB of memory for each workload.

**The closing after 5 minutes was a risk of its own.** A full disk or a bug in the server's log would have ended the network of every workload, although nobody attacked anything.
