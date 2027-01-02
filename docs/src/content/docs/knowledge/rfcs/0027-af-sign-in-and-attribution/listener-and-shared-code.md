---
type: RFC Page
title: Listener, routes, shared code, and build plan
description: The listener and its future with RFC-0022, the route allowlist, how the everyday command-line program shares code with worker join without importing workloads, and the ordered build steps.
x-afakt-id: 01mb7mge0ve6k8w261qadf7x1c
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-neon
  at: "2027-01-01T03:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-neon
      at: "2027-01-01T03:30:00Z"
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-neon
      at: "2027-01-01T06:15:00Z"
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-neon
      at: "2027-01-01T07:05:00Z"
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-neon
      at: "2027-01-01T07:50:00Z"
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-neon
      at: "2027-01-01T08:25:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T09:01:00Z"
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

Once [RFC-0022](../0022-passkeys-and-oauth/index.md) adds passkeys and OAuth for people, the `af` API keeps a separate listener and X.509-SVID transport. Switching `af` to bearer tokens on RFC-0022's REST API would throw away this listener and transport and give up key-bound proof of possession until afakt builds RFC-0022's deferred proof-of-possession work. RFC-0022's REST API listener still serves workloads (with `afaktAPI` JWT-SVIDs) and any future non-`af` bearer-token clients.

**The sign-in with a one-time token is a superuser sign-in.** It stays beside person sign-in when passkeys arrive, and isn't replaced by them:

- **Operator account binding.** Until accounts exist, it stands for the operator without an account. Once RFC-0022's operator account exists (the account with every right), it's a sign-in of that account, and never of another person's. Only somebody who can run `afakt` on the server's computer can create its one-time token, matching `afakt admin passkey create` (which enrolls the operator's passkey).
- **Full access on the `af` API's routes.** On the routes that the `af` API mounts, a superuser sign-in has full access to all runs and workloads regardless of who started them. Rights that later belong to a person don't limit it.
- **Same route allowlist.** Even with superuser access, the `af` API doesn't open a route for secrets, workers, sign-in tokens, or administration. With `af auth` in place of `afakt auth`, no terminal signs `afakt` in: `afakt`'s commands for workers, secrets, and sign-in tokens run on the server's computer over its Unix socket (for example over SSH). A person's session in the web UI keeps its right to manage workers from [RFC-0023](../0023-spiffe-identities/joining.md#who-may-do-it), and actions that need a passkey under RFC-0022 still require one.
- **Person sign-in beside it.** Later, `af auth login ADDRESS` runs RFC-0022's passkey-approved Proof Key for Code Exchange (PKCE) or device code flow and exchanges the OAuth grant for the same kind of `af` X.509-SVID, bound to that person's `user_id` and limited to that person's rights. When a later sign-in on the same computer stands for another user or another sign-in kind, the server ends the earlier certificates and cancels their open streams at once, even if the key is the same. A person's certificate never outlasts the sign-in's own end in [RFC-0022](../0022-passkeys-and-oauth/limits.md), and deleting the passkey ends it. Its details belong to the step that brings person sign-in.
- **Server-side distinction and audit.** In the first version there's only one sign-in kind, so `af_sign_ins` has no sign-in-kind column yet and every audit record records `superuser`. When person sign-in arrives, `af_sign_ins` adds the sign-in kind (`superuser` or `person`) and `user_id` when issuing the certificate. On every request, the server tells the two apart only from `af_sign_ins`, never from anything the client sends, and each audit record names that kind.

## The routes

The `af` API listener mounts an **explicit allowlist** on its own `http.ServeMux`. The server doesn't register any other route on that listener, so a misconfigured check can't expose anything outside the list:

| Mounted on the `af` API listener | Proof required |
| --- | --- |
| `POST /v1/auth/login` | One-time `af` sign-in token (`Authorization: Bearer`, subject `/af-token/ID`, audience `af-api`), no client certificate |
| `GET /v1/auth/whoami` | `af` X.509-SVID (`spiffe://DOMAIN/af/ID`) |
| `DELETE /v1/auth/session` | `af` X.509-SVID (ends only this caller's own sign-in) |
| `agents` routes (`internal/httpapi/agents`: `POST /api/v1/agent-launch-requests`, `GET /api/v1/agent-launches/{id}/result`, and the routes added by the RFC on essential agent commands) | `af` X.509-SVID |
| `workloads` routes (`internal/httpapi/workloads`: create, list, view, instance view, stop, output, inputs, and any routes added by the RFC on essential agent commands) | `af` X.509-SVID |
| `GET /api/v1/system/version` | `af` X.509-SVID (requires a certificate like the other non-login routes, not open without one) |

**Never mounted on the `af` API:**

- system health and status (`GET /api/v1/system/health` and `GET /api/v1/system/status` in `internal/httpapi/system`, which stay off the `af` API)
- `secrets` (`internal/httpapi/secrets`, managed by `afakt` on the server's Unix socket)
- `workers` and worker tokens (`internal/httpapi/workers`, managed by `afakt` on the server's Unix socket, for example over SSH, or by a person's session in the web UI per [RFC-0023](../0023-spiffe-identities/joining.md#who-may-do-it), never on the `af` API)
- `af` sign-in token management and cross-computer sign-in management (`POST`/`GET /api/v1/auth/tokens`, `DELETE /api/v1/auth/tokens/{id}`, `GET /api/v1/auth/sessions`, `DELETE /api/v1/auth/sessions/{id}`, on the server's Unix socket only)
- `admin` (`internal/httpapi/admin`: authority rotation, passkeys, sessions)
- `models` administration (`internal/httpapi/models`)

Even a superuser sign-in doesn't open any route outside this allowlist: on the `agent` and `workload` routes it may act on any run or workload whoever started it, while secrets, workers, sign-in tokens, and administration stay refused on the `af` API. With a stolen superuser `af` private key and certificate, an attacker can start, read, follow, and stop any run or workload on the server, and **can't** read or change secrets, enroll or remove workers, rotate the authority, or create another sign-in token.

## Shared code with worker join

Everything `af` shares with `worker join` moves into shared packages before `af` uses it. The build doesn't copy code between the two, and `af`'s sign-in never imports `internal/modules/workloads`. **Each move merges first,** with `worker join` running on the shared code before afakt builds `af` sign-in on top, where only step 1 changes behavior (giving `authority.paste` `JoinString.Encode`'s validation checks and 16 KiB size limit) and steps 2 through 5 keep existing behavior unchanged.

| Piece on `main` today | What it imports today | Target package | Refactoring |
| --- | --- | --- | --- |
| `internal/modules/workloads/join_string.go` (`JoinString`, `ParseJoinString`, `ErrInvalidJoinString`) and duplicated encoding in `cmd/afakt-server-next/workerchecks.go` (`authority.paste`) | Only stdlib plus local `Error`, `CredentialToken`, `credentialMask` (doesn't import any module) | `internal/platform/joinstring` | Move as-is with a caller-supplied prefix (`afakt_wt_` vs `afakt_af_`) and redacted token value, keeping `JoinString.Encode`'s validation checks and 16 KiB size limit. Have both `workloads` and `cmd/afakt-server-next` call `joinstring.Encode` and `joinstring.Parse`. This changes behavior in `authority.paste`: today it skips those checks and accepts a malformed or non-`https://` address (or one with userinfo, a path, query, fragment, or characters outside the American Standard Code for Information Interchange (ASCII)), an empty or non-object trust bundle, an empty join token, or an encoded string over 16 KiB. After the move it refuses each of them |
| `internal/modules/secrets/internal/adapters/secretstore/osdrivers/{secret,macos,windows,host}` | Only stdlib, cgo/Security.framework on macOS, Win32 Cred API on Windows | `internal/platform/osdrivers/secretstore` | Move OS drivers out of `secrets` so `internal/platform` can use them without violating [RFC-0018 rule M20](../0018-module-layout/rules.md#imports) (platform can't import modules). Expose `ForbidPrompts` on macOS. `secrets/internal/adapters/secretstore` wraps it and maps sentinel errors |
| `internal/modules/workloads/internal/adapters/workerkey` (`key.go`, `place.go`, `osdrivers/keyplace`) | Depends on `workerrecord.Folder` (`Read`, `KeyID`), `internal/modules/secrets` (`Bytes`, `ErrSecret*`), `osdrivers/files`, and `spiffe` | `internal/platform/keystore` (with `osdrivers/keyplace`) | Split worker specifics (`workerrecord.Folder`, `ErrKeyLost`, `afakt-worker/` prefix, `"lasting.key"`, worker advice) from generic encoded P-256 key storage over `secretstore.Driver` or a private `0600` file via `atomicfile.Writer` and `files.CheckPrivateFile`. Leave a thin `workerkey` adapter in `workloads` |
| `internal/modules/workloads/internal/cli/afakt/worker/join/join.go` (`read`, `unmarked`, `withoutString`, `agree`) and `internal/modules/workloads/internal/cli/afakt/worker/ask.go` (`Options.ask`) | `internal/platform/cli`, `internal/platform/cliprompt`, `internal/modules/workloads` (`JoinString`, in `agree`), stdlib | `internal/platform/cli/tokeninput` and `internal/platform/cli/confirm` | Extract only standard input (`-`) and `--token-file` reading, 64 KiB cap, PowerShell UTF-8/UTF-16 byte-order-mark stripping, error redaction (parameterized by prefix), and terminal yes/no confirmation while standard input carries a pipe. `afakt worker join` has no hidden prompt and keeps its own `--token` flag and printed command (approved in RFC-0023, and a separate change follows). The hidden prompt is already in `internal/platform/cliprompt` (`Session.Secret`), which `af auth login` uses unchanged without adding a second prompt for secrets |
| `internal/platform/spiffe/request.go` (`NewRequest`) and `internal/modules/workloads/internal/app/worker_joiner.go` (`workerCertificate`) | `request.go`: stdlib, `go-jose`, and `go-spiffe`. `workerCertificate`: `crypto`, `crypto/tls`, `crypto/x509`, `encoding/pem`, `internal/platform/spiffe` | `internal/platform/spiffe` | `NewRequest` is already in `spiffe`. Workers use it, and it makes a new key each time. Because `af` has a stored key, give `request.go` a way to make the request for a key that exists already (`NewCertificateRequest(key)`), which `NewRequest` uses too. No second function for requests moves in. Move `workerCertificate` (`PEM` parsing that checks the leaf matches the expected `spiffe.ID` and private key) into `spiffe`. Checking one certificate of `af` isn't the same as checking a worker's `PEM` certificate chain |
| `internal/platform/cliprompt` (`Session.Secret`, `Session.Agree`), `internal/platform/spiffe` (`ClientConfig`, `WorkerAPIConfig`, `WorkerAtRequest`, `CheckJoinToken`), `internal/platform/httpserver` (`Server`, `secured`, `Caller`), `internal/modules/identity` (`pki.PKI`, `Issuer`), and `sdk/go` (`sdk.New` with `Config.TLS`) | Already in `internal/platform`, `identity`, or `sdk/go` | Stay where they're | Use `cliprompt.Session.Secret` unchanged for `af auth login`'s hidden prompt (nothing gets a second prompt for secrets). Add `KindAF`, `KindAFToken`, `ServiceAFAPI`, `AFAPIConfig`, `AFAtRequest`, and `CheckAFToken` to `spiffe` (sharing internal TLS and per-request helpers by passing `Kind`). Generalize `identity`'s `identity_certificates` table (`worker_id` -> `subject_id`) and parameterize `Issuer.leaf` by lifetime (`AFCertificateLifetime`) |

### One-time tokens and their tables

Each one-time token table belongs in the module whose record commits in the same transaction: `worker_tokens` stays in `internal/modules/workloads` beside `workers`, and `af_tokens` goes to `internal/modules/identity` beside `af_sign_ins`. `worker join` uses up the token and creates or updates the worker in one database transaction, and `worker_tokens` refers to `workers` with a foreign key. Keeping each table beside the record it commits with preserves that transaction and respects [RFC-0018's module boundaries](../0018-module-layout/rules.md#records-and-events), where foreign keys and transactions never cross modules.

Both flows share the rules for checking a token and the rest of the sign-in plumbing:

- Pure token-use validation rules (expiry, repeat-key idempotency, and error semantics, which today live in `domain.JudgeJoin` in `workloads/internal/domain/worker_join.go`) move to `internal/modules/identity`. Today, `cmd/afakt-server-next` connects the two modules. Moving these shared rules has `workloads` import `identity`'s root package newly (without a cycle, because `identity` doesn't import `workloads`).
- Both flows share JWT-SVID signing in `identity` and token checks in `internal/platform/spiffe`, along with string encoding in `internal/platform/joinstring`, standard-input and file reading and terminal confirmation in `internal/platform/cli`, and terminal prompting in `internal/platform/cliprompt`.

### What stays apart

Parts that only look alike remain independent rather than adding a switch between workers and `af`:

- **Worker's signed statement (`afakt-worker-statement+jwt`).** A worker separates its lasting key from its 1-hour certificate key, so it needs a signed statement to prove possession of the lasting key. `af` has one key from its first sign-in to its sign-out, the certificate's own, whose certificate request signature already proves possession at login.
- **Worker's background session and renewal loop (`worker_session.go`).** Workers run as daemons with sleep recovery, backoff loops, `run` numbers, and duplicate-key detection. `af` is a short-lived command-line tool that talks straight to `afakt-server` without a daemon or local socket.
- **Local state records (`workerrecord.Folder` vs `af`'s `signin.json`).** A worker refuses a second join until `afakt worker leave` and tracks hypervisor and worker state. `af auth login` atomically replaces the certificate of an existing sign-in and keeps its key. It also records the `keyInFile` choice.
- **Listeners (`worker` API vs `af` API).** Each service has its own port and `http.ServeMux`, and enforces its own `VerifyConnection` subject-kind check (`KindWorker` vs `KindAF`), so no branch or switch can mix the two.

## Build steps

Each step fits in one pull request of at most 400 added code lines with its tests. The moves come first (step 1 changes behavior in `authority.paste`, while steps 2 through 5 don't change behavior), followed by the shortest path to one signed-in `af agent run` from Linux, macOS, and Windows against a remote server.

### Moving the shared pieces

| Step | Pull request | Done when |
| --- | --- | --- |
| 1 | Move `JoinString` to `internal/platform/joinstring` with a prefix parameter, keeping `JoinString.Encode`'s validation checks and 16 KiB size limit, and switch `workloads` and `cmd/afakt-server-next` (`authority.paste`) to it. This changes behavior in `authority.paste`: it now refuses a malformed or non-`https://` address (or one with userinfo, a path, query, fragment, or non-ASCII characters), an empty or non-object trust bundle, an empty join token, or an encoded string over 16 KiB, which `authority.paste` accepts today | Existing worker join tests pass unchanged, and a new test on `authority.paste` verifies that it refuses each of those newly rejected inputs |
| 2 | Move OS secret store drivers from `secrets` to `internal/platform/osdrivers/secretstore`, exposing `ForbidPrompts` on macOS. Wrap from `secrets` | Existing secret store tests on Linux, macOS, and Windows pass unchanged |
| 3 | Extract generic P-256 key storage and `osdrivers/keyplace` from `workerkey` into `internal/platform/keystore`. Give `internal/platform/spiffe/request.go` a way to make the certificate request for a key that exists already (`NewCertificateRequest(key)`), and have `NewRequest` use it too. Move `workerCertificate` into `internal/platform/spiffe`, and switch `worker_joiner` and `worker_session` to it. Checking one certificate of `af` isn't the same as checking a worker's `PEM` certificate chain | Existing `spiffe`, `workerkey`, and worker join tests pass unchanged, and a new test verifies that the request for an existing key has that key |
| 4 | Extract only standard input (`-`) and `--token-file` reading, byte-order-mark stripping, prefix redaction, and terminal `ask` from `worker join` into `internal/platform/cli/tokeninput` and `internal/platform/cli/confirm` (the hidden prompt is already in `internal/platform/cliprompt`, and nothing gets a second prompt for secrets). Switch `afakt worker join` to them while keeping `afakt worker join`'s own `--token` flag and printed command (approved in RFC-0023, and a separate change follows) | Existing `afakt worker join` tests pass unchanged |
| 5 | Generalize `identity_certificates` (`subject_id`) and `Issuer.leaf` lifetime in `identity`, and move pure one-time token validation (`JudgeTokenUse`) to `identity`. Switch `workloads` to them (newly importing `identity` from `workloads` for those shared rules) | Existing `identity` and `workloads` store/app tests pass unchanged |

### Sign-in to a remote server

| Step | Pull request | Done when |
| --- | --- | --- |
| 6 | Add `internal/platform/osdrivers/machineid` (Linux `/etc/machine-id`, macOS `IOPlatformUUID`, Windows `MachineGuid`) and deterministic UUIDv5 derivation | Unit tests on all three OSes verify stability and fail closed on missing IDs |
| 7 | Add `KindAF`, `KindAFToken`, `ServiceAFAPI`, `AFCertificateLifetime` (24 hours), `AFAPIConfig`, `AFAtRequest`, and `CheckAFToken` to `internal/platform/spiffe` and `identity` | Proof-check unit tests cover the cross-proof checks across workers, workloads, the server, and `af` (tests with OAuth tokens wait for RFC-0022's passkeys) |
| 8 | Add `af_tokens` and `af_sign_ins` migrations and SQLite/PostgreSQL store methods in `identity` (without a sign-in-kind column in the first version) | Store contract tests pass on SQLite and PostgreSQL, including 100 concurrent token uses, repeat login with the same ID and key within 5 minutes while still current, refusal after deletion or replacement, and key replacement ending the earlier sign-in |
| 9 | Add token create/list/delete and sign-in list/delete use cases and their audit records (`auth-tokens.create`, `auth-tokens.delete`, `auth.delete`) in `identity` | App unit tests verify token expiry, unused-only deletion, sign-in deletion removing `identity_certificates` rows, and audit records |
| 10 | Add the use case for `af` login exchange (repeat-login check for the same ID and key within 5 minutes if still current, refusing if deleted or replaced, public-key replacement, 24-hour X.509-SVID signing, and `auth.login` audit record naming `superuser`) and per-request certificate/sign-in verification in `identity` | App unit tests verify first login, repeat login while current, refusal when deleted or replaced, key replacement ending earlier certificates, public-key mismatch refusal, and audit records naming `superuser` |
| 11 | Add socket-only `afakt auth` routes (`POST`/`GET /api/v1/auth/tokens`, `DELETE /api/v1/auth/tokens/{id}`, `GET /api/v1/auth/sessions`, `DELETE /api/v1/auth/sessions/{id}`) on the server's Unix socket | Route tests verify token creation, listing without secrets, deletion, sign-in listing/deletion, and refusal of non-socket callers |
| 12 | Add the `af` API listener (`server.af_api_*`), its per-request certificate and sign-in checks, and its own routes (`POST /v1/auth/login`, `GET /v1/auth/whoami`, `DELETE /v1/auth/session`, and `GET /api/v1/system/version`, requiring an `af` X.509-SVID like the others while `GET /api/v1/system/health` and `GET /api/v1/system/status` stay off the `af` API), with the refusals of other proofs | Route integration tests verify the cross-proof refusal matrix on the `af` API (excluding OAuth tokens until RFC-0022's passkeys), that `GET /api/v1/system/version` requires an `af` X.509-SVID and refuses unauthenticated requests, that `GET /api/v1/system/health` and `GET /api/v1/system/status` stay off the `af` API, and that the listener refuses secrets, workers, sign-in token management, and administration routes |
| 13 | Mount the allowlisted `agents` and `workloads` routes on the `af` API listener, with audit records naming `superuser` and cancellation of open streams on certificate expiry, sign-in deletion, or key replacement | Route integration tests verify the allowlisted `agents` and `workloads` routes on the `af` API, audit records naming `superuser`, immediate revocation on sign-in deletion or key replacement, cancellation of open streams on expiry or revocation, and refusal of non-allowlisted routes |
| 14 | Add `afakt auth token create` (with `--plain`, printing the string once and `af auth login` apart at a terminal) and its client method in `sdk/go` | Command tests verify no line has both string and command, `--plain` and `--json` output, and log/error redaction |
| 15 | Add `afakt auth token list` and `afakt auth token delete` (with `--dry-run`) on `afakt` | Command tests verify listing omits secrets, unused-only deletion, and `--dry-run` |
| 16 | Add `afakt auth list` and `afakt auth delete` (with `--dry-run`) on `afakt` | Command tests verify sign-in listing, immediate deletion, and `--dry-run` |
| 17 | Add `af`'s state store (`signin.json` via `atomicfile.Replace`, `signin.lock`, one key via `keystore` with `ForbidPrompts` on macOS and `--key-in-file`, and `/.afakt` workload detection) | Store tests pass with 20 simultaneous readers during atomic replacement on Linux, macOS, and Windows, single-store enforcement until logout, missing/unreadable key errors, and `in-workload` detection |
| 18 | Add `af auth login` with a pipe and `--token-file` (`-` refuses if standard input is a terminal and names `af auth login` without an argument): the exchange, confirmation unless `--yes`, `whoami` check, the repeat after a lost answer, and the message after an interruption (run the same `af auth login` with the same string within 5 minutes, or get a new string afterward) | End-to-end tests pass for pipe, refusal of `-` when standard input is a terminal (naming `af auth login` without an argument), `--token-file`, lost-answer repeat login (and refusal after deletion or replacement), interrupted-after-send message, non-terminal refusal without `--yes`, `/.afakt` refusal, and log/error redaction |
| 19 | Add the hidden prompt of `af auth login` at a terminal, using `Session.Secret` of `internal/platform/cliprompt` unchanged | Tests paste a string of at least 2,100 characters into the prompt, in a pseudo-terminal on Linux and macOS, and in a real console on Windows as `cliprompt`'s tests in `internal/platform/osdrivers/terminal/prompttest` do. They verify refusal without a terminal, and that the string doesn't appear on the screen or in logs and errors |
| 20 | Add `af auth status` and `af auth logout` (including unreachable-server local cleanup warning) | End-to-end tests verify status output (including inside a workload), immediate revocation on confirmed logout, refusal of pre-logout certificates, and the local-only cleanup warning when the server is unreachable |
| 21 | Wire `af`'s TLS client (`signin.json` expiry check, status `4` on `not-signed-in` and `sign-in-expired` for commands that need a sign-in, and workload proxy fallback when `/.afakt` exists) into `af`'s server-calling commands. Depends on the separate work moving `agent` and `workload` commands to `af` (on `main`, `af agent` has only `check-command`) | Signed-in `af agent run` works against a remote server, commands needing a sign-in exit with status `4` when unsigned or expired (while `af auth login`, `af auth status`, and local commands don't), and `af` inside a workload uses `AFAKT_TOKEN` |
| 22 | Add `af` to the programs that a release builds and that `ci/release/macos-sign.sh` signs | A release has an `af` for macOS that passes the script's checks |
| 23 | Run the four [Keychain and Codex sandbox trials](sign-in.md#required-trials-before-a-release), with an update from one signed release to the next and a live Codex session | All four trials pass and have recorded evidence |

### Automatic agent attribution

These steps don't wait for sign-in and can run in parallel. The first starts after the [trials on Linux and Windows](attribution.md#trials-before-the-build):

| Step | Pull request | Done when |
| --- | --- | --- |
| 24 | Add OS process-parent lookup under `internal/platform/osdrivers` (Linux, macOS, and Windows with start-time checks) and `internal/platform/agentdetect` reading the [first-version variables](attribution.md#variables-in-the-first-version), replacing `IsAgent` in the same change | Tests on Linux, macOS, and Windows verify nearest-harness detection (including nested harnesses), plain-terminal omission, variable-based non-interactive check, and removal of `IsAgent` |
| 25 | Format and send the `Afakt-Agent` header from `af` (and `afakt`), parse and check it on the server without failing requests on bad values, and add `agent.*` fields with `agent.session_hash` and `agent.subagent_hash` to request logs | Client and server tests verify header formatting, limits, graceful dropping of invalid values, and request log fields with hashes |
| 26 | Record parsed `Afakt-Agent` claims in audit `afakt.claims` (`source_name: client`) and on launches as `requesterClaims` | Sessions of each harness on each system record the claims of the table in audit records and launches, a plain terminal records none, and a request from a workload keeps its server-recorded launch and agent |
| 27 | Read the [session files](attribution.md#later-the-session-files) for model and effort | Detection stays within 50 ms and drops unknown or unreadable fields cleanly |

### Later

- Automatic 24-hour certificate renewal by `af` commands via `POST /v1/auth/token` (same key, locked writer, skipped in read-only sandboxes).
- Person sign-in via [RFC-0022](../0022-passkeys-and-oauth/index.md) (`af auth login ADDRESS`), which adds the sign-in-kind (`superuser` or `person`) and `user_id` columns to `af_sign_ins` and issues the same `af` X.509-SVID for person sign-ins. Superuser sign-ins then bind to the operator's account. A later sign-in on the same computer for another user or another sign-in kind ends earlier certificates and cancels open streams at once, even with the same key. A person's certificate never outlasts the sign-in's own end in [RFC-0022](../0022-passkeys-and-oauth/limits.md), and deleting the passkey ends it. Its details belong to the step that brings person sign-in.
- Linux Secret Service adapter in `internal/platform/osdrivers/secretstore`.
- Planned 90-day authority rotation with bundle updates on renewal.
