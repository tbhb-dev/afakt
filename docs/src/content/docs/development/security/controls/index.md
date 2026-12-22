---
type: Security Design
title: afakt security controls
sidebar:
  label: Overview
  order: 0
description: The controls in afakt's destination design, grouped by what they protect, each linked to the host guarantees and threats it answers.
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
---

# afakt security controls

Each row links a control to the [host guarantees](../threat-model/04-trust-boundaries.md#host-guarantees) (G1 and up) it upholds. It also links the [threats](../threat-model/06-threat-register.md) (R1 and up) and [threat actors](../threat-model/03-threat-actors.md) (TA1 and up) it answers. A control counts against a hostile guest if it runs on the host side of the microVM, and not otherwise. The last table covers hardening inside the guest on its own, because no guarantee rests on it.

## Isolation

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C1 | **One microVM per workload, with no network interface on any operating system.** Every byte leaves through the workload's own `afakt-workload` on the host | G4, G8 | R3, R8, TA1, TA2 |
| C2 | **The guest is untrusted, root included.** No host guarantee rests on anything inside it. Guest claims, such as process identity, can narrow access but never widen it | G10, G12 | TA1, TA2 |
| C3 | **Hostile data stays data.** No host mounts or parses a disk a guest wrote, and caps apply as the host reads | G6, G7, G13 | TA1, TA2 |

## Credentials

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C4 | **No real credential in a guest.** The model gateway and the Model Context Protocol (MCP) gateway add credentials on the host side. The guest gets harness tokens that grant nothing, and per-agent key placeholders | G1 | R3, TA1 |
| C5 | **A spend cap per API key.** The gateway refuses requests past the cap | | R2, TA3 |
| C6 | **No log contains a credential.** An echo check runs on each response, and the gateway redacts a key's masked form from provider error bodies | G1 | R3 |
| C7 | **The forge write token stays on the server.** The committer alone uses it, after a run. The guest gets a broker that can read one repository while the host allows it. The supervisor stores the broker's read token | G1, G5 | TA1, TA7 |
| C8 | **Secrets enter solely through the server's Unix socket**, as the operator's OS user | | TA4 |
| C9 | **The server stores disk keys encrypted under its key-encrypting key.** A parked disk leaves a host encrypted, with its key on the server. Workers refuse core dumps and require encrypted or no swap | G9 | TA1 |

## Identity and entitlements

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C10 | **The server authenticates the principal behind each request,** and the policy engine authorizes it. Identity comes from the server's records and the link, never from the guest | G2, G3 | R1, R6, TA4 |
| C11 | **An agent records who it acts for when it's created,** and that never changes | G16 | R1 |
| C12 | **The server fixes an agent's entitlements when it creates the agent.** Each check refuses what either that snapshot or the current policy refuses. Later changes can narrow them but never widen them. Revoking an agent revokes its launches too | G16 | R4, R5, R6, TA1 |
| C13 | **An approval is a record bound to the exact action,** checked by the server when the action runs | G10 | R4, R6, TA1 |
| C14 | **One principal per guest boot.** A different agent needs a new boot, with new guest-link credentials, and the server refuses an older boot's streams before the new one gets any access | G15 | TA1 |
| C15 | **A guest calls the REST API solely through the API proxy.** The supervisor link adds the identity on the host side, the guest doesn't store an API credential, and the server authorizes each request by the agent's entitlements, never falling back to an infrastructure identity | G1, G2, G3 | R6, TA1 |

## Egress

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C16 | **The policy engine decides every egress connection and DNS name** after a fixed deny list the guest can't change. The list blocks host, link-local and internal addresses | G4 | TA1, TA2 |
| C17 | **The fixed deny list applies to MCP upstreams too.** The gateway pins each origin and doesn't follow redirects | G4 | TA1 |

## Limits

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C18 | **Per-agent limits at the gateways,** on requests and tokens, and on concurrent streams | G13 | R2, TA3 |
| C19 | **Host-side caps and deadlines** on guest-link streams, messages, outputs and disks, and a launch timeout | G7, G13 | TA3 |
| C20 | **Per-principal API rate limits,** tighter for agents | | TA3, TA4 |

## Containment

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C21 | **Quarantine and sever.** The host cuts a workload's links whatever the guest does, and an unknown state counts as quarantined. The supervisor sets the quarantine latch before it does anything else | G11 | R5, R12, TA1 |

## Audit

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C22 | **The audit ledger** records every grant, egress decision and credential use before it takes effect. The ledger appends entries without editing them, and chains them by hash | | R1 |

## Integrity of output

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C23 | **The committer makes each commit that leaves,** applying the guest's patch to its own mirror at the recorded start commit. A byte cap and path checks apply | G5 | TA1, TA7 |
| C24 | **A reviewer agent posts a review against the head it judged and no other,** and a separate reviewer agent judges each change | | TA1 |

## Supply chain

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C25 | **Workers boot verified images and refuse others.** CI signs each guest image at release. Workspace images attach by recorded digest, and a utility guest converts untrusted layers | G14 | TA2 |
| C26 | **Hosts update to verified releases and refuse others,** checking the release signature before switching. An administrator installs the Windows VM service from a verified release, and it never updates itself | | R10, TA2, TA7 |
| C27 | **By default, the server refuses harness settings from a repository,** and a repository profile can't grant itself more than its catalog entry | | TA2 |

## Host processes

These controls assume that a guest has already taken over a host process that handles its input.

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C28 | **The code that reads guest data runs apart from the code with authority.** The workload proxy reads everything the guest sends. The supervisor stores the keys and controls the virtual machine, and it doesn't parse guest data. Each credential in the workload proxy stops working when its workload ends. A message outside their small protocol ends the workload | G13, G17 | R7, TA1, TA2 |
| C29 | **The workload proxy has no rights of its own.** It can't open a file, a socket or a program, and it has a memory limit. If it can't lock itself down, the virtual machine doesn't start | G13, G17 | R7, TA1, TA2 |
| C30 | **The supervisor makes every connection.** It applies the deny list, resolves the name, dials, and copies bytes. The workload proxy never gets a real socket | G4, G17 | R7, TA1 |
| C31 | **Confinement around every VMM,** limiting it to its own workload's files. It can't use the network or start another program. On Linux, this works without root | G17 | R8, R9, TA1, TA2 |
| C32 | **A random control key per workload.** Each caller on the control socket proves it has the key. The VMM and the workload proxy can't read it | G17 | R8, R9, TA5 |
| C33 | **A Windows VM service with a small interface.** It checks the caller before reading, accepts a verb, a workload ID and a memory size, and picks every path and setting itself. One supervisor can't control another's virtual machine, and every request gets a log line | G17 | R10, TA1 |
| C34 | **Tested confinement.** The workload proxy tests its own limits at start. In CI, a hostile program tries the full list of attacks on every supported operating system version. A failure stops workloads, and afakt doesn't fall back to a weaker mode | G17 | R11, TA1 |
| C35 | **Destroying a virtual machine doesn't depend on its guest.** The supervisor destroys or pauses the virtual machine without asking the guest, and the worker stops a supervisor that doesn't answer within a second | G11 | R12, TA1, TA3 |
| C36 | **One guest connection at a time.** The guest dials again after a lost session or an agent restart. The host accepts a new connection only with the workload's own proof, and limits how often a guest may dial. It refuses each new connection from a quarantined workload | G13 | R12, TA1, TA3 |

## Inference

| ID | Control | Upholds | Answers |
| --- | --- | --- | --- |
| C37 | **Inference servers answer the afakt server alone.** Provider keys and authorization decisions remain on the server | | R13, TA4 |
| C38 | **Pinned model files with checked hashes.** Before it serves, every model has to pass a test with known inputs | | R13, TA2 |

## Hardening inside the guest

These keep an agent from damaging its own run by accident and slow or expose a malicious one. None holds against root in the VM, so none upholds a guarantee.

| ID | Control | Answers |
| --- | --- | --- |
| H1 | **Kernel access rules on every task,** limiting writes, connects and signals to what the task needs | TA3, and TA1 without root |
| H2 | **A system call filter,** blocking nested user namespaces and asynchronous I/O rings | TA3 |
| H3 | **Process cleanup at task end,** killing every process the finished task started | TA3 |
