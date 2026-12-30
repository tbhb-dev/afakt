---
type: RFC Page
title: Steps and trials
description: In the first version, an agent calls GitHub's API with a brokered token. Everything else follows in later steps, each with its own trials.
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

## The first version

> An agent in a workload calls GitHub's API with a brokered personal access token.

The workload has an `llmProfile` and one entry of the kind `githubPersonalAccessToken`. Its model requests go through the server. When the agent calls `https://api.github.com`, the proxy adds the token. **It never gets to the guest or into a log.**

This start is the operator's decision.

**Parts:**

1. **Two processes.** `afakt-workload` runs the virtual machine. It hands the guest's connection to `afakt-workload-proxy`, which reads the guest and connects to sites.
2. **The value's way.** The server gives it to the supervisor over its Unix socket on the same computer, and the supervisor passes it to the proxy through a private pipe.
3. **One brokered host,** `api.github.com`. The proxy ends the encrypted session there and writes `Authorization: Bearer` with the token. Every other connection goes through unread, apart from the one for the model.
4. **Model requests,** which the proxy passes on to the server.

### Pass mark

An agent on Linux and one on macOS each get an answer that GitHub gives only with the token.

One test uses a made-up token against a stand-in for GitHub. It sends one request that works, and then one that fails. After that, it searches for the token and doesn't find it:

| Where | What |
| --- | --- |
| In the guest | The environment, the files, and the answers |
| On the computer | Arguments and environments of the processes, the workload's folder, and the logs of the server, supervisor, and proxy |
| In the databases of the server and of Temporal | Every record, apart from the encrypted secret itself |

### Rules for the value

- **A value never goes through Temporal,** as the input or result of a workflow or an activity, because Temporal stores both.
- **The proxy passes only model requests on to the server.** A request for values from the guest fails.
- **The names have to agree.** The guest connects to `api.github.com`, and the handshake and `Host` say the same. [Otherwise](../0009-credential-brokering/requests.md#decrypted-connections), the request fails. It doesn't go on without the token.
- **The proxy looks the host up itself,** so an address from the guest doesn't count. It checks the site's certificate for that name, and never follows a redirect.
- **The token replaces the guest's own `Authorization` header,** if a program sent one.

### Gaps

**The later steps close these gaps.** Without a sandbox, a guest that takes the proxy over has the rights of the user's account. A guest can also flood the host. If somebody takes a token back in afakt, a running workload keeps it.

**The request for the values lists the secrets by name,** because the server has no record of a workload that starts with `--local`. Any program of the user's account can use that socket and get a stored GitHub token. A guest can't. In the security model, [the user's own programs aren't attackers](../../engineering/security/assumptions/trusted-computers.md). Once the server has a record of each workload, it answers [from that record](../../../../../requirements/server/brokered-match-own-record.yaml) only.

**The supervisor still reads answers from the guest.** It starts the containers through the proxy, which passes its calls and their answers on. While neither process has a sandbox, that doesn't make a takeover worse. Before the proxy gets one, it has to [start the containers itself](processes.md).

For now, run only code in a workload that you'd accept in your own account. Use a token with only the rights that the work needs, and with an end date.

## The steps

Each later step replaces the old way in one change, and removes the old code. **Only the column Needs fixes an order.** The operator picks what comes next.

| Step | Needs | Done when |
| --- | --- | --- |
| **The first version** | | [As above](#the-first-version) |
| **The sandbox** for Linux and macOS, with the hostile program in CI. The proxy starts and watches the containers, and the supervisor reads nothing from the guest anymore. The supervisor sends the [networks and name servers](processes.md#information-from-the-supervisor), and the list of authorities goes into the program | The first version, and its trial | The hostile program can't open a file or start a program. R1 goes from Critical to High |
| **Flood limits,** with a hostile guest in CI. That's the frame counter and the [limits for each workload](floods.md#limits-of-a-workload) | The first version | The [flood test](floods.md#test) passes on macOS and Linux |
| **Refused addresses,** checked in the proxy, with [tricks](tricks.md) 1 to 3 in the test | The first version | No private listener sees a connection |
| **Values from the server's own record,** without names in the request | The first version, and workloads in the server's database | A request for a secret that the workload's record doesn't name fails |
| **Renewal and withdrawal** of a value, with the limit of 5 minutes without the server, and an audit record for each value | The first version | A removed entry ends a running request within 1 second |
| **More kinds:** `http`, reading with Git, and `githubAppInstallationToken`. The clone of a `git` volume follows with the volumes | Renewal, and the trials of a clone and of sites | Tricks 4 to 14 fail for a hostile guest. A private repository clones, and the server's traffic doesn't grow with its size |
| **The encrypted links.** The server signs the certificates of each instance. The ID in the header goes | The first version | A request without a certificate, or with one of an ended instance, gets nothing. Workers on other hosts can have `credentials` |
| **Name lookups through the proxy.** The guest passes on whole DNS messages, and the proxy sends them to the computer's name servers | The first version | A name that doesn't exist fails at the lookup, and no longer at the connection. Trick 15 fails |
| **The resolver in the server** | The links and the lookups | For a workload with a server, its own computer doesn't send a DNS query |
| **Network rules** in the proxy | The links, and a design of their own | A list of allowed destinations refuses everything else, also at a brokered host |
| **Windows,** with the split, the sandbox, and the same tests | The sandbox, and its trial | As on the other systems |

- **The sandbox comes next** (proposed), because without it a takeover costs the user's whole account, and not only one token.
- **Protection in code that moves over may stay,** such as today's checks of addresses, but the first version doesn't add any.
- **`gitPush` and `gitSigning`** wait for [snapshots](../0009-credential-brokering/signing.md#in-a-workflow), as before.
- **An agent that nobody watches** runs only on a system whose hostile test has passed, as before.

## Trials

**The first version doesn't wait for a trial.** Its build tries the handover of the guest's connection itself. That already worked in an earlier trial on macOS, and on Linux with Firecracker. Nobody has tried it with Cloud Hypervisor, which afakt uses now. Each trial here belongs to the step that needs it.

| Question | How | Pass mark | Step |
| --- | --- | --- | --- |
| Can a Go program connect from the sandbox on macOS and Linux, without a way to open a file or start a program? | The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) and the filter with the new lines. Connect over TCP and UDP to a public address and to a name server. Then the hostile program tries a file and another program. It also tries a Unix socket and `io_uring`. Repeat it in a signed release | Every connection works, and every try of the hostile program fails | Sandbox |
| Are 2 processors enough for the proxy, and does a flood stay in its workload? | Download 1 GiB over one connection, and then over 64. Repeat both without the limit. Then the [flood test](floods.md#test) | At least 80% of the speed without the limit. The marks of the flood test | Flood limits. If only the speed fails, try 4 |
| Does taking a credential back end a running clone? | Remove an entry in the middle of a clone. Repeat it with the link cut | Within 1 second with the link, and within 5 minutes and 10 seconds without it | More kinds |
| How fast is a clone that the proxy decrypts? | A repository with 1 GiB of history, once directly, once through the proxy, and then with eight clones at a time | At most 1.5 times as long as a direct one, and less than 256 MiB of memory for the proxy | More kinds |
| Do sites pass with the built-in list of authorities? | Connect to GitHub, npm, PyPI, crates.io, the Go proxy, and Docker Hub on each system | Each site passes | Sandbox |
| Do the links come back? | Restart the server 20 times, and let a laptop sleep for longer than a certificate lasts | Within 5 seconds after the server is ready, both links are back with the values, each time | Encrypted links |
| Does the same design work on Windows? | Hand a Hyper-V socket to a process in the sandbox, with the two capabilities. Use ordinary sockets there, and look a name up. Then the hostile program | The guest's connection works, and so do addresses outside. The hostile program can't open a file, start a program, or use the Host Compute Service | Windows |

**A hostile HTTP/2 server** had a trial already, with 42 cases in virtual machines on Linux. With Go's settings alone, most floods never ended. With a frame counter and limits on calls, writes, and sizes, each flood of frames ended within 42 milliseconds, and an endless answer within 88. It didn't cover macOS or Windows. The step for flood limits takes those limits over.

**If the handover fails on Windows,** the supervisor would have to copy the bytes of the guest's one connection. That departs from what the operator decided, so it's a question for them then, and not a way that this RFC opens.

These trials take over what [RFC-0009](../0009-credential-brokering/trials.md#unknowns) still wants to know about certificates and the speed of a clone.
