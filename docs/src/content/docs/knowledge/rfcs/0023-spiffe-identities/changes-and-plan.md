---
type: RFC Page
title: Changes and build plan
description: What this RFC replaces in earlier decisions, RFCs, architecture pages, and requirements, the steps to build it, and the results of the trials.
x-afakt-id: 01mb43qha0f9z8xsb7gdm293f4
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
tags: [workloads, security, go]
sidebar: {label: Changes and plan, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Changes and build plan

Each step replaces the old way in one change, and removes its code, tests, and pages.

## Earlier decisions and RFCs

| Source | Replaced | Kept |
| --- | --- | --- |
| The decision for afakt's own authority, and for a token of each launch | The offline root with an intermediate. The server has [one key](authority.md#one-key-and-no-intermediate) instead. The supervisor's certificate toward the server. The token's subject was a launch, and is now the workload with the number of its instance | An authority in the server, `go-spiffe`, a certificate request, whose key never leaves the process, and renewal near halfway, apart from a workload's certificate |
| [RFC-0019](../0019-workload-trust-boundary/processes.md#connections-to-the-server) | A certificate for each of the two connections to the server. Tokens replace them | Two processes, two connections, the proxy's sandbox, and the way of a credential |
| [RFC-0009](../0009-credential-brokering/rules.md) | Nothing | It gets one more kind, `afaktAPI` |
| [RFC-0018](../0018-module-layout/api.md#workers-and-workloads) | The certificate as proof on `workload/v1`. That's a token now | The certificate as proof on `worker/v1`, and all folders |
| [RFC-0022](../0022-passkeys-and-oauth/security.md#who-never-gets-in-this-way) | The server knows a workload by its token, and no longer by the supervisor's connection | The rest. The server knows a worker by its certificate, as that page says |

## Architecture pages

| Page | What changes |
| --- | --- |
| [Workload identity](../../engineering/architecture/workloads/identity.md) | The table of identities, the way of a certificate, the join, the keys, and the guest's connection without a client certificate |
| [Agent identity](../../engineering/architecture/agents/identity.md) | The launch token goes. The workload's token takes its place |
| [Network credentials](../../engineering/architecture/workloads/network-credentials.md) | A model request has a token in place of the header `Afakt-Workload-Id` |
| [Network egress](../../engineering/architecture/workloads/network-egress.md) | `api.afakt.internal` opens for a workload with an `afaktAPI` entry |
| [Supervision](../../engineering/architecture/workloads/supervision.md) and [kept files](../../engineering/architecture/workloads/kept-files.md) | Saved memory has no key of the guest's connection. The key of the workload's certificate authority stays in its file |
| [Security records](../../engineering/security/index.md) | The [new threats, controls, and boundaries](threat-model.md), once a step is on `main`. A1 gets a link to A9. AF7 goes |
| [Audited actions](../../engineering/architecture/audit/actions.md) | The [new records](security.md#records) |
| [Command standard](../../../../../rules/engineering/go/cli.yaml#go-cli-007) | The nouns `token` and `authority`, and the verbs `join` and `leave` |
| [Workload scheduling](../../engineering/architecture/workloads/scheduling.md) | The join creates a worker, and not its first report. The server makes the ID |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | A worker token in place of the grant, and one address for each service |

## Requirements and controls

| Record | What changes |
| --- | --- |
| [`token-after-launch`](../../../../../requirements/server/token-after-launch.yaml) | The old text has the certificate of another workload. Now the server refuses a token whose instance has ended or isn't the newest, and one for another service |
| [`launch-token-outside-guest`](../../../../../requirements/supervisor/launch-token-outside-guest.yaml) | It covers each token of a workload, and the key of its certificate |
| [`launch-of-a-stream`](../../../../../requirements/server/launch-of-a-stream.yaml) and [`request-without-launch`](../../../../../requirements/server/request-without-launch.yaml) | They also cover requests to the API |
| [`removed-worker-registers-anew`](../../../../../requirements/worker/removed-worker-registers-anew.yaml) | A removed worker no longer registers by itself. It needs a new token, and still gets a new ID |
| [C5](../../engineering/security/controls/one-connection-per-boot.md) | The guest checks the host's certificate, and shows none |
| [`control-key`](../../../../../requirements/supervisor/control-key.yaml) and [C7](../../engineering/security/controls/control-key.md) | Nothing. The control socket keeps its key |

The threat model has [14 new requirements](threat-model.md#requirements). New pages under `engineering/faults/` cover a worker token that somebody else has used, two workers with one key, a certificate that isn't on the server's list, and a worker that can't check its server anymore. Five more cover a supervisor that has renewed for 24 hours without its worker, a clock that the server refuses, a join that broke off, a signing that fails after the join's transaction, and a `reissue` that fails after a long outage.

The page for each new route in `manual/reference/api` comes with the step that builds the route.

## Folders

This follows [RFC-0018](../0018-module-layout/index.md#the-folders).

| Place | Content |
| --- | --- |
| `internal/modules/identity/` (new) | The authority, the token key, signing, the list of issued certificates, and the constants for all lifetimes. The authority's key goes through the secret store |
| `internal/platform/spiffe/` (new) | The checks of certificates and tokens for every program. It's the only importer of `go-spiffe` |
| `internal/modules/workloads/` | Worker tokens and the join, beside the record of a worker. Renewal in the worker and the supervisor, the proxy's tokens, and the guest's check |
| `api/worker/v1/`, `api/workload/v1/`, and `api/workers/v1/` | The routes |

**The join is in `workloads`,** because one transaction uses the token up and creates the worker. In RFC-0018, [records that must commit together](../0018-module-layout/rules.md#records-and-events) belong to one module, and a transaction doesn't call another one. `identity` signs after the transaction. If that fails, the worker exists without a certificate. The same lasting key asks again and [gets the same worker](joining.md#a-token-works-once).

`go-spiffe` v2.9.0 is in afakt's modules already, because another module needs it.

## Steps

Step 1 can start beside [RFC-0019's first version](../0019-workload-trust-boundary/steps.md#the-first-version), because the two don't share code. The other steps come after that version. Steps 1 to 3 are RFC-0019's [encrypted connections](../0019-workload-trust-boundary/steps.md#the-steps), which come right after it. Each step is useful without the next one. Step 1 is the largest, with three pull requests. They're the authority with every check, the worker API with the join, and last the change of the old routes.

| Step | Contains | Replaces | Done when |
| --- | --- | --- | --- |
| **1. A worker joins** | The authority, the token key, [each check](threat-model.md#each-pair) with its test, the worker API at its own address, worker tokens, the question, the join, renewal, the lasting key, and the records | The worker's ID in reports and claims, and `link.sock` for workers | A worker on a second computer joins with the pasted command and takes a workload. It goes on after three hours of sleep. A removed one fails with its next request |
| **2. A supervisor has a token** | The workload API at its own address, that address and the token with a claim, renewal, and `reissue` | The worker's ID and claim in the address of the credentials | Workloads on a second computer can have `credentials`. An ended instance gets nothing. After a restart of the server, a supervisor's token still works. After an outage longer than the token, it gets a new one. Both times, it has its values again within 5 seconds from the moment when the server answers again |
| **3. Model requests with a token** | The audience `llm` | The header `Afakt-Workload-Id`, and `link.sock` | A token for another service, or of an ended instance, fails |
| **4. `af` calls the API** | `afaktAPI`, the address of the REST API, the audience `api`, the launch of a request, and the kinds of caller on each route | The refusal of `api.afakt.internal` | `af` gets an answer from the API in a workload, and a refusal from every route for workers |
| **5. The guest checks a certificate** | The guest's two files and its check | Both certificates of each boot, which sign themselves | A certificate of another workload fails on each system. The right one passes, also with a clock three hours behind |

**In step 1, a worker opens a new connection after each renewal,** and opens its long requests again on it, because Transport Layer Security (TLS) checks a certificate only at the handshake.

**In step 5, the guest's part comes first.** Until the proxy has the server's certificate, the host signs with an authority of that boot.

**Some checks belong to these steps although nobody would miss them in ordinary use.** They're the exact names, the check at each request, and the list of issued certificates. The server also has to leave out session tickets, and a test has to search the logs for secrets. Otherwise, somebody could get another party's rights or credentials.

**The ratings also rely on the proxy's sandbox,** which the step [The sandbox](../0019-workload-trust-boundary/steps.md#the-steps) of RFC-0019 brings. Until then, a guest that compromises its proxy has the rights of the user's account, and can take every identity on that computer.

### Later

| What | When |
| --- | --- |
| A planned [change of the authority](authority.md#changing-the-authority) | Within 10 years, or with the first deployment that can't join its workers again by hand |
| [A token with a key](security.md#a-plain-token-or-one-with-a-key), and limits for each network address | Before anybody opens the worker API or the workload API to the internet |
| An approval with a passkey for a worker token from another computer | With the [approvals](../0022-passkeys-and-oauth/steps.md#order) of RFC-0022 |
| A narrower scope and a role for workers | With the second person |
| The web UI's page for workers, which creates the same command | After the sign-in of RFC-0022 |
| An identity for the service for artifacts | With its design |
| An intermediate for each server | With a second server |
| Lifetimes as settings | When somebody needs another value |

## Trial results

All trials ran outside the repository, on one busy Linux host, over connections to the same host. They used `go-spiffe` v2.9.0 and keys made for them.

### Second round

This round followed the [threat model](threat-model.md), with Go 1.27.5 and `go-jose` v4.1.9.

1. **Tokens at the wrong place.** 25 kinds of token went to the join, the workload API, the route for models, the REST API, and the route for the signed statement. With one audience for each place, the library refused all five ordinary kinds everywhere but at their own place. It accepted these, and afakt's checks around it refused them:

   | Token | The library alone | With afakt's checks |
   | --- | --- | --- |
   | One with the audiences of the API and of the workload API | Accepted by both | Refused by both |
   | A workload's token with the audience of the worker API, at the join | Accepted | Refused, because of its subject |
   | No instance, or one that isn't a number | Accepted | Refused |
   | Another field in the header, such as `jku` | Accepted, and ignored the field | Refused |
   | No `typ` | Accepted | Refused |

   Both refused `alg` with `none`, a signature with the public key as a shared secret, another algorithm, a key inside the header, a token from another deployment, and one signed before a restart. A token that had ended 30 seconds ago still passed, because the library allows for one minute.

2. **A wrong server at a join.** With the library's check for any member of the trust domain, a worker's certificate and a workload's certificate both passed, and got the request that would have had the join token. With the exact ID, both failed, and no request got to their listeners.

3. **Certificates at the worker API.** With the check for any member, a workload, the server, and an ID with a longer path all got in. With the check for `/worker/ID`, none did. A certificate signed with a copy of the authority's key passed every check but the list of issued certificates.

4. **Open connections.** After a certificate had ended, requests on the open connection still worked. They failed once the handler compared the time at each request.

5. **Resumed sessions.** With the library's configuration for a server, a client resumed its session, and the server didn't call its check of the certificate again. With `SessionTicketsDisabled`, it did.

6. **Certificate requests.** One had the names `/server` and another worker's ID. Another wanted to be an authority. Code that copied from the request issued a certificate for `/server`, and an authority that then signed a valid `/server` itself. A path length of 0 in the authority's certificate stopped the second one. Code that took only the public key issued an ordinary certificate for the worker.

7. **One key or two.** A certificate from a stolen intermediate still passed after the server had switched to a new intermediate. It failed 31 days later, or at once with another root in the bundle. With one key, a new authority in the bundle had the same effect.

8. **The guest's check.** With the certificate's own start as the time, the right certificate passed, and also after its end. The check refused those of another workload and of another authority, and the authority's own. With a clock three hours behind, the usual check refused the right one. A certificate that starts a minute before its authority fails too. That's the reason for an authority that's valid from the day before.

9. **Joins at once.** Of 100 joins with one token and different keys, one got a worker, in SQLite with one conditional update. 100 with the same key got the same worker. A name in use didn't use up the token.

10. **The signed statement.** It failed with another certificate request, and for another worker.

11. **Sizes and speed.** The join token had 374 bytes, and the whole string 1,620 characters. `sh` and `bash` passed it on unchanged. On one thread of the busy host, the server issued about 1,100 certificates a second, and checked about 2,800 tokens. One client at a time got through about 250 handshakes a second, with both ends on this host. A token that was too long failed about 1,200 times faster than one with a wrong signature.

**Not tried:** PowerShell, `zsh`, `fish`, macOS, Windows, a real sleep, a real virtual machine, PostgreSQL, and a keychain. The code of the trials was a stand-in for afakt's.

### First round

All five trials ran outside the repository on Linux (`amd64`) with `go1.27.5`, `github.com/spiffe/go-spiffe/v2@v2.9.0` (commit [`77c6d2e0`](https://github.com/spiffe/go-spiffe/tree/77c6d2e0c1203e36804e26a02faa8f893d72e7e5)), and `github.com/go-jose/go-jose/v4@v4.1.9` over localhost TCP:

1. **Proposal handshake, reversed HTTP/2, and refusals.** A client parsed a 750-byte SPIFFE bundle (1 ECDSA P-256 root) with `spiffebundle.Parse`, dialed with Transport Layer Security (TLS) and `tlsconfig.TLSClientConfig(bundle, tlsconfig.AuthorizeID(wantID))` (TLS 1.3, `ALPN` `h2`), and served HTTP/2 back to the listener (`GET /v1/health` returned `200`). A leaf for another workload failed with `unexpected ID`, a leaf from another root failed with `unknown authority`, and a leaf with `cA: true` failed with `leaf certificate with CA flag set to true`.
2. **Guest clock behind by 1 hour and 3 hours.** Stock `tlsconfig.TLSClientConfig` rejected a 1-hour X.509-SVID in both cases (`certificate has expired or is not yet valid`). Replacing `VerifyPeerCertificate` with `x509svid.ParseAndVerify` plus `x509svid.WithTime(hostNow + monotonicElapsed)` and `tlsconfig.AuthorizeID` accepted both (`HTTP/2 200`) while still refusing a certificate expired relative to `hostNow`.
3. **Live certificate renewal.** Swapping the listener's `x509svid.Source` from serial `3001` to a fresh key and serial `3002` mid-session left the open HTTP/2 connection uninterrupted (requests before and after rotation succeeded on serial `3001`), while a new dial negotiated serial `3002` right away.
4. **JSON Web Token (JWT) SVID with instance claim and wrong audience.** An `ES256` JWT-SVID (408 bytes) with `kid`, `sub`, one `aud`, `exp`, and private claim `https://afakt.internal/instance: 7` passed `jwtsvid.ParseAndValidate` for `spiffe://workload-api.afakt.internal` with the instance claim intact, and failed for `spiffe://api.afakt.internal` with `expected audience`.
5. **Static Go binary size (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`).**

| Binary variant | Default (`-trimpath`) | Delta vs base | Stripped (`-ldflags="-s -w"`) | Delta vs base |
| --- | --- | --- | --- | --- |
| Base (`crypto/tls` + `net/http` + `http2`) | 8,575,471 bytes (8.18 MiB) | Baseline | 5,816,480 bytes (5.55 MiB) | Baseline |
| + `spiffeid`, `x509bundle`, `x509svid`, `tlsconfig` | 8,968,766 bytes (8.55 MiB) | +393,295 bytes (+384 KiB, +4.6%) | 6,111,392 bytes (5.83 MiB) | +294,912 bytes (+288 KiB, +5.1%) |
| + `spiffebundle` (pulls in `go-jose/v4`) | 10,377,005 bytes (9.90 MiB) | +1,801,534 bytes (+1.72 MiB, +21.0%) | 7,069,856 bytes (6.74 MiB) | +1,253,376 bytes (+1.20 MiB, +21.5%) |
