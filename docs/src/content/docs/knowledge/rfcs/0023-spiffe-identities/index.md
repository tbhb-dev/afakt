---
type: RFC
title: SPIFFE identities for workers, supervisors, and workloads
description: Proposes identities from afakt's own authority. A worker joins with one pasted command and then shows a certificate, a supervisor shows a token, and the guest has no secret.
x-afakt-id: 01mb43qh9vfyc9k8rkgzwgq5bp
x-afakt-label: RFC-0023
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
tags: [workloads, security, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# SPIFFE identities for workers, supervisors, and workloads

## Summary

On `main`, a request to the server says which worker or workload it comes from, and the server believes it. That works because only programs of the server's own user can open its socket. It stops working with a worker on another computer, and an agent can't call afakt's API at all.

This RFC gives each part of afakt an identity that it can prove, in the [SPIFFE](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE-ID.md) standard. An identity is a name such as `spiffe://prod.example.com/worker/ID`, and an [SVID](../../terms/svid.md) proves it. That's either a certificate with a private key (X.509-SVID) or a signed JSON Web Token (JWT), called a JWT-SVID.

1. **The server is the authority.** It signs each certificate itself with Go's `crypto/x509`, and each token with `go-jose`. The library [`go-spiffe`](authority.md#the-servers-authority) only parses and checks them. A deployment doesn't need another service for that.
2. **A worker joins with one pasted command.** The operator creates a worker token on the server and runs the printed command on the worker's computer. The token works once, for five minutes.
3. **A worker then shows a certificate,** which lasts an hour. With a lasting key in the keychain, it gets a new one after a long sleep, and nobody signs in.
4. **A supervisor shows a token.** It has the workload's ID and the number of its instance, so an old instance can't pass for a new one.
5. **The workload proxy gets less.** It has the certificate for the guest's connection, and one short token each for afakt's API and for the models. It can't renew anything.
6. **The guest has no secret.** It checks that its host is the right one, and doesn't have to prove anything itself.
7. **The server looks up the launch and the agent.** No token names them.

**An agent's ordinary day looks like this:** an agent runs `af`, which calls afakt's API with a token that the proxy adds. The laptop sleeps for three hours, and every certificate and token runs out. After it wakes up, [the worker proves its lasting key](lifecycle.md#three-hours-of-sleep), and the next `af` works.

The operator decided these points on 2026-12-30:

- A workload's token has the number of its instance.
- The proxy gets only the X.509-SVID with its key, and the tokens for the API and the models. The token for the workload API stays with the supervisor.
- The supervisor makes its own key, and sends a certificate request.
- The worker has a lasting key for new identities after a long sleep or a restart.
- Each deployment has a trust domain of its own, and nobody renames it.
- [A worker joins](joining.md) with a token from the command line first. The web UI's page for workers comes later.
- Each service of the server has [a listener and an address of its own](tokens-and-routes.md#services-and-addresses).
- [Lifetimes](lifecycle.md#lifetimes) can become settings later. The first build has them as constants in one place.

**Everything else in these pages is a proposal.** Nobody has built any of it. The [first version of RFC-0019](../0019-workload-trust-boundary/steps.md#the-first-version) comes before this one.

## The join

```console
$ afakt worker token create
Run this on the worker's computer within 5 minutes. It works once.

  echo afakt_wt_eyJhZGRyZXNzIjoiaHR0cHM6Ly93b3JrZXIt… | afakt worker join -
```

```console
$ echo afakt_wt_eyJhZGRyZXNzIjoiaHR0cHM6Ly93b3JrZXIt… | afakt worker join -
Server:        https://worker-api.example.com:8443
Trust domain:  prod.example.com

This server can then run virtual machines on this computer and use its network.
Join it? [y/N] y
Joined prod.example.com as worker-example.
```

## Parties and identities

In these pages, the trust domain is `prod.example.com`. It's made up, and it isn't an address.

| Party | SPIFFE ID | What it shows | Where the secret part is |
| --- | --- | --- | --- |
| Server | `spiffe://prod.example.com/server` | X.509-SVID | [Its authority's key](authority.md#keys) in the secret store |
| Worker token | `spiffe://prod.example.com/worker-token/ID` | JWT-SVID, once | In the pasted command |
| Worker | `spiffe://prod.example.com/worker/ID` | X.509-SVID. After a long sleep, a statement signed with the lasting key | Certificate key in memory. Lasting key in [the keychain](joining.md#the-lasting-key) |
| Supervisor, `afakt-workload` | `spiffe://prod.example.com/workload/ID` | JWT-SVID for the workload API | Memory |
| Workload proxy, `afakt-workload-proxy` | The same as its supervisor | X.509-SVID toward the guest. JWT-SVIDs for the API and the models toward the server | Memory |
| Guest | None | Nothing | It has no secret |

**The supervisor and its proxy have one name and different rights.** A token is for one service. The proxy doesn't get the one for the workload API. The separate name `workload/ID/supervisor` in [workload identity](../../engineering/architecture/workloads/identity.md#identities) goes.

## Pages

| Page | Covers |
| --- | --- |
| [Authority and trust domain](authority.md) | The server's two keys, what a certificate looks like, the name of the trust domain, and how a guest checks its host |
| [Joining a worker](joining.md) | The worker token, the pasted string, each request, and the lasting key |
| [Issuing and lifecycle](lifecycle.md) | The start of a workload, renewal, sleep, restarts, and all lifetimes |
| [Tokens and routes](tokens-and-routes.md) | Services and addresses, audiences, claims, the checks, every route, and policies |
| [Security](security.md) | The risks with their limits, a plan for a stolen key, and what the operator accepts |
| [Threat model](threat-model.md) | The tables behind it: actors, boundaries, assets, ratings, each attack, each pair of proofs, and requirements |
| [Changes and build plan](changes-and-plan.md) | What this replaces, the steps, and the results of the trials |

## Changes from the threat model

- **[One key](authority.md#one-key-and-no-intermediate) signs certificates,** without an intermediate. A second key in the same server wouldn't protect more.
- **[The token key](authority.md#keys) is only in memory.** It can't be in a backup, and a restored database brings no token back.
- **The guest has less to do.** It never updates its trust bundle, and [doesn't need a clock](authority.md#the-guests-check).
- **The server checks a worker at [each request](tokens-and-routes.md#checks-of-a-certificate),** and knows every certificate that it issued.
- **A supervisor needs its worker [once a day](lifecycle.md#renewal).** A stolen token can't renew itself forever.
- **[A question](joining.md#the-question-before-a-join) comes before a join.**

## Questions for the operator

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | Is the kind of credential for afakt's own API called `afaktAPI` or `afaktJWT`? | `afaktAPI`. The other [kinds](../0009-credential-brokering/rules.md#one-kind-for-each-entry) have the name of what they open, and not of the format |
| 2 | Is the token for the workload API a plain bearer token, or does it work only with a key of the supervisor? | [Plain](security.md#a-plain-token-or-one-with-a-key). It's only in the memory of programs that you trust, and on encrypted connections |
| 3 | Your sketch has a SPIFFE bundle in JSON for the guest. May it get the same certificates in the `PEM` format? | Yes. The bundle's sequence number only helps with an update, and [a running guest gets none](authority.md#a-guest-and-a-new-authority). `PEM` also saves about 0.9 MiB in the guest's program |
| 4 | An earlier decision has an offline root and an intermediate. Is [one key](authority.md#one-key-and-no-intermediate) in the server enough for the first version? | Yes. The offline root would need your signature each month, and a stolen intermediate would still work until its end |
| 5 | May `afakt worker join` [ask before it joins](joining.md#the-question-before-a-join)? It's one more key to press after the paste | Yes. Otherwise, one wrong paste gives your computer to somebody else's server |

**Model requests have an audience of their own,** and that's no longer a question. The proxy may not have the token for the workload API, and one for the REST API would let a workload without an `afaktAPI` entry call it.
