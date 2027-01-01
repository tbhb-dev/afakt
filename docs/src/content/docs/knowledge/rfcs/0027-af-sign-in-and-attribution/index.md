---
type: RFC
title: Sign-in and agent attribution
description: Proposes how the everyday command-line program signs in to a server with an X.509-SVID, how it shares code with worker join, and how afakt records which Claude Code, Codex, or agy session outside a workload sent a request.
x-afakt-id: 01mb7gtzdbf4cbs4em00z24dbc
x-afakt-label: RFC-0027
x-afakt-rfc-status: approved
x-afakt-relations: {depends-on: [../0022-passkeys-and-oauth/index.md, ../0023-spiffe-identities/index.md]}
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T02:20:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T02:20:00Z"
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2027-01-01T09:40:00Z"
tags: [security, cli, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sign-in of `af` and agent attribution

## Summary

Agents in Claude Code, Codex, and agy sessions on the operator's computer run `af` to start, list, follow, and stop runs on a server on another computer. How does `af` sign in to that server, and how does afakt know which agent session sent each request? This RFC answers both.

1. **`af` gets a real sign-in now, without user accounts, and that sign-in is a superuser sign-in.** On the server's computer, `afakt auth token create` makes a one-time string that works for five minutes. On the other computer, `af auth login` (with a hidden prompt, or `af auth login -` over a pipe) exchanges it for an X.509-SVID, following the same flow as `afakt worker token` and `afakt worker join` in [RFC-0023](../0023-spiffe-identities/joining.md). There's only this one sign-in kind until people can sign in, so `af_sign_ins` has no kind column in the first version while every audit record records `superuser` from the first version on. Once [RFC-0022](../0022-passkeys-and-oauth/index.md)'s operator account exists, it's a sign-in of that account alongside passkey sign-in for people.
2. **The certificate lasts 24 hours, with no renewal in the first version.** After 24 hours, a person or a daily script signs in again. Automatic renewal by each `af` command comes later, without a background program.
3. **`af` shares its sign-in code with `worker join`.** The shared pieces move into `internal/platform` and `internal/modules/identity` first, before `af` uses them. Only step 1 changes behavior (giving `authority.paste` `JoinString.Encode`'s validation checks and 16 KiB size limit), while the remaining moves keep existing behavior unchanged. `worker_tokens` stays in `workloads` beside `workers`, `af_tokens` lives in `identity` beside `af_sign_ins`, and both share the token-use rules in `identity`.
4. **The `af` API keeps a separate listener once people can sign in, and `secret` commands stay on `afakt` for now.** The server exposes only what `agent` and `workload` need on `af`'s listener, and doesn't open a route there for secrets, workers, sign-in tokens, or administration, even for a superuser sign-in. Because `af auth` replaces `afakt auth`, no terminal signs `afakt` in: `afakt`'s commands for workers, secrets, and sign-in tokens run on the server's computer over its Unix socket (for example over SSH), while a person's session in the web UI keeps its right to manage workers from [RFC-0023](../0023-spiffe-identities/joining.md#who-may-do-it). When person sign-in arrives, `af` exchanges the passkey-approved grant for the same kind of X.509-SVID on this listener.
5. **`af` detects the agent that runs it,** by the nearest harness process and that harness's variables, and sends what it found with each request. The server stores that beside the caller, as a claim. See [attribution](attribution.md).
6. **Until the sign-in exists, `af` uses the server's Unix socket as on `main`.** It doesn't open an SSH connection.

**The operator approved the design on 2027-01-01.** That includes how `af` works with [Codex's sandbox](sign-in.md#codexs-sandbox) (one user `allow` rule in `~/.codex/rules` for `af agent` and `af workload`, without afakt writing Codex's settings). The RFC on essential agent commands settles the commands under `af agent` and `af workload`, and who may see, steer, and stop a run.

## Problem

An agent outside a workload runs `af` on the operator's computer while `afakt-server` runs on another host. That workflow hits real limits today:

- **`af` can't reach a server on another computer.** [RFC-0022](../0022-passkeys-and-oauth/index.md) designs sign-in for people with passkeys, web UI pages, and an HTTPS domain, and afakt hasn't built it yet. Agent launches wait for `af` to reach the server across computers now.
- **Records can't tell sessions apart.** Concurrent sessions of Claude Code, Codex, and agy share the operator's sign-in on the same computer. Without agent attributes on each request, nobody can tell afterward which session started or stopped a run.

## The sign-in

A direct pipe over SSH shows the token nowhere:

```console
$ ssh server.example.com afakt auth token create --plain | af auth login -
Server:        https://af-api.example.com:8444
Trust domain:  prod.example.com

This lets af on this computer start, read, and stop agent runs and workloads on that server.
Sign in? [y/N] y
Signed in to prod.example.com as spiffe://prod.example.com/af/6b5d8a1e-….
```

When copying by hand, `afakt auth token create` prints the string once and the `af auth login` command apart, with no line that has both (printing the string once at a terminal is fine because it works once, for five minutes). On the other computer, `af auth login` reads the string at a hidden prompt that doesn't show what somebody pastes:

```console
$ afakt auth token create
This sign-in string works once, for 5 minutes:

  afakt_af_eyJhZGRyZXNzIjoiaHR0cHM6Ly9hZi1hcGku…

On the other computer, run:

  af auth login
```

```console
$ af auth login
Paste the sign-in string (it stays hidden; press Enter after pasting, or Ctrl+D when done):
Server:        https://af-api.example.com:8444
Trust domain:  prod.example.com

This lets af on this computer start, read, and stop agent runs and workloads on that server.
Sign in? [y/N] y
Signed in to prod.example.com as spiffe://prod.example.com/af/6b5d8a1e-….
```

A daily script signs in again without a terminal by piping the token and passing `--yes`:

```sh
ssh server.example.com afakt auth token create --plain | af auth login - --yes
```

## Pages

| Page | Covers |
| --- | --- |
| [Sign-in](sign-in.md) | Commands, pasted string, deterministic identity, key lifecycle, concurrent commands, trust bundle, key storage, trials, and behavior inside a workload |
| [Listener and shared code](listener-and-shared-code.md) | The `af` API listener, route allowlist, future integration with RFC-0022, shared code moves from `worker join`, what stays apart, and the build steps |
| [Attribution](attribution.md) | How `af` finds the agent that runs it and what it reads, the `Afakt-Agent` header, server storage, session hashes, and what's left to try |
| [Security and threats](security.md) | The new credential in the threat model, risks and limits, cross-proof refusal matrix, audit records, and accepted risks |

## Requirements

These are the requirements that the design needs, to become records when afakt builds the steps:

- `afakt auth token create` creates a one-time token that expires after 5 minutes, and encodes the server address, trust domain, trust bundle, and token with the `afakt_af_` prefix. At a terminal, it prints the string once and `af auth login` apart, with no line that has both.
- `af auth login` without an argument reads the string at a terminal from a hidden prompt that doesn't show what somebody pastes, and refuses without a terminal. It also accepts `-` for standard input and `--token-file PATH` for a file, and never accepts the string as a command-line argument. `af auth login -` refuses if standard input is a terminal (because the terminal would show the string) and names `af auth login` without an argument in its error.
- `af auth login` refuses any string without the `afakt_af_` prefix, and `afakt worker join` refuses any string without `afakt_wt_`.
- `af auth login` checks that the server's certificate matches the trust bundle and has the exact SPIFFE ID `spiffe://DOMAIN/server` before it sends the one-time token.
- `af auth login` shows the server address and trust domain and asks for confirmation at the terminal unless the caller passes `--yes`. Without a terminal and without `--yes`, it refuses without sending anything.
- `af` derives a deterministic Version 5 Universally Unique Identifier (UUIDv5) from the operating system, the system's machine ID, and the local user name, and never sends the raw machine ID off the computer.
- `af auth login` makes an ECDSA P-256 private key if there's none, and otherwise asks for a certificate for the one that's there. The key never leaves the computer, and stays in the system store (or a `0600` file, chosen at the first sign-in) until `af auth logout` deletes it. On macOS, `af` forbids Keychain prompts.
- Concurrent `af` commands read `signin.json` and the key without a lock, and a command that writes them takes one.
- The server signs an X.509-SVID for `spiffe://DOMAIN/af/ID` valid for 24 hours (backdated 10 minutes), taking only the public key from the certificate request, and records it in its list of issued certificates and in the active sign-in record. Because the first version has only superuser one-time-token sign-ins, `af_sign_ins` has no sign-in-kind column yet, and every audit record records `superuser` from the first version on. Once RFC-0022 adds people and passkey sign-in, `af_sign_ins` gains the sign-in kind (`superuser` or `person`) and user ID, and a superuser sign-in binds to the operator's account and never to another person's.
- If the same one-time token arrives at `POST /v1/auth/login` again with the same sign-in ID and public key within its 5 minutes, the server answers as at the first time if that sign-in is still the current one. If somebody has deleted or replaced it since, the server refuses, and the person creates a new token. Within those 5 minutes, any other ID or key gets `TokenUsed`. Afterward, the server refuses the token as expired before it looks up whether somebody used it, and `afakt auth token list` on the server shows whether somebody used it and which sign-in did.
- If the person interrupts `af auth login` after it has sent the string and before the server's answer arrives, `af` says that the sign-in may have worked and names the next command: the same `af auth login` with the same string within the 5 minutes, and otherwise a new string from `afakt auth token create`.
- On every request to the `af` API, the server verifies the certificate's trust chain, exact `/af/ID` subject, expiry, issued-certificate entry, and active sign-in public key, and writes the sign-in kind (`superuser` in the first version, and later read only from `af_sign_ins`, never from anything the client sends) in every audit record. The server cancels open streams when the certificate ends, when somebody deletes the sign-in, or when a sign-in with another key replaces it.
- Deleting a sign-in ends its certificates and cancels open streams at once when the server confirms it (`afakt auth delete ID`, or `af auth logout` when `af` reaches the server). If `af auth logout` can't reach the server, it deletes the local files and says that open streams and certificates continue until their end or until `afakt auth delete ID`. A certificate issued before a confirmed sign-out or deletion never works again after a later sign-in with the same ID.
- A new `af auth login` with the same key leaves earlier certificates good until their own ends, and doesn't interrupt commands in flight or runs on the server. A sign-in with the same ID and another key ends the one before at once. With person sign-in (RFC-0022), a later sign-in on the same computer for another user or another sign-in kind ends earlier certificates and cancels open streams at once, even if the key is the same.
- `worker_tokens` stays in `workloads` beside `workers` and `af_tokens` goes to `identity` beside `af_sign_ins`, while both share the rules for checking a token in `identity`.
- The `af` API listener mounts only its own auth routes, `GET /api/v1/system/version` (requiring an `af` X.509-SVID like the other non-login routes), and the allowlisted `agent` and `workload` routes. The system's routes for health and status (`GET /api/v1/system/health` and `GET /api/v1/system/status`) stay off the `af` API, and secrets, workers, sign-in token management, and administration routes stay refused there, even for a superuser sign-in. `afakt`'s commands for workers, secrets, and sign-in tokens run on the server's Unix socket. On the allowlisted routes, a superuser sign-in may act on any run or workload whoever started it, without per-person limits.
- Inside a workload (`/.afakt` present), `af` refuses `af auth login` and `af auth logout` and uses the workload's own identity instead.
- Without a valid sign-in or after the 24-hour certificate ends, any `af` command that needs a sign-in exits at once with status `4`, never starts a sign-in, and prints the next command to run. `af auth login`, `af auth status`, and commands that don't call the server don't exit with status `4`.
- `af` takes the agent from the nearest `claude`, `codex`, or `agy` among its parent processes and reads only that harness's variables. Without such a process, it doesn't send an agent.
- `af` sends the harness and session ID of that agent with each request. It leaves out what a source doesn't give. A failed detection doesn't make the command fail, and an invalid value doesn't make the request fail. The first version doesn't read files. Reading session files later takes at most 50 ms.
- The server saves the attributes of an agent in `afakt.claims` and on launches as claims. A claim never sets the actor or grants a right, every view of a person's action with claims shows the session, and a request from a workload keeps the launch and agent from the server's own records.
- No token, private key, pasted string, or certificate request appears in logs, traces, errors, or Temporal.

## Changes to other pages

These pages change in pull requests of their own, next to the build steps that they describe:

| Page | Change |
| --- | --- |
| [RFC-0022](../0022-passkeys-and-oauth/index.md), approved | `afakt auth` becomes `af auth` (commands, code folder, risks, and requirements). Its statement that agents never get in this way applies to agents in workloads. Its `--token-file PATH` names a [lasting file for the sign-in](../0022-passkeys-and-oauth/oauth.md#what-stays-on-the-persons-computer), and that name has to change there, because `--key-in-file` covers it now. In this RFC, `--token-file` is a file with a string that works once, which `af` only reads |
| RFC-0022, [addresses](../0022-passkeys-and-oauth/addresses.md), and [OAuth server](../0022-passkeys-and-oauth/oauth.md) | Add the `af` API listener (`server.af_api_origin`), which `af` keeps instead of switching to bearer tokens on the REST API. Keep the one-time token sign-in beside passkey sign-in as the superuser sign-in of the operator's account. When person sign-in arrives, `af auth login ADDRESS` exchanges the passkey-approved OAuth grant for an `af` X.509-SVID bound to the person's user ID, and renewal refuses to run without write access |
| RFC-0022, [order of work](../0022-passkeys-and-oauth/steps.md#later) | Drop the separate sign-in with fewer rights for an agent outside a workload |
| [RFC-0023](../0023-spiffe-identities/index.md#parties-and-identities), approved | Add `af` sign-in tokens (`spiffe://DOMAIN/af-token/ID`, JSON Web Token (JWT) SVID, once) and `af` (`spiffe://DOMAIN/af/ID`, X.509-SVID, 24 hours) |
| RFC-0023, [joining a worker](../0023-spiffe-identities/joining.md#the-worker-token), approved | Remove the statement that a signed-in `afakt` creates worker tokens from another computer: `afakt`'s commands for workers run on the server's computer over its Unix socket (for example over SSH), while a person's session in the web UI keeps its right to manage workers |
| RFC-0023, [lifetimes](../0023-spiffe-identities/lifecycle.md#lifetimes) | Add the 24-hour `af` certificate lifetime (`AFCertificateLifetime`) to the constants table |
| RFC-0023, [tokens and routes](../0023-spiffe-identities/tokens-and-routes.md), approved | Add the `af` API listener (`server.af_api_origin`), the audience `spiffe://DOMAIN/service/af-api`, and the `/af/ID` and `/af-token/ID` checks. In its table of services, remove the entry that names `afakt` on another computer as a caller of the REST API |
| RFC-0023, [authority](../0023-spiffe-identities/authority.md#certificates-that-the-server-knows), and [threat model](../0023-spiffe-identities/threat-model.md#each-pair) | Generalize the issued-certificate table to cover `af` certificates alongside workers' certificates, and add the `af` token, `af` certificate, and `af` API to the cross-proof refusal matrix |
| RFC-0023, [changes and plan](../0023-spiffe-identities/changes-and-plan.md#folders), approved | Note that join strings, key storage, OS secret stores, and terminal confirmation live under `internal/platform` |
| [Audit record](../../engineering/architecture/audit/record.md#the-actor) and [claims](../../engineering/architecture/audit/claims.md#in-the-record) | Record `af` API requests with `proof: certificate`, sign-in ID in `actor.session`, computer hostname, sign-in kind (superuser one-time-token sign-in or person passkey sign-in), and agent attributes in `afakt.claims`. Before accounts exist, a superuser sign-in records the operator. Once accounts exist, it records the operator's account and a passkey sign-in records that person's user ID. `client` means `af` or `afakt`. Remove the line saying telling the two apart requires a sign-in agents don't have |
| [Audited actions](../../engineering/architecture/audit/actions.md) | Add `auth-tokens.create`, `auth-tokens.delete`, `auth.login` (with sign-in kind), `auth.delete`, and refused proofs on the `af` API |
| [Agent identity](../../engineering/architecture/agents/identity.md) | Note that requests from outside a workload arrive over the `af` API with claims beside the caller |
| [Errors and exit codes](../../../../../rules/engineering/errors-and-exit-codes.yaml), approved | Exit status `4` also covers `not-signed-in` and `sign-in-expired` on any `af` command that needs a sign-in |
| [Command standard](../../../../../rules/engineering/go/cli.yaml#go-cli-007), approved | Ensure `auth` and `token` (nouns) and `login`, `logout`, and `status` (verbs) are on the vocabulary lists |
| [Security pages](../../engineering/security/index.md) | Add the `af` sign-in credential, boundary, threats, and controls once built |

## Left out

- Commands under `af agent` and `af workload`, and who may see, steer, and stop a run (the RFC on essential agent commands).
- Moving `secret` commands to `af` (they stay on `afakt` for now).
- Managing workers from another computer's terminal (`afakt`'s commands for workers, secrets, and sign-in tokens run on the server's computer over its Unix socket, for example over SSH, while a person's session in the web UI keeps its right from [RFC-0023](../0023-spiffe-identities/joining.md#who-may-do-it)).
- Automatic certificate renewal by `af` commands (described briefly for a later step, not in the first build).
- User accounts, passkeys, and OAuth sign-in ([RFC-0022](../0022-passkeys-and-oauth/index.md), which comes later).
- Policies or rate limits specific to external agent sessions, and non-human programs such as continuous integration (CI).
