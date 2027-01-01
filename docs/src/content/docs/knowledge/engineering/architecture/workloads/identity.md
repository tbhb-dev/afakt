---
type: Architecture
title: Workload identity
description: The ID and hostname of a workload, how a worker joins, the keys and tokens, how a guest checks its host, which identity a request gets, who may use the workload, and the tests.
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
x-afakt-paths:
  - internal/modules/workloads/internal/adapters/workloadapi/
  - internal/modules/workloads/internal/adapters/workeridentity/
  - internal/modules/workloads/internal/adapters/workerkey/
  - internal/httpapi/worker/
  - internal/httpapi/workload/
x-afakt-relations:
  derived-from:
    - ../../../rfcs/0023-spiffe-identities/index.md
  describes:
    - ../../../../../../requirements/identity-not-in-records.yaml
    - ../../../../../../requirements/server/worker-own-instances.yaml
    - ../../../../../../requirements/server/worker-registers.yaml
    - ../../../../../../requirements/supervisor/control-key.yaml
    - ../../security/controls/control-key.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload identity

A person picks a workload by its ID. The host has to know which virtual machine is on the other end of a connection. For the server, the question is which workload a request comes from. This page describes how each of them can be sure, as [RFC-0023](../../../rfcs/0023-spiffe-identities/index.md) decides. Each boot is one [instance](instances.md) of the workload, and its instance number fences off older ones. [Agent identity](../agents/identity.md) adds which launch and which agent runs in the workload.

**The guest has no secret for an identity.** It checks that its host is the right one, and doesn't prove anything itself. The host knows which virtual machine it's talking to, and the server relies on the host's word. [Workload model](model.md) defines the terms.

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

The trust domain is one name for the whole deployment, `example.com` in this table. An operator sets it before the first start, and it never changes. Without a choice, the server [makes one](../../../rfcs/0023-spiffe-identities/authority.md#trust-domain).

| Party | SPIFFE ID | What it shows |
| --- | --- | --- |
| Server | `spiffe://example.com/server` | Certificate |
| Worker token | `spiffe://example.com/worker-token/ID` | Token, once |
| Worker | `spiffe://example.com/worker/ID` | Certificate. Without a valid one, a statement signed with its lasting key |
| Supervisor | `spiffe://example.com/workload/ID` | Token for the workload API |
| Workload proxy | The same as its supervisor | Certificate to the guest, tokens to the server |
| Guest | None | Nothing |

**The supervisor and its proxy have one name and different rights.** A token is for one service, but the proxy doesn't get the one for the workload API. The server is the [authority](../../../rfcs/0023-spiffe-identities/authority.md). One key of its own signs every certificate, and another one the tokens. It serves only afakt's own parties.

### Join and removal

**A worker joins with a worker token,** which works one time, for five minutes. Run `afakt worker token create` on the server, and paste the printed command on the worker's computer, where `afakt worker join` shows the server and asks first. The worker has no certificate yet, so it connects with Transport Layer Security (TLS), where only the server shows one, and goes on only if that one has the server's own ID. Then it sends `POST /v1/join` with the token, a certificate request, the public half of its lasting key, and a statement signed with that key. The server makes the worker's ID, also for a worker on its own machine, and answers with the certificate. The worker connects again with it. [Joining a worker](../../../rfcs/0023-spiffe-identities/joining.md) has each request.

**The worker renews its certificate** about halfway through its hour, with a new key. After `afakt worker remove`, its certificate and lasting key stop working with the next request. It ends its virtual machines and keeps their disks. To join again, it needs a new token, and it gets a new ID.

### Tokens and certificate

![A claim of an instance gets the worker a token for the workload API, the trust bundle, and the server's addresses. They go to the supervisor with the control key. After making a key, the supervisor sends the server a certificate request with the token. Back come the workload's certificate and the proxy's tokens, which the supervisor passes to its proxy. With them go the key, the trust bundle, and the addresses. Then the guest agent connects to the proxy, which shows the certificate. After checking it, the guest agent shows none.](./identity.d2)

1. With its claim of the instance, the worker gets a token for the workload API, the trust bundle, and the server's addresses. It passes them to the supervisor through a pipe, with the control key.
2. The supervisor makes a key, and sends the server a certificate request with the token. The server takes only the public key from the request, and gets the name from its own records.
3. The supervisor starts its proxy, and passes it the certificate with its key, the trust bundle, the server's addresses, and tokens that it requests for the proxy. Then it deletes its own copy of the key. It renews its token about halfway through its lifetime, and the proxy's tokens before they end, for up to 24 hours without its worker.

[Issuing and lifecycle](../../../rfcs/0023-spiffe-identities/lifecycle.md#the-start-of-a-workload) has each request. A worker only gets tokens for instances that the server placed on it. A stolen worker certificate doesn't open the workloads of another host.

**A resume from memory continues the same instance** with a new supervisor and proxy, which get new tokens and a new certificate. The saved memory has no key or token of an identity. The key of the workload's certificate authority does wait in its [encrypted file](kept-files.md#saved-memory), because programs in the guest still accept that authority. **A supervisor that gets a new worker** runs on, and refuses one with a lower [run number](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#the-run-of-a-worker). The server refuses the token of an instance with a lower [number](instances.md#counters).

**After a [long sleep](../../../rfcs/0023-spiffe-identities/lifecycle.md#three-hours-of-sleep), everything has expired.** The worker gets a new certificate with its lasting key, from the keychain, or on Linux from a file of its user. Next, each supervisor requests a new token through its worker, and the server gives one only if the instance is still on this worker and hasn't ended. With it, the supervisor gets new tokens for its proxy, and keeps the workload's certificate, because the guest doesn't look at its end. Nobody signs in.

#### Certificate of a supervisor

**A supervisor shows the server a token, and no certificate.** The certificate that it requests has the workload's ID, and its proxy shows it to the guest.

**Nobody renews that certificate.** The supervisor requests one before it starts a proxy, and another one before each further proxy of the same instance. Only the guest checks it, once for each connection, and without looking at its end. The supervisor renews only tokens.

## Keys

| Key or token | Made by | Kept in | Lifetime | Good for |
| --- | --- | --- | --- | --- |
| Control key, 32 random bytes | Worker | Workload configuration | The workload | Using the control socket |
| Authority's key | Server | Server's secret store | 10 years | Signing certificates |
| Key of the server's certificate | Server | Its memory | 1 hour | Showing that it's the server |
| Token key | Server | Secret store, public half in the database | 1 day. A restart keeps it | Signing tokens. Those of an old key count for 1 hour more |
| Worker token | Server | The pasted command | 5 minutes, one use | Joining a worker |
| Lasting key | Worker | Keychain, or a file | Until somebody removes the worker | A new certificate without a valid one |
| Worker's signed statement | Worker | Nowhere, because it goes with one request | 10 minutes | A join, or a new certificate without a valid one |
| Key of a worker's certificate | Worker | Its memory | 1 hour | The worker API |
| Key of a workload's certificate | Supervisor | Proxy's memory | As long as its proxy | The guest-proxy connection |
| Token for the workload API | Server | Supervisor's memory | 15 minutes | That API, but not models or signatures |
| Tokens of the proxy | Server | Proxy's memory | 5 minutes | One for each service that the proxy calls |
| Certificate and key for `dns.afakt.internal` | Supervisor | Guest | One boot | Encrypted name lookups inside the guest (proposed) |
| Certificate authority of the workload | Supervisor | Its memory, and a copy of the key in the proxy's | One boot | Certificates for internal names, which the proxy signs. See [Network credentials](network-credentials.md) |
| Data key, one for each lasting disk | Server | Server, encrypted. A worker gets it to save or restore the disk one time | The disk | [Stored copies](storage.md#stored-copies) of that disk |

For now, `main` has 24 hours for the token of the workload API, and a replaced token key still counts for 25 hours, [until supervisors renew their tokens](../../../rfcs/0023-spiffe-identities/lifecycle.md#lifetimes), because a workload lives for 24 hours at most, and so its token doesn't end before it.

- **None of them is in an argument, the environment, or a log,** apart from the worker token in the pasted command.
- **The hypervisor process can't read any of them** except the key for `dns.afakt.internal`, which is in the boot files of its own guest.
- **Credentials for models, forges, and other services are never on this list.** They don't enter the workload. People store them on the server with `afakt secret`. [Network credentials](network-credentials.md) has the details.

## From the guest to the host

Connections always start in the guest, which dials the host. It has no listener for the host. [Containment](containment.md#direction-of-connections) has the reasons.

**The socket identifies the virtual machine.** The hypervisor gives each machine one of its own, and a connection on it can only come from that machine. On macOS that's a socket device, on Linux a Unix socket, and on Windows a Hyper-V socket with the machine's ID.

**Only the host shows a certificate,** which leaves the host without word on which program in the guest has connected. afakt [accepts that](../../../rfcs/0023-spiffe-identities/security.md#the-guests-connection). The guest's own check of the host goes like this:

1. The supervisor adds [two files that aren't secret](../../../rfcs/0023-spiffe-identities/authority.md#the-guests-files) to the files that the guest boots from: the authorities of the trust bundle, and the workload's ID.
2. The guest agent connects with TLS 1.3. It accepts only a certificate that one of these authorities signed and that has this ID, and shows none. It [doesn't check the certificate's end](../../../rfcs/0023-spiffe-identities/authority.md#the-guests-check), because its clock can be wrong.
3. HTTP/2 starts after the handshake, which has 4 seconds. The guest agent is the server on this connection, and the proxy's first call is `hello`. In today's programs, [the guest shows a certificate too](#in-the-first-iteration).

## From the workload to the server

A model request, or another request to one of afakt's own services, goes to the proxy, which sends it over the [proxy-server connection](../../../terms/proxy-server-connection.md) with its token for that service. It encrypts that connection itself. For the workload API, the supervisor has a connection and a token of its own. On both, the server shows a certificate. Launches get [more rules](../agents/identity.md#attribution-of-a-request). These apply to every request:

1. **Credentials from the guest don't count.** For internal names, the proxy removes `Authorization`, cookies, and API keys from the request. A token that a person pasted into a workload can't act there.
2. **The server [checks every request](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token) by itself,** also on a connection that's already open: the token, and whether its instance is current. The identity says who asks, and not what they may do.
3. **An unknown request fails.** It doesn't fall back to the rights of the supervisor or the worker.
4. **The proxy never has the supervisor's token.** A guest that takes over the proxy can't renew a token or request a credential.

## Who may use a workload

| Path | Who decides |
| --- | --- |
| The server's API | [Policies](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#policies) on the server, for each request. They look at the caller and the project, and at what the request does |
| Control socket | The control key |
| Connections of the supervisor and the proxy | The server checks each request's token against its records. Both processes check the server's certificate |
| From another workload | Nobody. Workloads can't connect to each other |
| From inside | Only a workload with an [`afaktAPI` entry](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload) can call the server's API. Its programs find a placeholder, and the proxy adds the token |

`api.afakt.internal` and `mcp.afakt.internal` fail until the API can authenticate requests. After that, the API's name opens only with the entry, and the other one once the gateway for tools is there too.

**The control key protects against accidents and confined processes,** such as a hypervisor process that an attacker took over. It doesn't protect against another program of the same user, which can read the workload configuration. afakt treats all programs of one user account as one party. See [Trusted computers and accounts](../../security/assumptions/trusted-computers.md). After a wrong key, the supervisor closes the connection. A caller has 1 second to send the key. The supervisor doesn't limit the number of connections that wait for that, and silent ones don't delay a caller that has the key.

## Telemetry

Each span, metric, and log line from the supervisor has the workload's ID as `afakt.workload.id`. [Agent identity](../agents/identity.md#telemetry) says how its spans join the trace of a launch.

## When something fails

| Failure | Result |
| --- | --- |
| The guest refuses the host's certificate, or the handshake takes too long | The connection closes. Without a session after 30 seconds, the instance is `Lost` |
| The server refuses the certificate request | The workload doesn't start |
| A connection to the server breaks | The supervisor opens it again, also for its proxy. Requests on it fail until then, and the containers run on |
| A token expires during a sleep or an outage | The supervisor gets a new one through its worker |
| Somebody replaced the authority | The worker joins again with a new token. It stays the same worker only with its lasting key. With a new one, from `afakt worker leave --new-key`, it's another worker |
| The supervisor crashes | Its keys and tokens disappear with it, and the instance is `Lost`. The next instance has new ones |
| A worker loses a workload to another one | The next instance has a higher number. The server refuses the old worker's tokens for that workload |
| Somebody steals a workload's token | The supervisor's token lasts 15 minutes, and the proxy's 5. Renewals go on for a day at most, and nothing works after the end of the instance |

On `main`, a stolen token of a supervisor works for up to 24 hours without a renewal and with one for up to 48 hours after the worker last vouched, or until the instance ends, apart from the case of [risk R30](../../../rfcs/0023-spiffe-identities/threat-model.md#each-attack) after a restore of the server's database.

## Tests that have to pass

These run on all three systems before a release that uses certificates and tokens, with one for [each pair of a proof and a route](../../../rfcs/0023-spiffe-identities/threat-model.md#each-pair):

- 100 joins at once with one worker token and different keys create one worker.
- A worker sends the ID of another worker's instance. The server answers as if it didn't exist.
- The server refuses the token of an older or ended instance, or of another service.
- The worker restarts, or the supervisor crashes. After the restart, the supervisor takes orders from the new worker. After the crash, the instance is `Lost`.
- A computer sleeps for three hours, and for 30 days. The worker and then each supervisor get new identities without a person.
- Somebody removes a worker. Its next request fails.
- A guest refuses the certificate of another workload. It accepts the right one, also with a clock three hours behind.
- The guest refuses a host without the hybrid key exchange against quantum computers.

**From inside a guest,** with and without a launch, attempts to connect to another workload or to add a worker have to fail, as do attempts to change a provider's secret or to read one of the supervisor's. Without an `afaktAPI` entry, creating a task or conversation and running a command through the API fail too, and so do the names of the API and of the gateway for tools. A test also sends the placeholder of another workload, and one from a launch that has ended.

## In the first iteration

On `main`, the first iteration has these differences:

- **`afakt workload create --local` makes the ID** from random text, without the prefix. The hostname doesn't follow from it yet.
- **There's a control key,** as this page describes. `create` also makes it, and the supervisor reads it from its standard input.
- **A supervisor of a workload from the server runs on when its worker ends,** in the programs whose names end in `-next`, and takes the next run of the same worker. It accepts that run with the workload's control key and a run that isn't lower. The supervisor has no proof of which worker booted the workload. In the released programs, a supervisor ends with its worker's program.
- **Both ends of the guest's connection show a certificate in today's programs.** For each boot, the supervisor makes two that sign themselves, and puts the guest's files, with its key, into its initrd. They're valid from 1970 to the year 9999, because a guest's clock can be wrong at boot. Each end trusts one exact certificate. The guest sends `hello`, within 2 seconds after its certificate passed. The guest keeps the key only in memory, so a crash of its agent ends the instance. See [one connection for each boot](../../security/controls/one-connection-per-boot.md). `afakt-next` works as [From the guest to the host](#from-the-guest-to-the-host) says.
- **The server's authority doesn't sign the host certificate yet.** Until the supervisor gets its certificate from the server, it makes an authority for each boot in memory and signs that one certificate with it. The authority's key then goes.
- **The supervisor of a local workload in today's `afakt` has no certificate and no token.** On macOS and Linux, today's `afakt-server` takes model requests on a Unix socket (`link.sock`) that only its own user can open. It treats every program of that user as a supervisor. In the new programs, a supervisor gets a token for the workload API from its worker over a pipe. With that token, it gets credentials and records the workspace over TLS, and requests a token for models for its proxy.
- **Only today's `afakt worker` registers itself.** It makes its own ID, registers with its first report on `link.sock`, and after a removal registers again by itself with a new ID. `afakt-worker-next` doesn't. It joins with a worker token, and then shows its certificate on each request.

## Open questions

None. The guest agent [doesn't need a secret](#from-the-guest-to-the-host) to check its host, so it has no key to keep.
