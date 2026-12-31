---
type: Architecture
title: Workload identity
description: The ID and hostname of a workload, its keys, how its guest and its supervisor authenticate, which identity a request gets, who may use the workload, and the tests that cover it all.
x-afakt-id: 01mag7azrzezwszpskp0rny3sc
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 4}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/supervisor/control-key.yaml
    - ../../security/controls/control-key.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload identity

A person picks a workload by its ID. The host has to know which virtual machine is on the other end of a connection. For the server, the question is which workload a request comes from. This page describes how each of them can be sure. Each boot is one [instance](instances.md) of the workload. It has keys and certificates of its own, and a number that fences off older ones. [Agent identity](../agents/identity.md) adds which launch and which agent runs in the workload.

**The guest has no secret of an identity.** The host knows which virtual machine it's talking to, and the server relies on the host's word. If an attacker takes over a guest, they don't find a key there that's useful in another place.

This page describes the approved design of [RFC-0023](../../../rfcs/0023-spiffe-identities/index.md), which nobody has built. [Order of the parts](#order-of-the-parts) lists its steps, and [In the first iteration](#in-the-first-iteration) says what `main` does today.

[Workload model](model.md) defines the terms.

## ID and hostname

A workload's ID looks like `workload_01kd2y8m3zf5s9q7v4x6n0t1ab`. It's a [TypeID](https://github.com/jetify-com/typeid): the type and an underscore, and then a UUIDv7 in 26 characters.

- **It sorts by time,** because a UUIDv7 starts with the time of its creation.
- **It's not a secret.** Knowing an ID doesn't give access.
- **It's never used again.** Every instance of a workload has the same ID, and its [number](instances.md#counters) tells them apart.
- **Both forms work as input.** URL paths leave out `workload_`, as in `/workloads/01kd2y8m3zf5s9q7v4x6n0t1ab`, and accept it too.
- **The server makes it.** Two of them can't collide in practice.

**The hostname** in all containers of a workload is the ID in lowercase, without `workload_`. A log line with a hostname leads to the workload that way. The name doesn't resolve anywhere outside.

A `--name` is a label for people. Inside afakt, only the ID counts. A command also takes the name to find the ID.

## Identities

Inside a deployment, each party has a [SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/) ID. The trust domain is one name for the whole deployment, `example.com` in this table. An operator sets it once, and it never changes. Without a choice, the server [makes one](../../../rfcs/0023-spiffe-identities/authority.md#trust-domain) from the deployment's saved ID, such as `01kd2y8m3zf5s9q7v4x6n0t1ab.afakt.internal`.

| Party | ID | How it proves it |
| --- | --- | --- |
| Server | `spiffe://example.com/server` | Certificate |
| Worker token | `spiffe://example.com/worker-token/ID` | A token, which works once |
| Worker | `spiffe://example.com/worker/ID` | Certificate. After a long sleep, a statement that it signs with its lasting key |
| Supervisor, `afakt-workload` | `spiffe://example.com/workload/ID` | Token for the workload API |
| Workload proxy, `afakt-workload-proxy` | The same as its supervisor | Certificate toward the guest. Tokens toward the server |
| Guest | None | It has no secret |

- **The supervisor and its proxy have one name and different rights.** A token is for one service, and the one for the workload API stays with the supervisor.
- **afakt runs its own certificate authority.** It's part of the server, so a deployment doesn't need another service for it. It only serves afakt's own parties, and other programs can't get an identity from it. In its first version, [one key](../../../rfcs/0023-spiffe-identities/authority.md#one-key-and-no-intermediate) signs every certificate, and another one, only in the server's memory, signs the tokens.
- **Certificates of the parties last an hour, and their tokens up to 15 minutes.** Each one gets renewed before it ends. The supervisor renews everything of its workload, also what its proxy uses, and the server and a worker renew their own certificates, as the [lifetimes](../../../rfcs/0023-spiffe-identities/lifecycle.md#lifetimes) say.
- **To join, a worker needs a worker token,** which works once, within five minutes. A person creates it on the server, and runs the printed command on the worker's computer. The worker sends a certificate request with it. The server takes the worker's ID from its own records, and ignores one in the request. A worker on the server's own machine joins in the same way. afakt plans [this join](../../../rfcs/0023-spiffe-identities/joining.md). Today, workers don't join a server.

### Audiences

Each token is for one service, its [audience](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences):

| Audience | For | Who has the token |
| --- | --- | --- |
| `spiffe://example.com/service/worker-api` | Joining, and a new certificate after a long sleep | A worker |
| `spiffe://example.com/service/workload-api` | The workload API, apart from model requests | The supervisor |
| `spiffe://example.com/service/llm` | Model requests | The proxy, for a workload with a model account |
| `spiffe://example.com/service/api` | afakt's REST API | The proxy, for a workload with an `afaktAPI` entry |
| `spiffe://example.com/service/signing` | Signatures of commits and tags | Only the proxy, for an instance with a `gitSigning` entry |

### Order of the parts

The split into supervisor and proxy comes first, and then the identities, each step with its own build.

| Step | What changes |
| --- | --- |
| [First version of RFC-0019](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) | The supervisor and the proxy both use the server's Unix socket, as the same user. The supervisor shows the worker's claim on the start |
| [Workers join](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps) | A worker shows its certificate |
| Supervisors get tokens | The supervisor shows its token |
| Model requests get tokens | The token for `llm` replaces the workload's ID in a header of a model request |
| `af` calls the API | A workload with an `afaktAPI` entry reaches it, with a token that the proxy adds |
| The guest checks a certificate | The guest checks its host with afakt's authorities, and the two certificates of each boot go |

### Tokens and certificate of a supervisor

![The worker claims a start with its own certificate. For that, it gets a token for the workload API, the trust bundle, and two addresses, and passes them to afakt-workload with the control key. afakt-workload makes a key, and sends a certificate request with its token. The server returns the certificate of the workload, and the tokens for the proxy. Those, the key, the trust bundle, and the two addresses go on to afakt-workload-proxy. The guest boots with files that have the authorities and the workload's ID. Its agent connects to the proxy and checks the certificate that the proxy shows. Later, afakt-workload renews its token and the certificate after 40 to 60% of their lifetime, and a token of the proxy when less than 90 seconds are left. It passes what the proxy uses on to it.](./identity.d2)

1. First, the worker claims the start. Its answer has a token for the workload API, the trust bundle, and the server's addresses.
2. Through a pipe, the worker passes these and the control key to the supervisor. The token is never in an argument, a variable, or a file.
3. With a new key, the supervisor sends a certificate request and its token. The server signs a certificate for the token's workload, and takes only the public key from the request.
4. Next, the supervisor starts the proxy and passes it the certificate with its key, the trust bundle, the addresses of the workload API and the REST API, and the tokens for the server. Then it deletes its own copy of the key.
5. From then on, the supervisor renews everything. It renews the token for the workload API and the certificate after 40 to 60% of their lifetime, the certificate with a new key. A token of the proxy gets renewed when less than 90 seconds are left, or when the proxy needs one. The supervisor does that by itself for 24 hours at most, and then needs its worker again.

Only the claim and `reissue`, which gets a supervisor a new token, go through the worker, and only through the one that has claimed the instance. The supervisor gets every later token from the server itself. That way, a stolen worker certificate doesn't open the workloads of another host.

**A resume from memory continues the same boot with a new supervisor and proxy.** The saved memory has no token. Programs in the guest still trust the workload's authority of the boot. For that reason, its key waits in the encrypted file with the [saved memory](kept-files.md#saved-memory), and nowhere else. Until the guest checks a certificate of the server's authority, the keys of the guest-proxy connection wait there too. The new supervisor reads them once, and the worker deletes the file. These keys give a reader nothing that the memory itself doesn't.

**When a supervisor gets a new worker,** it keeps its tokens, and refuses a worker with a lower run number. The server refuses a token of an instance with a lower [number](instances.md#counters).

**After a long sleep, certificates and tokens have run out.** The worker has a lasting key, which it registered when it joined. It's in the keychain of the operating system. On Linux without a desktop and in containers, it's a file with mode `0600`. With it, the worker gets a new certificate, and each supervisor then gets a new token through the worker. Removing the worker ends both.

## Keys

| Key or token | Made by | Kept in | Lifetime | Good for |
| --- | --- | --- | --- | --- |
| Control key, 32 random bytes | Worker | Workload configuration | The workload | Using the control socket |
| Key of afakt's authority | Server | The server's secret store | 10 years | Signing certificates |
| Token key | Server | The server's memory | 1 day, and its tokens work for an hour more. A restart of the server makes a new key, and the old tokens end at once | Signing tokens |
| Lasting key of a worker | Worker | Keychain. On Linux without a desktop and in containers, a file with mode `0600` | Until somebody removes the worker | A new certificate after a sleep or a restart |
| Certificate of a worker, and its key | Worker, and the server signs | The worker's memory | 1 hour | The worker API |
| Token for the workload API | Server | Supervisor's memory | 15 minutes | Values of entries, and new tokens and certificates |
| Tokens for the API and the models | Server | Supervisor's and proxy's memory | 5 minutes | Requests of one instance |
| Certificate of the workload, and its key | Supervisor, and the server signs | Proxy's memory | 1 hour | Showing the guest that it's its host |
| Certificate authority of the workload | Supervisor | Supervisor's and proxy's memory | One boot | Certificates for the names that the proxy decrypts. See [Network credentials](network-credentials.md#certificates-for-the-proxy) |
| Certificate and key for `dns.afakt.internal` | Supervisor | Guest | One boot | Encrypted name lookups inside the guest (proposed) |
| Data key, one for each lasting disk | Server | Server, encrypted. A worker gets it to save or restore the disk one time | The disk | [Stored copies](storage.md#stored-copies) of that disk |

- **None of them is in an argument, the environment, or a log.**
- **The hypervisor process can't read any of them** except what's in the boot files of its own guest. That's the certificate and key for `dns.afakt.internal`, and until the last step of RFC-0023, also the two certificates of the guest-proxy connection and the key of the guest certificate.
- **The values of the entries of `credentials` aren't keys of afakt.** The proxy has them too, only in memory, and afakt never puts one into the guest. Sign-ins and API keys for models, signing keys, and the keys of GitHub Apps stay in the server. [Network credentials](network-credentials.md) has the details.

## From the guest to the host

Connections always start in the guest, which dials the host. It has no listener for the host, as [Containment](containment.md#direction-of-connections) explains.

**The socket identifies the virtual machine.** The hypervisor gives each machine one of its own, and a connection on it can only come from that machine.

**The guest checks its host.** After the [last step of RFC-0023](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps), the guest agent connects with Transport Layer Security (TLS) 1.3. It accepts only a certificate that one of the authorities in its boot files signed and that has the ID of its own workload, and it shows none. Those files aren't secret. [The guest's check](../../../rfcs/0023-spiffe-identities/authority.md#the-guests-check) says why it skips the end date.

**Before that step, both ends show a certificate that signs itself,** and the guest has the key of its own:

1. The supervisor makes two self-signed certificates, one for each end, and neither is a certificate authority. It puts the host certificate, the guest certificate, and the key of the guest certificate into the files that the guest boots from. Another workload never sees them. They're never on the kernel's command line, which every program in the guest can read.
2. The guest agent connects with TLS 1.3. It accepts this one host certificate and no other, and shows the guest certificate.
3. The proxy accepts only the guest certificate of this workload. It refuses a guest without a certificate, or with any other one, also one with the same key.
4. HTTP/2 starts after the handshake. Someone without the guest's key never gets as far as that parser.

A guest's clock can be wrong at boot, so these certificates are valid from 1970 to the year 9999. Time limits are short: 4 seconds for the handshake, and 2 for the guest's first message, `hello`, after the proxy has accepted the certificate.

On macOS, that socket is a socket device, on Linux a Unix socket, and on Windows a Hyper-V socket with the machine's ID.

**The guest certificate only shows that a program has the key from the boot files.** Root in the guest has that too. The check separates the guest agent from ordinary programs in a container, and one workload from the next. It doesn't make the guest trustworthy, and neither does any other check.

**Each boot gets new material.** No two instances share a key.

## From the workload to the server

A model request, or another request to one of afakt's own services, goes to the proxy, which sends it over the [proxy-server connection](../../../terms/proxy-server-connection.md). The supervisor's own connection is for values of entries, network rules, and audit records. For each request, the server takes the workload and its instance from what [proves who asks](#order-of-the-parts). Launches get [more rules](../agents/identity.md#attribution-of-a-request). These apply to every request:

1. **Credentials from the guest don't count.** For internal names, the proxy removes `Authorization`, cookies, and API keys from the request. The gateway for models is the exception, because it [looks for its placeholder](network-credentials.md#a-model-request). A token that a person pasted into a workload can't act there.
2. **The server checks every request by itself,** also on a connection that's already open. The identity says who asks, and not what they may do.
3. **An unknown request fails.** It doesn't fall back to the rights of the supervisor or the worker.
4. **The supervisor's own requests use a separate interface.** The proxy passes only model requests, signatures, and name lookups of the guest on to the server, and, for a workload with an `afaktAPI` entry, its requests to the REST API. It never passes on a request for values. It doesn't have the supervisor's token. Before the tokens come, both processes use one socket. A guest that takes over a proxy without a sandbox has the rights of the user's account. With the claim, it could then pose as the supervisor.

## Who may use a workload

| Path | Who decides |
| --- | --- |
| The server's API | Policy on the server, for each request. It looks at the user, the project, and the operation |
| Control socket | The control key |
| Connections of a workload to the server | The server checks each request against its records, in which the instance has to be the newest one and not ended. Both processes check the server's certificate |
| From another workload | Nobody. Workloads can't connect to each other |
| From inside | From the step for `af` on, a workload with an `afaktAPI` entry can call the server's API at `api.afakt.internal`. Others can't. The proxy adds the token, and programs only find a [placeholder](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload) in `AFAKT_TOKEN`. `mcp.afakt.internal` fails until the server has a gateway for tools |

**The control key protects against accidents and confined processes,** such as a hypervisor process that an attacker took over. It doesn't protect against another program of the same user, which can read the workload configuration. afakt treats all programs of one user account as one party. See [Trusted computers and accounts](../../security/assumptions/trusted-computers.md).

After a wrong key, the supervisor closes the connection. A caller has 1 second to send the key, and 64 callers can be in that phase at once.

## Telemetry

Each span, metric, and log line from the supervisor has the workload's ID as `afakt.workload.id`. [Agent identity](../agents/identity.md#telemetry) says how its spans join the trace of a launch.

## When something fails

| Failure | Result |
| --- | --- |
| A certificate at the guest-proxy connection is missing or wrong, or the handshake takes too long | The end that checks it closes the connection. Without a session after 30 seconds, the instance is `Lost` |
| The server refuses the certificate request | The workload doesn't start |
| The supervisor-server connection breaks | The supervisor connects again. Requests to the server fail until then, and the containers run on |
| A token runs out during an outage or a sleep | The supervisor gets a new one through its worker |
| The supervisor crashes | Its keys and tokens disappear with it, and the instance is `Lost`. The next instance has new ones |
| A worker loses a workload to another one | The next instance has a higher number. The server and the supervisor refuse the old worker |
| Somebody steals a token | It works until it runs out, and no longer than the instance |
| Somebody steals the key of the guest certificate, while guests still have one | It only works from inside the same virtual machine, during the same boot |

## Tests that have to pass

These run on all three systems before a release that uses certificates:

- A worker joins two times with the same worker token, each time with another lasting key. The second join fails.
- A worker sends `reissue` for an instance on another host. The server refuses it.
- A token has the number of an older instance, or is for another service. The server refuses both.
- The worker restarts, or the supervisor crashes. After the restart, the supervisor changes over to the new worker. After the crash, the instance is `Lost`.
- Somebody replaced the authority. The worker joins again with a new token, and stays the same worker.
- Certificates and tokens run out during a sleep. Requests fail during the sleep, and work after the worker has a new certificate.
- One peer knows the hybrid key exchange against quantum computers, and another doesn't. Both connect, and a record says which method they used (proposed). Go's defaults alone don't show that.

**From inside a guest,** with and without a launch, attempts to create a task or conversation, or to connect to another workload have to fail. Running a command through the API has to fail too, as does any attempt to change a provider's secret or to read a secret of the supervisor. The name of the gateway for tools has to fail too, and so does the name of the API in a workload without an `afaktAPI` entry. A test also sends the placeholder of another workload, and one from a launch that has ended.

## In the first iteration

On `main`, the first iteration has these differences:

- **`create` makes the ID** from random text, without the prefix. The hostname doesn't follow from it yet.
- **There's a control key,** as this page describes. `create` makes it, and the supervisor reads it from its standard input.
- **The guest signs in.** For each boot, the supervisor makes two certificates and puts the guest's files into its initrd. [One connection for each boot](../../security/controls/one-connection-per-boot.md) says how they protect the connection and where the key stays.
- **The supervisor of a local workload has no certificate and no token.** On macOS and Linux, the server takes model requests on a Unix socket (`link.sock`) that only its own user can open. It treats every program of that user as a supervisor.
- **SPIFFE IDs, certificates, and tokens** come with [RFC-0023](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps). Commands in a local workload don't need them.

## Open questions

- **Where does the guest's key stay after the boot?** [RFC-0023 answers this](../../../rfcs/0023-spiffe-identities/authority.md#the-guests-files): the guest doesn't get a key, only files that aren't secret. Until that step, the key is only in the guest agent's memory, so a crash of the guest agent ends the instance.
