---
type: RFC Page
title: Steps and trials
description: In the first version, an agent calls GitHub's API with a brokered token. Everything else follows in later steps, each with its own trials.
x-afakt-id: 01mb38ej2beqh8wf50smgddn63
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T10:38:04Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Steps, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps and trials

## The first version

> An agent in a workload calls GitHub's API with a brokered personal access token.

The caller creates the workload on the server, and a worker starts it, also when both run on the same host. Its spec has an `llmProfile` and one entry of the kind [`githubPersonalAccessToken`](../0009-credential-brokering/rules.md#githubs-api) with the `secretName` of the stored token. Its model requests go through the server. When the agent calls `https://api.github.com`, the proxy adds the token. **afakt doesn't give it to the guest or write it to a log.** If GitHub repeats it in an answer, the guest does get it. [Redaction](#the-steps) comes in a later step, and never covers a body.

This start is the operator's decision.

**The first version counts as finished once it works on Linux, macOS, and Windows,** as [every step](#the-steps) does. Work on Windows runs beside the rest and doesn't hold up the other two. That way, this version can be on `main` for Linux and macOS while its [Windows part](#windows-today) is still open.

**Parts:**

1. **A route that creates a workload,** `POST /api/v1/workloads`, with a spec that has `llmProfile` and `credentials`. On `main`, the server can read workloads and stop them, but doesn't serve this route yet.
2. **Two processes.** `afakt-workload` runs the virtual machine. It passes the guest-supervisor connection on to `afakt-workload-proxy`, which reads the guest and connects to sites. On Windows, that connection is a Hyper-V socket, which the supervisor [hands over](processes.md#sockets-that-the-supervisor-passes-on) with `WSADuplicateSocket`.
3. **The value, from the server to the proxy.** The supervisor sends a request to the server's Unix socket on the same host. It has the instance's ID and the worker's claim on it, and doesn't list secrets. The entries come from the server's own record. Only a claimed instance that nobody has stopped gets an answer. The supervisor passes the value on through the supervisor-proxy pipe.
4. **The worker's ID and run,** which show who has the claim. On `main`, the worker's record for a supervisor has the instance's ID, the reservation, and the attempt, but neither of these. The worker adds both before it starts the supervisor. A later run of the worker shows its higher number at the [adoption](../../engineering/architecture/workloads/supervision.md#adoption), and the supervisor uses that one from then on.
5. **One destination with a credential,** `api.github.com`. The proxy ends the encrypted session there and writes `Authorization: Bearer` with the token. Every other connection goes through unread, apart from the one for the model.
6. **Model requests,** which the proxy passes on to the server.
7. **The workload's certificate** in the image's list, and the variables for it, as the page on images [describes](../../engineering/architecture/workloads/container-images.md#certificates). On `main`, only the agents' own programs get it, each through a variable. That's Claude Code with Node.js, Codex, and `agy`. Without this part, `curl` and `gh` refuse the proxy's certificate for `api.github.com`.
8. **A generated placeholder,** because `gh` doesn't start without a token. The entry can have a [`placeholder`](../0009-credential-brokering/rules.md#placeholders) with `envNames` and `generate: true`. The supervisor sets those names to the placeholder for the main container, together with the variables for the model and for the certificate. A matching request gets the token with or without it. The placeholder check, with `required`, and the field `value` come in [a later step](#the-steps).

### Order of the start

1. The supervisor starts the virtual machine.
2. Then it asks the server for the values. If that fails, the start fails, and no container has run.
3. Once it has accepted the guest-supervisor connection, it starts the proxy. That one gets the connection and the values.
4. Containers start through the proxy, and only after it has every value.

With the sandbox, the proxy comes first, and [the values arrive before the machine boots](credentials.md#from-the-server-to-the-proxy).

### Windows today

**No program on `main` runs a workload on Windows yet.** `main` has a package for Hyper-V and fetches the VM image for it, but the worker and the supervisor don't use the package, and refuse workloads there. For the first version, at least these are missing:

- **The driver in the programs.** The worker and the supervisor have to use the package for Hyper-V.
- **The handover.** The code that starts the proxy and passes it the guest's connection refuses to do that on Windows. The code that turns off core dumps refuses too, and the supervisor runs it before it reads a value.
- **The check of the server's socket.** The supervisor and the proxy check that the same user listens on it. Windows can't say who does. For that reason, the check fails there.

### Pass mark

An agent on Linux, one on macOS, and one on Windows each get an answer that GitHub gives only with the token, once with `curl` and once with `gh`. For `gh`, the entry has `placeholder.envNames: [GH_TOKEN]` and `placeholder.generate: true`.

One test uses a made-up token against a stand-in for GitHub. It sends one request that works, and then one that fails. It searches for the token as plain text and in base64, during the requests and after them, and doesn't find it:

| Where | What |
| --- | --- |
| In the guest | The environment, the files, and the answers |
| On the host | Arguments and environments of the processes while they run. The workload's folder, temporary files, and crash reports. The logs of the server, worker, supervisor, and proxy, also those that stay after a failure |
| In the databases of the server and of Temporal | Every record, apart from the encrypted secret itself |

### Rules for the value

- **The request for the values has no place for a secret's name.** It fails for an instance without a claim, with an old claim, or after a stop.
- **A value never goes through Temporal,** as the input or result of a workflow or an activity, because Temporal stores both.
- **The proxy passes only model requests on to the server.** A request for values from the guest fails.
- **The names have to agree.** The guest connects to `api.github.com`, and the handshake and `Host` say the same. [Otherwise](../0009-credential-brokering/requests.md#decrypted-connections), the request fails. It doesn't go on without the token.
- **The proxy looks the host name up itself,** so an address from the guest doesn't count. It checks the site's certificate for that name, and never follows a redirect.
- **The token replaces the guest's own `Authorization` header,** if a program sent one.

### Gaps

**The later steps close these gaps.** Without a sandbox, a guest that compromises the proxy has the rights of the user's account. Denial of service is possible too. A site that repeats the token in an answer gives it to the guest. If somebody takes a token back in afakt, a running workload keeps it, and also while the server is away. Only the end of the workload helps then, and a person's order for that needs the server. If the proxy ends, so does [the workload](processes.md#end-of-a-process). For now, run only code in a workload that you'd accept in your own account. Use a token with only the rights that the work needs, and with an end date.

**On Windows, this version can still be open** when Linux and macOS have it. Its own [Windows part](#windows-today) adds it there, and no later step does.

**Every container, and not only the agent's own, can use everything that the token may do at `api.github.com`.** The entry's [six methods](../0009-credential-brokering/rules.md#githubs-api) work on every path, also to write and delete, and nothing in the entry narrows them. That stays so for this kind. Take a token with fewer rights to limit it.

**Another program of the same user can pose as the supervisor.** If it knows the claim of a running instance, it gets the values. A guest can't get to that socket. In the security model, [the user's own programs aren't attackers](../../engineering/security/assumptions/trusted-computers.md). With the encrypted connections, a request needs the supervisor's token.

**The supervisor still reads answers from the guest.** It starts the containers through the proxy, which passes its calls and their answers on. While neither process has a sandbox, that doesn't make a compromise worse. Before the proxy gets one, it has to [start the containers itself](processes.md).

## The steps

Each later step replaces the old way in one change, and removes the old code. **The encrypted connections, the proxy that starts the containers, and the sandbox come right after the first version, in this order.** After them, only the column Needs fixes an order, and the operator picks what comes next.

**A step counts as finished once it works on Linux, macOS, and Windows,** and passes its test on each of them. Work on Windows runs beside the work on the other two and doesn't hold them up. That way, a step can be on `main` for Linux and macOS while its Windows part is still open, and what needs it can start on those two.

| Step | Needs | Done when |
| --- | --- | --- |
| **The first version** | | [As above](#the-first-version) |
| **The encrypted connections.** The server signs [a certificate for each workload and tokens for each service](../0023-spiffe-identities/changes-and-plan.md#steps), as steps 1 to 3 there have it. The ID in the header goes, and the supervisor and the proxy don't use the server's Unix socket anymore | The first version. Step 1 there can start beside it. Steps 2 and 3 also need a record of each instance in the server, which the [check of a token](../0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token) reads | Each of those steps passes its own test there. A request without a token, or with one of an ended instance, gets nothing. Workers on other hosts can have `credentials`, and neither process uses the server's Unix socket |
| **The proxy starts and watches the containers,** and the supervisor [reads nothing from the guest's connection](processes.md#who-does-what) anymore | Both processes of the first version | The proxy starts each container and reports the end of a main one, and the supervisor doesn't read a byte from the guest's connection. The output of the main containers still gets to the supervisor, in the proxy's messages, because only the supervisor can write it to the workload's folder |
| **The sandbox** for Linux, macOS, and Windows, with the hostile program in CI. The supervisor sends the [networks and name servers](processes.md#information-from-the-supervisor), and the list of authorities goes into the program | The proxy that starts the containers | The hostile program can't open a file or start a program, apart from the [known gaps](../../engineering/architecture/workloads/vm-hardening.md#known-gaps) on Windows. There, it also can't use the Host Compute Service. R1 goes from Critical to High |
| **The [placeholder check](../0009-credential-brokering/rules.md#placeholders)** of a request, with `required`, and the field `value` | The first version | A request without the placeholder gets `403` with `PlaceholderMissing`. `gh` works with a generated placeholder, and with one from `value` |
| **[Limits that people can set](denial-of-service.md#limits-of-a-workload),** in the spec and in the server's configuration | The first version | A value in the spec replaces the default for that one workload |
| **[Redaction](../0009-credential-brokering/requests.md#answers)** in the headers of answers | The first version | Attack 12 fails for a hostile guest |
| **Protection against denial of service,** with a hostile guest in CI and the [frame counter](denial-of-service.md#the-frame-counter) | The limits. The counter also waits for the [guest's HTTP API](processes.md#needs-of-the-guests-http-api) | [The test](denial-of-service.md#test) passes on each system |
| **Refused addresses,** checked in the proxy, with [attacks](confused-deputy.md#the-attacks) 1 to 3 in the test | The first version | No private listener sees a connection |
| **A second session** after [a broken guest-proxy connection](processes.md#a-broken-guest-proxy-connection), also with a new proxy | The first version, and a change in the guest. The guest powers itself off when its connection ends. In a trial on macOS, that was about 50 milliseconds after the end of the proxy | The connection breaks during a build, once by itself and once with the end of the proxy. Within 30 seconds, the workload goes on |
| **Renewal and withdrawal** of a value, with the limit of 5 minutes without the server, and an audit record for each value | The first version | A removed entry ends a running request within 1 second |
| **More kinds:** `http`, reading with Git, and `githubAppInstallationToken`. The clone of a `git` volume follows with the volumes | Renewal, and the trials of a clone and of sites | Attacks 4 to 14 fail for a hostile guest. A private repository clones, and the server's traffic doesn't grow with its size |
| **Name lookups through the proxy.** The guest passes on whole DNS messages, and the proxy sends them to the host's name servers | The first version | A name that doesn't exist fails at the lookup, and no longer at the connection. Attack 15 fails |
| **The resolver in the server** | The encrypted connections and the lookups | The host doesn't send a DNS query |
| **Network rules** in the proxy | The encrypted connections, and a design of their own | A list of allowed destinations refuses everything else, also at a destination with a credential |

- **The sandbox comes after the proxy that starts the containers.** Until then, answers from the guest go through the proxy to the supervisor, so a compromised proxy could still attack a process without a sandbox. The sandbox comes before the other steps, because without it a compromise costs the user's whole account, and not only one token.
- **The sandbox fulfills the [new text of `confined-reader`](compromised-proxy.md#the-new-requirement).** The approval of this RFC includes that text.
- **On Windows, the sandbox has three capabilities:** `internetClient`, `privateNetworkClientServer`, and `registryRead`. Without the third, Windows sockets don't start in the proxy, and the operator decided that afakt takes it. With it, a compromised proxy could read the person's part of the registry, with their environment variables.
- **The sandbox's step also sets `x509usefallbackroots=1`** in the build for Linux and macOS, for the list of authorities in the program.
- **Protection in code that moves over stays.** `main`'s check of addresses is an example, and an [approved requirement](../../../../../requirements/supervisor/refused-connection.yaml) has it. More such checks come in later steps.
- **`gitPush` and `gitSigning`** wait for [snapshots](../0009-credential-brokering/signing.md#in-a-workflow), as before.
- **An agent that nobody watches** runs only on a system whose hostile test has passed, as before.

## Trials

**Trials on Linux, macOS, and Windows have run the supervisor, the proxy, and the guest in this design,** with real virtual machines, also one on Cloud Hypervisor. Their programs were throwaway ones instead of `main`'s, with stand-ins for the server. On Windows, the supervisor handed a Hyper-V socket to a process in the sandbox, and that works. Still untried are a release's signed programs, the built-in list of authorities against real sites, and limits, clones, and taking a credential back. Nobody has tried the guest's name lookups through the proxy, the SSH agent, published ports, terminals, more than one container, a second session, a quarantine, or on Windows a name lookup from the proxy's sandbox.

**The first version doesn't wait for a trial.** Each trial in the table belongs to the step that needs it.

| Question | How | Pass mark | Step |
| --- | --- | --- | --- |
| Does the sandbox also work with the programs of a signed release? | On each system, connect over TCP and UDP to a public address and to a name server. Then the hostile program makes its tries | Every connection works, and the hostile program gets no further than the [known gaps](../../engineering/architecture/workloads/vm-hardening.md#known-gaps) | Sandbox |
| Are 2 processors enough for the proxy, and does denial of service stay in its workload? | Download 1 GiB over one connection, and then over 64. Repeat both without the limit. Then the [test for denial of service](denial-of-service.md#test) | At least 80% of the speed without the limit. The marks of that test | Denial of service. If only the speed fails, try 4 |
| Does taking a credential back end a running clone? | Remove an entry in the middle of a clone. Repeat it without the supervisor-server connection | Within 1 second with the connection, and within 5 minutes and 10 seconds without it | More kinds |
| How fast is a clone that the proxy decrypts? | A repository with 1 GiB of history, once directly, once through the proxy, and then with eight clones at a time | At most 1.5 times as long as a direct one, and less than 256 MiB of memory for the proxy | More kinds |
| Do sites pass with the built-in list of authorities? | Connect to GitHub, npm, PyPI, crates.io, the Go proxy, and Docker Hub on each system | Each site passes | Sandbox |
| Do the connections to the server come back, also after an outage longer than a token lasts? | Restart the server 20 times. Let a laptop sleep for longer than a token lasts, and keep the server away for that long too | Within 5 seconds from the moment when the server answers again, both connections are back with the values, each time | Encrypted connections |
| Can the proxy look a name up in its sandbox on Windows? | Look a name up from the proxy, with the three capabilities | The name's addresses come back | Sandbox |

**After an outage longer than the remaining life of a certificate or token, both connections stay down,** as a trial showed. The renewal needs the connection that they can't open any more. The way back goes through the worker. Later trials took it, with stand-ins for the server and the worker. `main`'s programs still have to pass the trial on connections that come back.

**A hostile HTTP/2 server** had a trial already, with 42 cases in virtual machines on Linux. With Go's settings alone, most floods never ended. With a frame counter and limits on calls, writes, and sizes, each flood of frames ended within 42 milliseconds, and an endless answer within 88. It didn't cover macOS or Windows. The step for denial of service adopts those limits.

These trials also answer what [RFC-0009](../0009-credential-brokering/trials.md#unknowns) still wants to know about certificates and the speed of a clone.
