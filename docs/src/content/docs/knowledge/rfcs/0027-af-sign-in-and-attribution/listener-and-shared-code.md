---
type: RFC Page
title: Listener, routes, shared code, and build plan
description: The listener and its future with RFC-0022, the route allowlist, how the everyday command-line program shares code with worker join without importing workloads, and the ordered build steps.
x-afakt-id: 01mb7mge0ve6k8w261qadf7x1c
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-neon
  at: "2027-01-01T03:30:00Z"
tags: [security, go, server]
sidebar: {label: Listener and code, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Listener, routes, shared code, and build plan

![On the user's computer, the operator or an agent session runs the everyday command-line program, which reads or writes signin.json and accesses the private key in the OS key store. Over Transport Layer Security (TLS) 1.3 and HTTP/2, the command sends login tokens or its X.509-SVID and the agent header to the server's client API listener, where the server terminates TLS 1.3 directly. That listener checks the certificate, public key, and expiry through the identity module and forwards verified requests only to the allowlisted agents and workloads routes. On the server's computer, the operator runs afakt over the local Unix socket to reach both the restricted routes for secrets, workers, administration, and auth tokens and the allowlisted routes.](./architecture.d2)

## The listener

Each service of `afakt-server` has its own listener and port ([RFC-0023](../0023-spiffe-identities/tokens-and-routes.md#services-and-addresses)). **`af` gets a listener of its own, the `af` API,** with configuration keys `server.af_api_origin`, `server.af_api_addresses`, and `server.af_api_port`, matching `server.worker_api_*` and `server.workload_api_*`.

### Why it can't share RFC-0022's REST API listener

| Property | `af` API (this RFC) | REST API ([RFC-0022](../0022-passkeys-and-oauth/addresses.md)) |
| --- | --- | --- |
| Who ends Transport Layer Security (TLS) | **The server itself** (any proxy must pass encrypted TCP bytes through untouched) | The server, or a reverse proxy such as Tailscale Services or an ingress gateway |
| Server certificate | Server's X.509-SVID (`spiffe://DOMAIN/server`), checked against the trust bundle | Public or private-network certificate for the HTTPS host name (or X.509-SVID when no proxy sits in front) |
| Client proof | X.509-SVID (`spiffe://DOMAIN/af/ID`) via `tls.RequestClientCert` (or one-time token at login) | Bearer token (`afakt_at_` or workload JSON Web Token (JWT) SVID). The server never requests a client certificate |
| Session tickets | Disabled (`SessionTicketsDisabled: true`), checked on every request | Not relied on for client identity |

Putting both on one listener doesn't work when a proxy ends TLS in front of the REST API, because the proxy strips the client certificate and presents its own server certificate instead of `spiffe://DOMAIN/server`. Giving `af` its own TLS-passthrough listener also lets `af` work today without an HTTPS domain name or public certificate, and ensures a routing mistake on the REST API can never accept an `af` client certificate or vice versa.

### After person sign-in arrives

Once [RFC-0022](../0022-passkeys-and-oauth/index.md) adds passkeys and OAuth for people, there are two options for this listener:

| | Option A, keep the `af` API listener and exchange person sign-in for an `af` X.509-SVID (proposed) | Option B, retire the `af` API listener and switch `af` to RFC-0022's bearer-token REST API |
| --- | --- | --- |
| How `af auth login ADDRESS` works | Runs RFC-0022's passkey-approved Proof Key for Code Exchange (PKCE) or device code flow, then exchanges the grant to bind the person's user ID and issue the same `af` X.509-SVID | Gets OAuth access and refresh tokens (`afakt_at_` / `afakt_rt_`) and sends bearer tokens on every call |
| Proof of possession | **Yes, from day one.** Every API call proves possession of the computer's private key | No, until afakt builds RFC-0022's deferred proof-of-possession work |
| Code thrown away | Only the one-time token paste path if retired. The `af` listener, client transport, and key storage stay | afakt deletes the `af` API listener, `af` X.509-SVID transport, and `af` certificate checks |
| User attribution | The server binds `user_id` to the `af` sign-in record when the OAuth exchange creates or refreshes it | Comes from the OAuth access token lookup |

**Recommendation (proposed), Option A.** Keeping the `af` API listener and having RFC-0022's person sign-in exchange its OAuth grant for an `af` X.509-SVID avoids building a throwaway transport. It gives `af` one remote transport with key-bound proof of possession from the start. RFC-0022's REST API listener still serves workloads (with `afaktAPI` JWT-SVIDs) and any future non-`af` bearer-token clients.

## The routes

The `af` API listener mounts an **explicit allowlist** on its own `http.ServeMux`. The server doesn't register any other route on that listener, so a misconfigured check can't expose anything outside the list:

| Mounted on the `af` API listener | Proof required |
| --- | --- |
| `POST /v1/auth/login` | One-time `af` sign-in token (`Authorization: Bearer`, subject `/af-token/ID`, audience `af-api`), no client certificate |
| `GET /v1/auth/whoami` | `af` X.509-SVID (`spiffe://DOMAIN/af/ID`) |
| `DELETE /v1/auth/session` | `af` X.509-SVID (ends only this caller's own sign-in) |
| `agents` routes (`internal/httpapi/agents`: `POST /api/v1/agent-launch-requests`, `GET /api/v1/agent-launches/{id}/result`, and the routes added by the RFC on essential agent commands) | `af` X.509-SVID |
| `workloads` routes (`internal/httpapi/workloads`: create, list, view, instance view, stop, output, inputs, and any routes added by the RFC on essential agent commands) | `af` X.509-SVID |
| `GET /api/v1/system/version` | `af` X.509-SVID (version compatibility check) |

**Kept strictly on the server's Unix socket (never mounted on the `af` API).**

- `secrets` (`internal/httpapi/secrets`)
- `workers` and worker tokens (`internal/httpapi/workers`)
- `af` sign-in token management and cross-computer sign-in management (`POST`/`GET /api/v1/auth/tokens`, `DELETE /api/v1/auth/tokens/{id}`, `GET /api/v1/auth/sessions`, `DELETE /api/v1/auth/sessions/{id}`)
- `admin` (`internal/httpapi/admin`: authority rotation, passkeys, sessions)
- `models` administration (`internal/httpapi/models`)

With a stolen `af` private key, an attacker can start, read, follow, and stop runs and workloads, and **can't** read or change secrets, enroll or remove workers, rotate the authority, or create another sign-in token.

## Shared code with worker join

Everything `af` shares with `worker join` moves into shared packages before `af` uses it. The build doesn't copy code between the two, and `af`'s sign-in never imports `internal/modules/workloads`. **Each move merges first as a pull request that doesn't change behavior,** with `worker join` running on the shared code before afakt builds `af` sign-in on top.

| Piece on `main` today | What it imports today | Target package | Refactoring |
| --- | --- | --- | --- |
| `internal/modules/workloads/join_string.go` (`JoinString`, `ParseJoinString`, `ErrInvalidJoinString`) and duplicated encoding in `cmd/afakt-server-next/workerchecks.go` (`authority.paste`) | Only stdlib plus local `Error`, `CredentialToken`, `credentialMask` (doesn't import any module) | `internal/platform/joinstring` | Move as-is with a caller-supplied prefix (`afakt_wt_` vs `afakt_af_`) and redacted token value. Have both `workloads` and `cmd/afakt-server-next` call `joinstring.Encode` and `joinstring.Parse` |
| `internal/modules/secrets/internal/adapters/secretstore/osdrivers/{secret,macos,windows,host}` | Only stdlib, cgo/Security.framework on macOS, Win32 Cred API on Windows | `internal/platform/osdrivers/secretstore` | Move OS drivers out of `secrets` so `internal/platform` can use them without violating [RFC-0018 rule M20](../0018-module-layout/rules.md#imports) (platform can't import modules). Expose `ForbidPrompts` on macOS. `secrets/internal/adapters/secretstore` wraps it and maps sentinel errors |
| `internal/modules/workloads/internal/adapters/workerkey` (`key.go`, `place.go`, `osdrivers/keyplace`) | Depends on `workerrecord.Folder` (`Read`, `KeyID`), `internal/modules/secrets` (`Bytes`, `ErrSecret*`), `osdrivers/files`, and `spiffe` | `internal/platform/keystore` (with `osdrivers/keyplace`) | Split worker specifics (`workerrecord.Folder`, `ErrKeyLost`, `afakt-worker/` prefix, `"lasting.key"`, worker advice) from generic encoded P-256 key storage over `secretstore.Driver` or a private `0600` file via `atomicfile.Writer` and `files.CheckPrivateFile`. Leave a thin `workerkey` adapter in `workloads` |
| `internal/modules/workloads/internal/cli/afakt/worker/join/join.go` (`read`, `unmarked`, `withoutString`, `agree`) and `ask.go` (`Options.ask`) | `internal/platform/cli`, `internal/platform/cliprompt`, stdlib | `internal/platform/cli/tokeninput` and `internal/platform/cli/confirm` | Extract stdin/`--token`/`--token-file` reading, 64 KiB cap, PowerShell UTF-8/UTF-16 byte-order-mark stripping, flag-error redaction (parameterized by prefix), and terminal yes/no confirmation while standard input carries a pipe |
| `internal/modules/workloads/internal/adapters/workerkey/proofs.go` (`NewRequest`) and `internal/modules/workloads/internal/app/worker_joiner.go` (`workerCertificate`) | `crypto/ecdsa`, `crypto/x509`, `encoding/pem`, `internal/platform/spiffe` | `internal/platform/spiffe` | Move certificate request creation (`NewCertificateRequest(key)` and `NewKeyAndRequest()`) and `PEM` certificate-chain verification (matching expected `spiffe.ID` and public key) into `spiffe` |
| `internal/platform/spiffe` (`ClientConfig`, `WorkerAPIConfig`, `WorkerAtRequest`, `CheckJoinToken`), `internal/platform/httpserver` (`Server`, `secured`, `Caller`), `internal/modules/identity` (`pki.PKI`, `Issuer`), and `sdk/go` (`sdk.New` with `Config.TLS`) | Already in `internal/platform`, `identity`, or `sdk/go` | Stay where they're | Add `KindAF`, `KindAFToken`, `ServiceAFAPI`, `AFAPIConfig`, `AFAtRequest`, and `CheckAFToken` to `spiffe` (sharing internal TLS and per-request helpers by passing `Kind`). Generalize `identity`'s `identity_certificates` table (`worker_id` -> `subject_id`) and parameterize `Issuer.leaf` by lifetime (`AFCertificateLifetime`) |

### One-time tokens and their tables

Reading the code on `main` reveals a concrete boundary conflict with moving `worker_tokens` straight into `internal/modules/identity`:

1. In `internal/modules/workloads/internal/store/migrate/*/20261231041501_create_worker_tokens.sql`, `worker_tokens` has a foreign key `worker_id REFERENCES workers (id)`.
2. In `internal/modules/workloads/internal/app/worker_join.go`, `Joins.Join` runs one database transaction (`j.store.InTx`). Inside that transaction, it locks `worker_tokens` and checks `domain.JudgeJoin`. Then it inserts or renames the row in `workers` and updates `worker_tokens` (`used_at`, `worker_id`, `lasting_public_key`).
3. That transaction upholds two invariants tested in `workloads`: a refused join (`ErrNameInUse`) rolls back and leaves the token unused, and a removed worker replaying its old token within 5 minutes gets `ErrRemoved` instead of creating a second worker because `token.WorkerID` committed atomically with the worker row.
4. Under [RFC-0018 rules M30, M32, M34, M35, and M53](../0018-module-layout/rules.md#records-and-events), a module's SQL touches only its own tables, and foreign keys and transactions never cross modules. Records that must commit together belong in one module.

Moving the `worker_tokens` table into `identity` would force a behavior change in `worker join`. It would drop the foreign key and split the join into two transactions (one to spend the token in `identity`, and another to enroll in `workloads` with compensation on `NameInUse`). `workers` would also need a `join_token_id` column so the replay check for a removed worker still works after a crash.

**Recommendation (proposed).** Keep each one-time token table in the module whose record commits in the same transaction (`worker_tokens` stays beside `workers` in `workloads`, and `af_tokens` lives beside `af_signins` in `identity`), and share everything else:

- Pure token-use validation rules (expiry, repeat-key idempotency, and error semantics, which today live in `domain.JudgeJoin` in `workloads/internal/domain/worker_join.go`) move to `internal/modules/identity` (which `workloads` already imports via the root package without a cycle).
- Both flows share JWT-SVID signing in `identity` and token checks in `internal/platform/spiffe`, along with string encoding in `internal/platform/joinstring` and command-line prompting in `internal/platform/cli`.

That preserves single-transaction atomicity and zero-behavior-change refactoring for `worker join`, at the small cost of about 120 lines of straightforward SQL in `identity`'s store for `af_tokens`. It departs from what the operator agreed to, which is both tables in `identity`. Following that takes a two-step compensation in `worker join`, and the [questions](index.md#questions-for-the-operator) put the choice to the operator.

### What stays apart

Parts that only look alike remain independent rather than adding a switch between workers and `af`:

- **Worker's signed statement (`afakt-worker-statement+jwt`).** A worker separates its lasting key from its 1-hour certificate key, so it needs a signed statement to prove possession of the lasting key. `af` has one key from its first sign-in to its sign-out, the certificate's own, whose certificate request signature already proves possession at login.
- **Worker's background session and renewal loop (`worker_session.go`).** Workers run as daemons with sleep recovery, backoff loops, `run` numbers, and duplicate-key detection. `af` is a short-lived command-line tool that talks straight to `afakt-server` without a daemon or local socket.
- **Local state records (`workerrecord.Folder` vs `af`'s `signin.json`).** A worker refuses a second join until `afakt worker leave` and tracks hypervisor and worker state. `af auth login` atomically replaces the certificate of an existing sign-in and keeps its key. It also records the `keyInFile` choice.
- **Listeners (`worker` API vs `af` API).** Each service has its own port and `http.ServeMux`, and enforces its own `VerifyConnection` subject-kind check (`KindWorker` vs `KindAF`), so no branch or switch can mix the two.

## Build steps

Each step fits in one pull request of at most 400 added code lines with its tests. The moves come first with zero behavior change, followed by the shortest path to one signed-in `af agent run` from Linux, macOS, and Windows against a remote server.

### Moves of shared code (no behavior change)

| Step | Pull request | Done when |
| --- | --- | --- |
| 1 | Move `JoinString` to `internal/platform/joinstring` with a prefix parameter. Switch `workloads` and `cmd/afakt-server-next` (`authority.paste`) to it | Existing worker join tests pass unchanged |
| 2 | Move OS secret store drivers from `secrets` to `internal/platform/osdrivers/secretstore`, exposing `ForbidPrompts` on macOS. Wrap from `secrets` | Existing secret store tests on Linux, macOS, and Windows pass unchanged |
| 3 | Extract generic P-256 key storage and `osdrivers/keyplace` from `workerkey` into `internal/platform/keystore`, and move `NewRequest` and `workerCertificate` into `internal/platform/spiffe`. Switch `workerkey` and `worker_joiner` to them | Existing `workerkey` and worker join tests pass unchanged |
| 4 | Extract stdin/`--token`/`--token-file` reading, byte-order-mark stripping, prefix redaction, and terminal `ask` into `internal/platform/cli/tokeninput` and `internal/platform/cli/confirm`. Switch `afakt worker join` to them | Existing `afakt worker join` tests pass unchanged |
| 5 | Generalize `identity_certificates` (`subject_id`) and `Issuer.leaf` lifetime in `identity`, and move pure one-time token validation (`JudgeTokenUse`) to `identity`. Switch `workloads` to them | Existing `identity` and `workloads` store/app tests pass unchanged |

### Sign-in to a remote server

| Step | Pull request | Done when |
| --- | --- | --- |
| 6 | Add `internal/platform/osdrivers/machineid` (Linux `/etc/machine-id`, macOS `IOPlatformUUID`, Windows `MachineGuid`) and deterministic UUIDv5 derivation | Unit tests on all three OSes verify stability and fail closed on missing IDs |
| 7 | Add `KindAF`, `KindAFToken`, `ServiceAFAPI`, `AFCertificateLifetime` (24 hours), `AFAPIConfig`, `AFAtRequest`, and `CheckAFToken` to `internal/platform/spiffe` and `identity` | Tests pass for every cell of the cross-proof matrix across workers, workloads, the server, and `af` |
| 8 | Add `af_tokens` and `af_signins` tables (SQLite and PostgreSQL), token create/list/delete, login exchange with the public-key check, sign-in list/delete, and audit records in `identity` | Store contract tests pass on SQLite and PostgreSQL, including 100 concurrent logins with one token, and a sign-in with another key ends the one before |
| 9 | Add socket-only `afakt auth` routes and the `af` API listener (`server.af_api_*`) with `/v1/auth/login`, `/v1/auth/whoami`, `/v1/auth/session`, and allowlisted `agents` and `workloads` routes with per-request checks and stream cancellation | Integration tests confirm allowlist, revocation at once, expiry cancellation, and refusal of secrets, workers, and administration routes |
| 10 | Add `afakt auth token create|list|delete` (with `--plain` and `--dry-run`) and `afakt auth list|delete` on `afakt` | End-to-end tests pass, including lost-answer handling and log redaction |
| 11 | Add `af`'s state store (`signin.json`, replaced atomically, and one key via `keystore`, with `ForbidPrompts` on macOS and `--key-in-file`), `af auth login|status|logout`, `/.afakt` workload refusal, and `af`'s TLS client wiring | 20 simultaneous `af` readers during a daily sign-in pass on Linux, macOS, and Windows, and a certificate from before a sign-out is refused. Signed-in `af agent run` works against a remote server |
| 12 | Add `af` to the programs that a release builds and that `ci/release/macos-sign.sh` signs | A release has an `af` for macOS that passes the script's checks |
| 13 | Run the four [Keychain and Codex sandbox trials](sign-in.md#required-trials-before-a-release), with an update from one signed release to the next | All four trials pass and have recorded evidence |

### Automatic agent attribution

These steps don't wait for sign-in and can run in parallel. The first starts after the [trials on Linux and Windows](attribution.md#trials-before-the-build):

| Step | Pull request | Done when |
| --- | --- | --- |
| 14 | The first version, on Linux, macOS, and Windows: add `internal/platform/agentdetect` for the walk up the processes and the [variables](attribution.md#variables-in-the-first-version). It replaces `IsAgent` in the same change. Also add the `Afakt-Agent` header, request log fields, audit `afakt.claims`, and launch `requesterClaims` | Sessions of each harness on each system record the claims of the table, a plain terminal records none, and a bad value doesn't fail a request |
| 15 | Read the [session files](attribution.md#later-the-session-files) for model and effort | Detection stays within 50 ms and drops unknown or unreadable fields cleanly |

### Later

- Automatic 24-hour certificate renewal by `af` commands via `POST /v1/auth/token` (same key, locked writer, skipped in read-only sandboxes).
- Person sign-in via [RFC-0022](../0022-passkeys-and-oauth/index.md) (`af auth login ADDRESS`), binding `user_id` to the `af` sign-in record and issuing the same `af` X.509-SVID.
- Linux Secret Service adapter in `internal/platform/osdrivers/secretstore`.
- Planned 90-day authority rotation with bundle updates on renewal.
