---
type: RFC Page
title: Issuing and lifecycle
description: How a workload gets its identity at the start, how each party renews, and what happens at a resume, a restart, a long sleep, and the end. All lifetimes are in one table.
x-afakt-id: 01mb43qh9xej18b4dtcfz0ebw2
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T20:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Lifecycle, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Issuing and lifecycle

The private key of a worker's or workload's certificate stays in the process that made it. There's one exception. For the guest's connection, the supervisor makes the key, and its proxy uses it. The supervisor's [control key](../../engineering/security/controls/control-key.md) isn't one of these. The workload's folder keeps it, for the [adoption](../../engineering/architecture/workloads/supervision.md#adoption).

## The start of a workload

![With its certificate, the worker claims an instance on the worker API. It gets the receipt, a token for the workload API, the trust bundle, and the address of the workload API. All but the receipt go to the supervisor through a pipe. The supervisor makes a key. With its token, it sends a certificate request to the workload API, which returns a certificate for the workload. Its proxy starts and gets the certificate, the key, the trust bundle, the address of the workload API, and its own tokens. Then the guest boots with files that contain no secret. Its agent connects, and the proxy shows the certificate. After that passes, the agent serves HTTP, and the proxy is its client. The proxy's first call is hello, its second sets the clock, and all others follow.](./issuing.d2)

1. **The worker claims the instance** with `POST /v1/workload-instances/{id}/claim`. If the worker has the reservation, the answer has the receipt. Beside it are a token for the workload API, the trust bundle, and [the address of the workload API](tokens-and-routes.md#services-and-addresses).
2. **The worker starts the supervisor** and passes these three and the [control key](../../engineering/security/controls/control-key.md) through a pipe. The token and the control key are never in an argument or a variable. Only the control key is also in a file, in the workload's folder.
3. **A new key comes next.** With it, the supervisor sends a certificate request to the workload API, and the server signs a certificate for the token's workload.
4. **Then it starts the proxy** and passes it the certificate with its key, the trust bundle for checking the server, that address, and the tokens for the API, the models, and signatures if the spec allows them. It deletes its own copy of the key.
5. **The guest boots** with [two files that aren't secret](authority.md#the-guests-files). The guest agent dials the host and checks the certificate.
6. **Then the guest agent serves HTTP on this connection, and the proxy is the client.** Its first call is `hello`. Once that has its answer, the proxy reports the sign-in, and the supervisor [closes the port](../../engineering/security/controls/one-connection-per-boot.md). The second call, `syncClock`, sets the guest's clock, and all others follow.

A repeated claim gets the same receipt with a new token. The server never stores the token beside the receipt, and neither the token nor the bundle goes through Temporal.

## Renewal

| What | Who renews it | Where | When |
| --- | --- | --- | --- |
| Server's certificate | The server | In its own process | At a handshake, in the second half of the lifetime |
| Worker's certificate | The worker | `POST /v1/token`, worker API | About halfway |
| Token for the workload API | The supervisor | `POST /v1/token`, workload API | About halfway |
| Tokens of the proxy | The supervisor | The same | With less than 90 seconds left, or when the proxy needs one |

**Nobody renews a workload's certificate,** which the supervisor requests before it starts a proxy and again before each further proxy of the same instance, because no service of the server accepts it, and the guest as its one checker [takes the certificate's own start as the time](authority.md#the-guests-check), so even an ended one passes.

- **About halfway means a random moment** between 40% and 60% of the lifetime. Otherwise, all workers that start together would also renew together.
- **A supervisor renews by itself for 24 hours at most.** At a claim and at `reissue`, the server writes its own time into the token's claim `vouched_at`. A renewal copies that time, and never moves it. When it's more than 24 hours ago by the server's clock, `POST /v1/token` answers 401. From then on, the way is the same as after a sleep, through the worker. A stolen token can't go on for as long as the instance runs.
- **Clients count a token's time from its arrival,** so their clock doesn't matter for it.
- **After a failure,** a client tries again after 1 second, and then after twice as long each time, up to 1 minute, each with a random part.
- **The wait goes back to 1 second** when a new connection to the server opens, and when a request gets 401. A new worker on the control socket has the same effect. In trials with stand-ins for the server and the worker, a supervisor then had a new token about 2 seconds after the server was back. Without this rule, that took 17 to 45 seconds.
- **With its new tokens, the proxy also gets the current trust bundle.** Otherwise, it couldn't check the server after a change of the authority.
- **A worker's new certificate needs a new connection,** because the two ends exchange certificates when a connection opens. After a renewal, new requests use a new connection, and the old one closes after its last answer. A supervisor or a proxy needs none for a new token, because the server checks a token at each request.
- **A long request keeps its old proof in use.** For that reason, the supervisor opens its long request again with each new token, and a worker does so after its renewal. The server also [checks the end of a certificate at each request](tokens-and-routes.md#checks-of-a-certificate).
- **An outage longer than a proof's life doesn't heal by itself.** For a supervisor and its proxy, the way is [through the worker](#three-hours-of-sleep), with `reissue`. A worker uses its lasting key. No person has to do anything.
- **A stop never waits for a renewal.**

## Resume from saved memory

A resume continues the same instance with a new supervisor and a new proxy. The saved memory has no key and no token of an identity. For programs in the guest, the new proxy has the old one's certificate authority, because that key waits in the encrypted file with the saved memory, as in [RFC-0019](../0019-workload-trust-boundary/processes.md#suspended-instances).

1. With its claim of the resume, the worker gets a new token. The instance number is the same.
2. As at a start, the new supervisor gets a new certificate, and passes its proxy everything in step 4 there, also the trust bundle.
3. The guest agent loses its connection and dials again. It checks the new certificate with the files that it has.
4. First, the proxy calls `hello`, and then `syncClock`, which sets the guest's clock.

If the check fails, because [somebody replaced the authority](authority.md#a-guest-and-a-new-authority) in the meantime, the worker discards the memory and starts a new instance from the disks.

## Restarts

**The worker restarts.** Meanwhile, supervisors run on, and renew their tokens by themselves.

1. At its start, the new process raises the [run number](tokens-and-routes.md#the-run-of-a-worker).
2. With the lasting key, it gets a certificate.
3. Each supervisor changes over to it through the control socket, as [today](../../engineering/architecture/workloads/supervision.md#adoption). A supervisor then refuses a worker with a lower run number.

**The server restarts.** Certificates and tokens still work, because the server [keeps its token key](authority.md#keys). Workers, supervisors, and proxies only connect again. A restart within the life of a token doesn't need the worker.

**The worker is necessary after each outage that lasts longer than the token,** such as a sleep, or 20 minutes without the server. No 401 comes then, because a supervisor doesn't send a token that has run out. Without a request to the server first, it takes the way through the worker:

1. The supervisor's question goes to its worker through the control socket, and the worker sends `POST /v1/workload-instances/{id}/reissue`.
2. With the new token, the supervisor gets new ones for the proxy.

**The question goes over a connection that the worker opened.** The worker keeps one connection open to each control socket, and the supervisor asks on it. Each question has an ID. A question without an answer goes to the next worker that connects. The supervisor drops a line that broke off.

**A token can also be void before its end.** That happens when the server no longer has the public half of its key, for example after somebody [restored an older database](security.md#after-a-restore). A supervisor's next request that reaches the server then gets 401, and it takes the same way.

**A program's request waits in the proxy for a new token only while the supervisor has a connection to the server,** and for 5 seconds at most (proposed). Then the program gets 503 with `Retry-After: 1`, or with `Retry-After: 5` for a model request.

**The proxy's own request may get the 401 first.** Then it requests new tokens from its supervisor, which goes through the same steps. It doesn't send its request again, because it hasn't kept the body. The program gets 503 at once, and `af` or the harness tries again. That has `Retry-After: 1`, and for a model request `Retry-After: 5`, because a harness can otherwise [give up after about half a minute](../../engineering/architecture/secrets/failures.md). No program sees the 401, which a harness could take for a failed sign-in. For models, the header `Afakt-Llm-Gateway-Error` tells the server's own 401 from [a provider's](../../engineering/architecture/workloads/network-credentials.md#errors), which goes on to the harness.

If the worker is away too, a workload whose token has run out or is void has no models and no API until the worker is back. Its containers run on.

**Both restart at once.** The worker waits for the server, and gets a certificate with its lasting key. Supervisors whose tokens still work only connect again. The others wait for the worker, which then gets a new token for each.

**A supervisor crashes.** Its keys and tokens go with it, and the instance is `Lost`. Its successor has a new number.

## Three hours of sleep

A laptop with a worker and a running agent sleeps for three hours.

1. During the sleep, every certificate and every token runs out.
2. After the laptop wakes up, the worker's requests fail. It proves its [lasting key](joining.md#the-signed-statement) and gets a new certificate.
3. A supervisor can't renew with a token that has run out, so it [asks its worker](#restarts) through the control socket, without a request to the server first.
4. On `POST /v1/workload-instances/{id}/reissue`, the server checks that the instance is still on this worker and hasn't ended. The answer has a new token.
5. With that, the supervisor gets only new tokens for the proxy, and no new certificate.
6. The guest's connection never closed. Its clock is late, and the supervisor corrects that, [as today](../../engineering/faults/mac-sleeps.md).

**Nobody signs in.** The first `af` after that may take some seconds, because a request waits up to 5 seconds (proposed) in the proxy for a token. Without one by then, it gets 503, and `af` tries again.

**If the instance ended during the sleep,** for example at its time limit, step 4 gets 403 with `InstanceEnded`. The worker passes that answer to the supervisor, which [ends everything](#the-end-of-an-instance).

## The end of an instance

**An instance's tokens stop working when the server records its end,** whatever their expiry says. That goes for a stop, a quarantine, a crash, and a newer instance. The server also closes the instance's open requests.

**Values that are already in the proxy don't stop with the tokens.** The proxy goes on using them at outside sites until it forgets them, which trials on Linux, macOS, and Windows showed. For that reason, when the server answers `InstanceEnded` or `InstanceSuperseded`, the supervisor tells the proxy to forget every value at once. Then it ends the proxy and the virtual machine itself, without waiting for its worker.

## Lifetimes

These are constants in one file of the module `identity`. They can become settings later.

| What | Value |
| --- | --- |
| Join token | 5 minutes |
| Worker's signed statement | 10 minutes |
| Certificate of the server, a worker, or a workload | 1 hour, valid from 10 minutes before its issue |
| Token for the workload API | 15 minutes |
| A token of the proxy | 5 minutes |
| Renewals of a supervisor without its worker | 24 hours |
| Difference of clocks that a token's check allows | 1 minute |
| Authority's certificate | 10 years |
| Token key | Signs for 1 day, also over restarts, and checks tokens for 1 hour more. It signs for a second day if the server can't make the next one |
| Lasting key | Until somebody removes the worker |

**For now, `main` has 24 hours for the token of the workload API, and a replaced token key still counts for 25 hours.** These values hold until supervisors renew their tokens, because a workload lives for 24 hours at most, and so its token doesn't end before it.

On `main`, a stolen token of a supervisor works for up to 24 hours without a renewal and with one for up to 48 hours after the worker last vouched, or until the instance ends.

## When something fails

| Failure | Result |
| --- | --- |
| A worker's clock is more than 10 minutes behind the server's, or about half an hour ahead | The worker refuses the server's certificate before it sends anything. It says so with its own time, and tries again |
| The clock is so far behind that the statement ended more than the permitted minute ago, but the server's certificate is old enough to pass | The server refuses the [signed statement](joining.md#the-signed-statement) with 401 and `StatementExpired`. The worker says so with its own time, and tries again with a new statement. It never sets the computer's clock |
| The server is away | Containers run on. Everything that needs the server fails, and works again after the next try. After an outage longer than a token, that's by way of the worker |
| The worker is away | Supervisors renew by themselves for up to 24 hours. After an outage that lasts longer than their token, such as a sleep, they need the worker |
| Somebody locked the keychain before the worker's start | The worker says so and tries again each minute. [Its supervisors run on](../../engineering/faults/keychain-locked.md) |
| Somebody replaced the authority | It can't check the server anymore. It joins again with `afakt worker leave` and a new token, and [stays the same worker](joining.md#a-token-works-once) |
