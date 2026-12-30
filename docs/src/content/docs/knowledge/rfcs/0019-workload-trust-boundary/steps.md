---
type: RFC Page
title: Steps and trials
description: The shortest path from one process without a sandbox to the new boundary, which starts after the first real build run. Each open point has a trial with a pass mark.
x-afakt-id: 01mb38ej2beqh8wf50smgddn63
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Steps, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps and trials

## What main does today

**One process does both jobs, without a sandbox.** `afakt-workload` starts the virtual machine and reads the guest's messages. It looks names up, checks the addresses, and connects. For a workload with a model profile, it ends the encrypted session of `llm.afakt.internal` and sends the request to the server's Unix socket, without encryption. The server believes the workload's ID in a header. Nobody has built `credentials`, network rules, or audit records of connections. On Linux, CI attacks the sandbox of the hypervisor process, and [no test has a hostile guest](../../engineering/security/threats/host-process-takeover.md#residual).

**Much of the code can move without a change.** The parts are packages of their own already, and `internal/bootstrap/workload` connects them. A second program can connect the same packages.

## The first build run comes first

**The first real build run uses today's `main`.** It doesn't wait for any of these steps, and they may not change the code that it uses before it has passed. Until the sandbox exists, the advice stays the same: run only code in a workload that you'd accept in your own account.

## The steps

Each step replaces the old way in one change, and removes the old code. Between two steps, `main` may fail.

| | Step | Needs | Done when |
| --- | --- | --- | --- |
| 1 | **A hostile guest in CI,** with [the limits](floods.md#limits-of-a-workload) that `main` lacks: 64 new connections a second counted on the host, and 2 processors. It tries the floods, and [tricks](tricks.md) 1 to 3 | The first build run, and T1 | The [flood test](floods.md#test) passes on macOS and Linux, and no private listener sees a connection |
| 2 | **The split for macOS and Linux.** A new program, `afakt-workload-proxy`, gets the guest's connection and the socket to the server from the supervisor. The packages for the guest connection, the dialer, and the model endpoint move over to it | The first build run, and T2 | Every test of a real guest passes. When a test kills the proxy, the workload ends within 1 second. The rules for imports refuse a reader of guest data in the supervisor |
| 3 | **The sandbox for both systems,** with the hostile program in CI. The supervisor sends the [networks and name servers](processes.md#information-from-the-supervisor), and the list of authorities goes into the program | 2, T3 | The hostile program can't open a file or start a program. R1 goes from Critical to High |
| 4 | **The encrypted links.** The server signs the certificates of each instance. The ID in the header goes | 2 | A request without a certificate, or with one of an ended instance, gets nothing |
| 5 | **Brokering.** The server sends the values on the supervisor's link, and the proxy has the matcher and the table of hosts. The first kinds are `http`, `githubPersonalAccessToken`, and `githubAppInstallationToken`. The clone of a `git` volume follows with the volumes | 3, 4, T4, T5 | Tricks 4 to 14 fail for a hostile guest. A private repository clones, and the server's traffic doesn't grow with its size |
| 6 | **Name lookups through the proxy.** The guest passes on whole DNS messages, and the proxy sends them to the computer's name servers | 2 | A name that doesn't exist fails at the lookup, and no longer at the connection. Trick 15 fails |
| 7 | **The resolver in the server** | 4, 6 | For a workload with a server, its own computer doesn't send a DNS query |
| 8 | **Network rules and audit records in the proxy** | 4, and their own designs | A list of allowed destinations refuses everything else, also at a brokered host |
| 9 | **Windows,** with the split, the sandbox, and the same tests | 3, T6 | As in steps 1 to 3 |

- **Private clones need steps 2 to 5.** Step 1 can run beside them, and so can 6.
- **The sandbox comes before the first credential.** Without it, a guest that takes the process over has the user's account, and a token there would be one more thing to lose.
- **`gitPush` and `gitSigning`** wait for [snapshots](../0009-credential-brokering/signing.md#in-a-workflow), as before.
- **An agent that nobody watches** runs only on a system whose hostile test has passed, as before.

## Trials

Each point here is open until its trial passes. Nobody has run one for this RFC.

| | Question | How | Pass mark | Blocks |
| --- | --- | --- | --- | --- |
| T1 | Are 2 processors enough for the proxy, and does a flood stay in its workload? | Download 1 GiB over one connection, and then over 64. Repeat both without the limit. Then the [flood test](floods.md#test) | At least 80% of the speed without the limit. The marks of the flood test | Step 1. If only the speed fails, try 4 |
| T2 | Can the proxy use the guest's connection from the supervisor on macOS and Linux, and does its end cut everything? | A real guest downloads 1 GiB. The test kills the proxy in the middle, 20 times on each system | At least 95% of the speed of one process. In 20 of 20 tries, the site sees the end within 1 second, and no virtual machine stays | Step 2 |
| T3 | Can a Go program connect from the sandbox on macOS and Linux, without a way to open a file or start a program? | The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) and the filter with the new lines. Connect over TCP and UDP to a public address and to a name server. Then the hostile program tries a file and another program. It also tries a Unix socket and `io_uring`. Repeat it in a signed release | Every connection works, and every try of the hostile program fails | Step 3 |
| T4 | How fast is a clone that the proxy decrypts? | A repository with 1 GiB of history, once directly, once through the proxy, and then with eight clones at a time | At most 1.5 times as long as a direct one, and less than 256 MiB of memory for the proxy | Step 5 |
| T5 | Do sites pass with the built-in list of authorities? | Connect to GitHub, npm, PyPI, crates.io, the Go proxy, and Docker Hub on each system | Each site passes | Step 5 |
| T6 | Does the same design work on Windows? | Hand a Hyper-V socket to a process in the sandbox, with the two capabilities. Use ordinary sockets there, and look a name up. Then the hostile program | The guest's connection works, and so do addresses outside. The hostile program can't open a file, start a program, or use the Host Compute Service | Step 9 |
| T7 | Does Go's HTTP/2 client withstand a hostile server? | The [forms of flood](../../engineering/security/controls/guest-message-limits.md) that the host's server refuses today, with the sides swapped, and [the two holes of this year](ranking.md#evidence-for-the-guess) | Memory stays below 256 MiB, and the session ends within 1 second | The guest's HTTP API |
| T8 | Does taking a credential back end a running clone? | Remove an entry in the middle of a clone. Repeat it with the link cut | Within 1 second with the link, and within 5 minutes and 10 seconds without it | Step 5 |
| T9 | Do the links come back? | Restart the server 20 times, and let a laptop sleep for longer than a certificate lasts | Within 5 seconds after the server is ready, both links are back with the values, each time | Step 4 |
| T10 | Is a value left anywhere on the computer? | After clones and a rotation with made-up secrets, search the files, logs, arguments, environments, and the pipe's log of both processes, and the memory of the supervisor | Nothing in a file, a log, an argument, or an environment. For the supervisor's memory, the trial only reports what it finds | Step 5, apart from the memory |

**If T6 fails at the handover,** Windows would need the supervisor to copy the bytes of the guest's one connection. That departs from what the operator decided, so it's a question for them then, and not a way that this RFC opens.

These trials take over what [RFC-0009](../0009-credential-brokering/trials.md#unknowns) still wants to know about programs, certificates, and the real GitHub. T4 doesn't decide who adds a credential. It only finds a slow proxy.
