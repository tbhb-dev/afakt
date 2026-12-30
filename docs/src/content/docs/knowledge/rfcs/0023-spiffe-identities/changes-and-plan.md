---
type: RFC Page
title: Changes, build plan, and trials
description: What this RFC replaces in rulings, RFC-0019, architecture pages, and requirements, the ordered build plan in RFC-0018's layout, and the go-spiffe v2.9.0 trial results.
x-afakt-id: 01mb43qha0f9z8xsb7gdm293f4
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, go]
sidebar: {label: Changes and build plan, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Changes, build plan, and trials

## Replaced rulings, pages, and requirements

Every change replaces the old path in the same change and deletes the old code, tests, and docs, following [the rule on changes](../../../../../rules/engineering/changes.yaml).

### Earlier rulings and RFCs

| Source | Replaced | Kept |
| --- | --- | --- |
| Own-CA and launch-token ruling (2026-12-18 and amendment) | Supervisor X.509 client certificate toward the server. Launch-scoped JSON Web Token (JWT) [SVID](../../terms/svid.md) (`workload/<id>/launch/<id>`) bound to a certificate thumbprint | afakt's own authority inside the server using `go-spiffe` v2. Renewal near halfway with a fresh local key. One trust domain per deployment (unless Question 1 changes it) |
| RFC-0019 (workload trust boundary) | Separate X.509 client certificates on the supervisor-server connection and proxy-server connection | Two-process host split (`afakt-workload` and `afakt-workload-proxy`), proxy sandbox, credential delivery from supervisor to proxy, and RFC-0019's lean first version (Unix sockets, no certificates) landing before any part of this RFC |
| [RFC-0009](../0009-credential-brokering/rules.md) | None removed | Adds the `afaktAPI: {}` credential kind for `api.afakt.internal` with `AFAKT_TOKEN` placeholder |
| [RFC-0018](../0018-module-layout/api.md#workers-and-workloads) | Client certificates identifying callers on `worker/v1`, `workload/v1`, and `api.afakt.internal` | Bearer JWT-SVIDs with single-audience verification on all three APIs. Keeps the four API folders (`workers/v1`, `worker/v1`, `workloads/v1`, `workload/v1`) |

### Architecture pages

| Page | What changes after approval |
| --- | --- |
| [Workload identity](../../engineering/architecture/workloads/identity.md) | Supervisor and workload share one SPIFFE ID (`spiffe://<td-name>/workload/<id>`). Connections to the server use JWT-SVIDs instead of client certificates. The guest-proxy connection uses the workload X.509-SVID and public trust bundle in `/run/afakt/guestconn/` with no guest client certificate, replacing the two 1970 to 9999 self-signed certificates. Resolves the open question on guest key storage across agent restarts |
| [Agent identity](../../engineering/architecture/agents/identity.md) | Launch-scoped certificate-bound token replaced by workload-scoped JWT-SVID containing `https://afakt.internal/instance`. Server derives launch and agent from `sub` and `instance` on every `api` and `llm` call. The rule “one principal for each boot” doesn't change |
| [Network credentials](../../engineering/architecture/workloads/network-credentials.md) | Model requests to `llm.afakt.internal` send `Authorization: Bearer <llm-jwt-svid>` on the outer request, replacing the unauthenticated `Afakt-Workload-Id` header |
| [Network egress](../../engineering/architecture/workloads/network-egress.md) | `api.afakt.internal` opens for workloads declaring `afaktAPI: {}`, with `af` checking `AFAKT_TOKEN` and the proxy injecting the `api` JWT-SVID |
| [Supervision](../../engineering/architecture/workloads/supervision.md) and [Kept files](../../engineering/architecture/workloads/kept-files.md) | Saved memory no longer keeps the boot keys of the guest-proxy connection (only the workload's egress CA key remains). Worker adoption and wake from sleep reissue `workload-api` tokens via `POST /v1/starts/{id}/reissue` |
| [Workload scheduling](../../engineering/architecture/workloads/scheduling.md) | `POST /v1/starts/{id}/claim` returns the initial `workload-api` bootstrap token and bundle. Worker reports and claims authenticate with `worker-api` JWT-SVIDs |

### Requirements and security controls

| Record | Status | Proposed update |
| --- | --- | --- |
| [`token-after-launch`](../../../../../requirements/server/token-after-launch.yaml) | Changed | Old text requires refusing a valid token presented over another workload's client certificate. Because server connections no longer use workload client certificates, update the rule so the server refuses any request whose instance isn't active (`claimed` and current) or whose audience doesn't match the receiving API, whatever its expiry. Tests cover ended, superseded, and quarantined instances plus wrong audiences |
| [`launch-token-outside-guest`](../../../../../requirements/supervisor/launch-token-outside-guest.yaml) | Changed | Generalize from one launch token to all workload JWT-SVIDs (`workload-api`, `api`, `llm`) and the X.509-SVID private key: the supervisor and proxy keep them out of the guest and send only the audience-scoped token on requests to the server. `AFAKT_TOKEN` inside the guest contains only the inert placeholder |
| [`launch-of-a-stream`](../../../../../requirements/server/launch-of-a-stream.yaml) | Kept | Still applies to both `llm.afakt.internal` model streams and `api.afakt.internal` REST calls: an older instance's token has its old `instance` number and never binds to a newer launch |
| [`request-without-launch`](../../../../../requirements/server/request-without-launch.yaml) | Kept | Applies to both `llm.afakt.internal` and `api.afakt.internal` for agent workloads (`403 launch-not-running`). One-off workloads still use their configured `llmProfile` and `afaktAPI` entry. Port and telemetry reports travel on `workload-api` |
| [`one-connection-per-boot`](../../engineering/security/controls/one-connection-per-boot.md) | Changed | Verifies the host's X.509-SVID against `/run/afakt/guestconn/bundle.json` and `workload-id` using `WithTime`, without a guest client certificate |
| [`control-key`](../../../../../requirements/supervisor/control-key.yaml) and [C7](../../engineering/security/controls/control-key.md) | Unchanged | Control socket stays protected by the 32-byte control key of each workload |

When a build adds a route, it adds the reference page under `manual/reference/api`. This RFC leaves API manual pages untouched.

## Build plan in RFC-0018's module layout

### Prerequisites and package placement

RFC-0019's first version (Unix sockets, no certificates, brokered GitHub token) lands before every step below. Code goes into [RFC-0018's module layout](../0018-module-layout/index.md#the-folders):

- **`internal/modules/identity/`** (new module): root types (`TrustDomain`, `Bundle`, `EnrollmentKey`), `internal/domain/` (certificate profiles, token claim validation rules), `internal/app/` (CA initialization, certificate request signing, JWT-SVID issuing, key rotation, worker enrollment), `internal/store/` (bundle sequence, active public keys, worker enrollment keys, issued serials), and `afaktserver/` program wiring. Uses the existing secret store port for root, intermediate, and JWT private keys.
- **`internal/platform/spiffe/`** (shared platform helpers): `go-spiffe` v2 wrappers for Transport Layer Security (TLS) 1.3 server and client configs (enforcing `TLS 1.3`, Application-Layer Protocol Negotiation (`ALPN`) `h2`, `X25519MLKEM768`, and `WithTime`), JWT-SVID format pre-checks, and `ParseAndValidate` with single-audience checks. Imported by `workloads`, `httpapi`, `sdk/go`, and `afakt-guest`.
- **`internal/modules/workloads/`**: extends worker enrollment and adoption (`afaktworker/`) plus supervisor token renewal and certificate requests (`afaktworkload/`). Also adds proxy X.509-SVID swapping with `api` and `llm` header injection (`afaktworkloadproxy/`), and guest boot-file checks with `POST /v1/trust-bundle` (`afaktguest/`).
- **`api/worker/v1/`, `api/workload/v1/`, `api/guest/v1/`**, and **`internal/httpapi/`**: OpenAPI definitions alongside generated `sdk/go` types and HTTP middleware for each API's verification order.

### Ordered steps

| Step | Scope | Deletes in the same change | Pass mark |
| --- | --- | --- | --- |
| **0. RFC-0019 first version** | Lean two-process split with Unix sockets and no certificates | None | RFC-0019's first-version pass mark |
| **1. Server authority** | `internal/modules/identity` and `internal/platform/spiffe`: root CA, online intermediate CA, `ES256` JWT signing keys, bundle sequence, and server TLS X.509-SVID | None | Unit and rotation tests verify 4-stage key overlap and strict X.509 and JWT-SVID profiles |
| **2. Worker enrollment and `worker-api` auth** | `POST /v1/enroll`, `POST /v1/token`, permanent enrollment key in OS keychain, JWT middleware on `worker/v1`, bootstrap token on `POST /v1/starts/{id}/claim`, and `POST /v1/starts/{id}/reissue` | Unauthenticated worker ID trust on `worker/v1` | Duplicate join grant fails. The server refuses a wrong worker or stale `run` epoch. Revoking the worker's key stops renewal |
| **3. `workload-api` and supervisor lifecycle** | `POST /v1/token` (JWT issuing, renewal, and certificate request signing), JWT middleware on `GET /v1/starts/{id}/credentials`, halfway renewal with jitter, worker restart adoption reissue, and 3-hour sleep recovery | Query-parameter claim auth on `workload/v1` | Supervisor renews across server restart and worker restart. A simulated 3-hour sleep recovers automatically via worker reissue without sign-in |
| **4. X.509-SVID on guest-proxy connection** | Replace boot `initrd` files with `bundle.json`, `workload-id`, `host-time`. Proxy `x509svid.Source` with live swap. Guest `x509svid.ParseAndVerify` with `WithTime`. Drop guest client cert | Self-signed 1970 to 9999 host and guest cert generation in `guestconn` | Wrong workload ID, wrong CA, and `cA: true` leaf fail on `vz`, `cloud-hypervisor`, and `hcs`. Guests with a 1-hour or 3-hour clock lag still boot. Live cert rotation keeps HTTP/2 alive |
| **5. `api.afakt.internal` and `afaktAPI`** | `afaktAPI: {}` credential kind, `AFAKT_TOKEN` placeholder in `af`, proxy token injection, server launch and agent lookup, and policy chain | Refusal of `api.afakt.internal` for workloads with `afaktAPI` | `af` calls REST API inside a workload. Ended launch gets `403 launch-not-running`. Token never appears in guest memory, files, environment, or logs |
| **6. `llm.afakt.internal` JWT-SVID** | Dedicated `llm` audience token on `POST /v1/llm/requests`, replacing header-based workload ID trust | `Afakt-Workload-Id` header trust in `llmgateway` | Model stream without valid `llm` token or from an ended instance fails. Cross-audience token (`api` or `workload-api`) fails |
| **7. Live bundle push and suspend/resume** | `POST /v1/trust-bundle` on `api/guest/v1`, atomic update in `/run/afakt/guestconn/`, and suspended-instance resume without saved guest-connection keys | Saved guest-connection boot keys in memory snapshots | Running guest accepts a new X.509-SVID signed under a rotated root after bundle push. Resumed VM reconnects after `CLOCK_BOOTTIME` check |

## Trial results

All five trials ran outside the repository on Linux (`amd64`) with `go1.27.5`, `github.com/spiffe/go-spiffe/v2@v2.9.0` (commit [`77c6d2e0`](https://github.com/spiffe/go-spiffe/tree/77c6d2e0c1203e36804e26a02faa8f893d72e7e5)), and `github.com/go-jose/go-jose/v4@v4.1.9` over localhost TCP:

1. **Proposal handshake, reversed HTTP/2, and refusals.** A client parsed a 750-byte SPIFFE bundle (1 ECDSA P-256 root) with `spiffebundle.Parse`, dialed with `tlsconfig.TLSClientConfig(bundle, tlsconfig.AuthorizeID(wantID))` (TLS 1.3, `ALPN` `h2`), and served HTTP/2 back to the listener (`GET /v1/health` returned `200`). A leaf for another workload failed with `unexpected ID`, a leaf from another root failed with `unknown authority`, and a leaf with `cA: true` failed with `leaf certificate with CA flag set to true`.
2. **Guest clock behind by 1 hour and 3 hours.** Stock `tlsconfig.TLSClientConfig` rejected a 1-hour X.509-SVID in both cases (`certificate has expired or is not yet valid`). Replacing `VerifyPeerCertificate` with `x509svid.ParseAndVerify` plus `x509svid.WithTime(hostNow + monotonicElapsed)` and `tlsconfig.AuthorizeID` accepted both (`HTTP/2 200`) while still refusing a certificate expired relative to `hostNow`.
3. **Live certificate renewal.** Swapping the listener's `x509svid.Source` from serial `3001` to a fresh key and serial `3002` mid-session left the open HTTP/2 connection uninterrupted (requests before and after rotation succeeded on serial `3001`), while a new dial negotiated serial `3002` right away.
4. **JWT-SVID with instance claim and wrong audience.** An `ES256` JWT-SVID (408 bytes) with `kid`, `sub`, one `aud`, `exp`, and private claim `https://afakt.internal/instance: 7` passed `jwtsvid.ParseAndValidate` for `spiffe://workload-api.afakt.internal` with the instance claim intact, and failed for `spiffe://api.afakt.internal` with `expected audience`.
5. **Static Go binary size (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`).**

| Binary variant | Default (`-trimpath`) | Delta vs base | Stripped (`-ldflags="-s -w"`) | Delta vs base |
| --- | --- | --- | --- | --- |
| Base (`crypto/tls` + `net/http` + `http2`) | 8,575,471 bytes (8.18 MiB) | Baseline | 5,816,480 bytes (5.55 MiB) | Baseline |
| + `spiffeid`, `x509bundle`, `x509svid`, `tlsconfig` | 8,968,766 bytes (8.55 MiB) | +393,295 bytes (+384 KiB, +4.6%) | 6,111,392 bytes (5.83 MiB) | +294,912 bytes (+288 KiB, +5.1%) |
| + `spiffebundle` (pulls in `go-jose/v4`) | 10,377,005 bytes (9.90 MiB) | +1,801,534 bytes (+1.72 MiB, +21.0%) | 7,069,856 bytes (6.74 MiB) | +1,253,376 bytes (+1.20 MiB, +21.5%) |
