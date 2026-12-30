---
type: RFC Page
title: Changes and build plan
description: What this RFC replaces in earlier decisions, RFCs, architecture pages, and requirements, the steps to build it, and the results of the trials.
x-afakt-id: 01mb43qha0f9z8xsb7gdm293f4
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T19:45:00Z"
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
| The decision for afakt's own authority, and for a token of each launch | The supervisor's certificate toward the server. The token's subject was a launch, and is now the workload with the number of its instance | An authority in the server, `go-spiffe`, a certificate request, whose key never leaves the process, and renewal near halfway |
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
| [Supervision](../../engineering/architecture/workloads/supervision.md) and [kept files](../../engineering/architecture/workloads/kept-files.md) | Saved memory has no key of the guest's connection |
| [Workload scheduling](../../engineering/architecture/workloads/scheduling.md) | The join creates a worker, and not its first report. The server makes the ID |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | A worker token in place of the grant, and one address for each service |

## Requirements and controls

| Record | What changes |
| --- | --- |
| [`token-after-launch`](../../../../../requirements/server/token-after-launch.yaml) | The old text has the certificate of another workload. Now the server refuses a token whose instance has ended or isn't the newest, and one for another service |
| [`launch-token-outside-guest`](../../../../../requirements/supervisor/launch-token-outside-guest.yaml) | It covers each token of a workload, and the key of its certificate |
| [`launch-of-a-stream`](../../../../../requirements/server/launch-of-a-stream.yaml) and [`request-without-launch`](../../../../../requirements/server/request-without-launch.yaml) | They also cover requests to the API |
| [C5](../../engineering/security/controls/one-connection-per-boot.md) | The guest checks the host's certificate, and shows none |
| [`control-key`](../../../../../requirements/supervisor/control-key.yaml) and [C7](../../engineering/security/controls/control-key.md) | Nothing. The control socket keeps its key |

The page for each new route in `manual/reference/api` comes with the step that builds the route.

## Folders

This follows [RFC-0018](../0018-module-layout/index.md#the-folders).

| Place | Content |
| --- | --- |
| `internal/modules/identity/` (new) | The authority, worker tokens, joining, issuing, and the constants for all lifetimes. The keys go through the secret store |
| `internal/platform/spiffe/` (new) | The checks of certificates and tokens for every program. It's the only importer of `go-spiffe` |
| `internal/modules/workloads/` | Renewal in the worker and the supervisor, the proxy's tokens, and the guest's check |
| `api/worker/v1/`, `api/workload/v1/`, and `api/workers/v1/` | The routes |

`go-spiffe` v2.9.0 is in afakt's modules already, because another module needs it.

## Steps

RFC-0019's first version comes before the first step. Each step is useful without the next one.

| Step | Contains | Replaces | Done when |
| --- | --- | --- | --- |
| **1. A worker joins** | The authority, the worker API at its own address, worker tokens, the join, renewal, and the lasting key | The worker's ID in reports and claims, and `link.sock` for workers | A worker on a second computer joins with the pasted command and takes a workload. It goes on after three hours of sleep |
| **2. A supervisor has a token** | The workload API at its own address, the token with a claim, renewal, and `reissue` | The worker's ID and claim in the address of the credentials | Workloads on a second computer can have `credentials`. An ended instance gets nothing |
| **3. Model requests with a token** | The audience `llm` | The header `Afakt-Workload-Id`, and `link.sock` | A token for another service, or of an ended instance, fails |
| **4. `af` calls the API** | `afaktAPI`, the audience `api`, the launch of a request, and the kinds of caller for each route | The refusal of `api.afakt.internal` | `af` gets an answer from the API in a workload |
| **5. The guest checks a certificate** | The guest's new files and its check | Both certificates of each boot, which sign themselves | A certificate of another workload fails on each system, also with a clock three hours behind |
| **6. A change of the root** | Adding, switching, and removing a key, and the guest's new route | | A running guest accepts a certificate under the new root |

Later, the web UI's page for workers can create a token.

## Trial results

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
