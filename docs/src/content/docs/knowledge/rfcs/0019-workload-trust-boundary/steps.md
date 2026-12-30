---
type: RFC Page
title: Steps from main, and trials
description: The way from today's single process without a sandbox to the split, in eight steps. Also has the trials that have to pass first.
x-afakt-id: 01mb38ej2beqh8wf50smgddn63
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Steps, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps from main, and trials

## What main does today

**One process does both jobs, without a sandbox.** `afakt-workload` starts the virtual machine and reads the guest's messages. It looks names up, checks the addresses, and connects. For a workload with a model profile, it ends the encrypted session of `llm.afakt.internal` and sends the request to the server's Unix socket, without encryption. The server believes the workload's ID in a header. Nobody has built `credentials`, network rules, or audit records of connections. On Linux, CI attacks the sandbox of the hypervisor process, and [no test has a hostile guest](../../engineering/security/threats/host-process-takeover.md#residual).

**Much of the code can move without a change.** The parts are packages of their own already, and `internal/bootstrap/workload` connects them. A second program can connect the same packages.

## The first build run comes first

**The first real build run uses today's `main`.** It doesn't wait for any of these steps, and they may not change the code that it uses before it has passed. Until the sandbox exists, the advice stays the same: run only code in a workload that you'd accept in your own account.

## The steps

Each step replaces the old way in one change, and removes the old code. Between two steps, `main` may fail.

| | Step | Needs | Done when |
| --- | --- | --- | --- |
| 1 | **The split for macOS and Linux.** A new program, `afakt-workload-proxy`, gets the guest's connection and the socket to the server from the supervisor. The packages for the guest connection, the dialer, and the model endpoint move over to it | The first build run, and T1 | Every test of a real guest passes. When a test kills the proxy, the workload ends within 1 second. The rules for imports refuse a reader of guest data in the supervisor |
| 2 | **The sandbox for both systems,** with the hostile program in CI. The supervisor sends the [networks and name servers](processes.md#information-from-the-supervisor), and the list of authorities goes into the program. The first tests of the [tricks](tricks.md) that `main` can already run, rows 1 to 3, 13, and 14 | 1, T2, T3 | The [list of attacks](../../engineering/architecture/workloads/vm-hardening.md#tests) fails, apart from the known gaps. R1 goes from Critical to High |
| 3 | **The encrypted link.** The server signs a certificate for each instance. The ID in the header goes | The first build run | A request without a certificate, or with one of an ended instance, gets nothing |
| 4 | **Brokering in the proxy.** That's the matcher with the grants, and the table of hosts. The first kinds are `http`, `githubPersonalAccessToken`, and `githubAppInstallationToken`. The clone of a `git` volume follows with the volumes | 3, T4, T5 | Rows 4 to 12 of the tricks fail for a hostile guest. A private repository clones, and the server's traffic doesn't grow with its size |
| 5 | **Name lookups through the proxy.** The guest passes on whole DNS messages, and the proxy sends them to the computer's name servers | 1 | A name that doesn't exist fails at the lookup, and no longer at the connection. Row 15 passes |
| 6 | **The resolver in the server** | 3, 5 | For a workload with a server, its own computer doesn't send a DNS query |
| 7 | **Network rules and audit records in the proxy** | 3, and their own designs | An allowlist refuses everything else, also at a brokered host |
| 8 | **Windows,** with the split, the sandbox, and the same tests | 2, T6 | As in steps 1 and 2 |

- **Steps 1 and 2 bring safety, and 3 and 4 bring private clones.** They don't depend on each other. If private clones are urgent, start with 3 and 4.
- **Before step 2, a token in memory adds little to lose.** Whoever takes over the process has the user's account already. Until then, use only tokens from a GitHub App anyway.
- **`gitPush` and `gitSigning`** wait for [snapshots](../0009-credential-brokering/signing.md#in-a-workflow), as before.
- **An agent that nobody watches** runs only on a system whose hostile test has passed, as before.

## Trials

Each point here is open until its trial passes. Nobody has run one for this RFC.

| | Question | How | Pass mark | Blocks |
| --- | --- | --- | --- | --- |
| T1 | Can the proxy use the guest's connection from the supervisor on macOS and Linux, and does its end cut everything? | A real guest downloads 1 GiB. The test kills the proxy in the middle, 20 times on each system | At least 95% of the speed of one process. In 20 of 20 tries, the site sees the end within 1 second, and no virtual machine stays | Step 1 |
| T2 | Does a Go program work in the macOS profile with outgoing IP, but not to the computer itself? | The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) with two more lines. Connect over TCP and UDP to a public address, a neighbor, the computer's own addresses, a Unix socket, and a local name server. Repeat it in a signed release | Public addresses work. The computer itself fails in every form, apart from port 53 if a local name server needs it | Step 2 |
| T3 | Does the Linux filter still hold with `socket` and `connect`, and what do the port rules cost? | The hostile program, with the calls in [the table](processes.md#the-sandbox-on-each-system). Then add a Landlock rule for each TCP port except those of afakt's services | No Unix, `netlink`, or `vsock` socket, and no `io_uring`. The start takes at most 150 milliseconds longer, and the port of Temporal fails | Step 2. If only the time fails, the port rules stay out, and the gap goes on the list of known ones |
| T4 | How fast is a clone that the proxy decrypts? | A repository with 1 GiB of history, once directly, once through the proxy, and then with eight clones at a time | At most 1.5 times as long as a direct one, and less than 256 MiB of memory for the proxy | Step 4 |
| T5 | Do sites pass with the built-in list of authorities? | Connect to GitHub, npm, PyPI, crates.io, the Go proxy, and Docker Hub on each system | Each site passes | Step 4 |
| T6 | Does the same design work on Windows? | Hand a Hyper-V socket to a process in the sandbox, with `internetClient`. Use ordinary sockets there, look a name up, and try loopback and a neighbor | The guest's connection works, and so do public addresses. Loopback and the neighbor fail. The Host Compute Service still refuses the proxy | Step 8 |
| T7 | Does Go's HTTP/2 client withstand a hostile server? | The [forms of flood](../../engineering/security/controls/guest-message-limits.md) that the host's server refuses today, with the sides swapped | Memory stays below 256 MiB, and the session ends within 1 second | The guest's HTTP API |
| T8 | Does taking a credential back end a running clone? | Remove an entry in the middle of a clone. Repeat it with the link cut | Within 1 second with the link, and within 5 minutes and 10 seconds without it | Step 4 |
| T9 | Does the link come back? | Restart the server 20 times, and let a laptop sleep for longer than a certificate lasts | A new link within 5 seconds after the server is ready, each time | Step 3 |

**If T6 fails at the handover,** Windows would need the supervisor to copy the bytes of the guest's one connection. That departs from what the operator decided, so it's a question for them then, and not a way that this RFC opens.

These trials take over what [RFC-0009](../0009-credential-brokering/trials.md#unknowns) still wants to know about programs, certificates, and the real GitHub. T4 replaces its measurement of a clone through the server.
