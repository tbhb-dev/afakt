---
type: RFC
title: Sign-in and agent attribution
description: Proposes how the everyday command-line program signs in to a server with an X.509-SVID, how it shares code with worker join, and how afakt records which Claude Code, Codex, or agy session outside a workload sent a request.
x-afakt-id: 01mb7gtzdbf4cbs4em00z24dbc
x-afakt-label: RFC-0027
x-afakt-rfc-status: draft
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
tags: [security, cli, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sign-in of `af` and agent attribution

## Summary

Agents in Claude Code, Codex, and agy sessions on the operator's computer run `af` to start, list, follow, and stop runs on a server on another computer. How does `af` sign in to that server, and how does afakt know which agent session sent each request? This RFC answers both.

1. **`af` gets a real sign-in now, without user accounts.** On the server's computer, `afakt auth token create` makes a one-time string that works for five minutes. On the other computer, `af auth login -` exchanges it for an X.509-SVID, following the same flow as `afakt worker token` and `afakt worker join` in [RFC-0023](../0023-spiffe-identities/joining.md).
2. **The certificate lasts 24 hours, with no renewal in the first version.** After 24 hours, a person or a daily script signs in again. Automatic renewal by each `af` command comes later, without a background program.
3. **`af` shares its sign-in code with `worker join`.** The shared pieces move into `internal/platform` and `internal/modules/identity` first, each in a pull request that doesn't change behavior, before `af` uses them.
4. **The `secret` commands stay on `afakt` for now.** The server exposes only what `agent` and `workload` need on `af`'s listener, and keeps secrets, workers, sign-in tokens, and administration on its Unix socket.
5. **`af` detects the agent that runs it** and sends what it found with each request. The server stores that beside the caller, as a claim. See [attribution](attribution.md).
6. **Until the sign-in exists, `af` uses the server's Unix socket as on `main`.** It doesn't open an SSH connection.

The operator settled points 1, 2, 3, 4, 6, and the principle of point 5. Everything else in this RFC is a proposal. The RFC on essential agent commands settles the commands under `af agent` and `af workload`, and who may see, steer, and stop a run.

## Problem

An agent outside a workload runs `af` on the operator's computer while `afakt-server` runs on another host. That workflow hits real limits today:

- **`af` can't reach a server on another computer.** [RFC-0022](../0022-passkeys-and-oauth/index.md) designs sign-in for people with passkeys, web UI pages, and an HTTPS domain, and afakt hasn't built it yet. Agent launches wait for `af` to reach the server across computers now.
- **Records can't tell sessions apart.** Concurrent sessions of Claude Code, Codex, and agy share the operator's sign-in on the same computer. Without agent attributes on each request, nobody can tell afterward which session started or stopped a run.

## The sign-in

```console
$ afakt auth token create
Run this on the other computer within 5 minutes. It works once.

  echo afakt_af_eyJhZGRyZXNzIjoiaHR0cHM6Ly9hZi1hcGku… | af auth login -
```

```console
$ echo afakt_af_eyJhZGRyZXNzIjoiaHR0cHM6Ly9hZi1hcGku… | af auth login -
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
| [Attribution](attribution.md) | What `af` detects about the agent that runs it, the `Afakt-Agent` header, server storage, session hashes, and hooks |
| [Security and threats](security.md) | The new credential in the threat model, risks and limits, cross-proof refusal matrix, audit records, and accepted risks |

## Requirements

These are the requirements that the design needs, to become records when afakt builds the steps:

- `afakt auth token create` creates a one-time token that expires after 5 minutes, and encodes the server address, trust domain, trust bundle, and token with the `afakt_af_` prefix.
- `af auth login` refuses any string without the `afakt_af_` prefix, and `afakt worker join` refuses any string without `afakt_wt_`.
- `af auth login` checks that the server's certificate matches the trust bundle and has the exact SPIFFE ID `spiffe://DOMAIN/server` before it sends the one-time token.
- `af auth login` shows the server address and trust domain and asks for confirmation at the terminal unless the caller passes `--yes`. Without a terminal and without `--yes`, it refuses without sending anything.
- `af` derives a deterministic Version 5 Universally Unique Identifier (UUIDv5) from the operating system, the system's machine ID, and the local user name, and never sends the raw machine ID off the computer.
- `af` generates an ECDSA P-256 private key at sign-in that never leaves the computer and stores it in the system store (or a user-chosen `0600` file). On macOS, it forbids Keychain prompts, and it pairs each certificate with its matching key atomically so concurrent commands never read a mismatched pair.
- The server signs an X.509-SVID for `spiffe://DOMAIN/af/ID` valid for 24 hours (backdated 10 minutes), taking only the public key from the certificate request, and records it in its list of issued certificates and in the active sign-in record.
- On every request to the `af` API, the server verifies the certificate's trust chain, exact `/af/ID` subject, expiry, issued-certificate entry, and active sign-in public key. It cancels open streams when the certificate ends or when somebody deletes the sign-in.
- Deleting a sign-in (`af auth logout` or `afakt auth delete ID`) ends the certificate at once. A certificate issued before a sign-out or deletion never works again after a later sign-in with the same ID.
- A new `af auth login` before the previous 24-hour certificate ends replaces the sign-in without interrupting commands already in flight or runs already started on the server.
- The `af` API listener mounts only its own auth routes and the allowlisted `agent` and `workload` routes, refusing secrets, workers, sign-in token management, and administration routes.
- Inside a workload (`/.afakt` present), `af` refuses `af auth login` and `af auth logout` and uses the workload's own identity instead.
- Without a valid sign-in or after the 24-hour certificate ends, any `af` command exits at once with status `4`, never starts a sign-in, and prints the next command to run.
- `af` sends the harness and session ID of the agent that runs it with each request. Failed detection never fails the command, detection adds at most 50 ms, invalid values drop without failing the request, and an unclear harness sends `unknown` without a session.
- The server saves the attributes of an agent in `afakt.claims` and on launches as claims. A claim never sets the actor or grants a right, every view of a person's action with claims shows the session, and a request from a workload keeps the launch and agent from the server's own records.
- No token, private key, pasted string, or certificate request appears in logs, traces, errors, or Temporal.

## Changes to other pages

Approved pages don't change in this draft. Once the operator approves this RFC, these pages need updates:

| Page | Change |
| --- | --- |
| [RFC-0022](../0022-passkeys-and-oauth/index.md), approved | `afakt auth` becomes `af auth` (commands, code folder, risks, and requirements). Its statement that agents never get in this way applies to agents in workloads |
| RFC-0022, [addresses](../0022-passkeys-and-oauth/addresses.md), and [OAuth server](../0022-passkeys-and-oauth/oauth.md) | Add the `af` API listener (`server.af_api_origin`). When person sign-in arrives, `af auth login ADDRESS` exchanges the passkey-approved OAuth grant for an `af` X.509-SVID bound to the person's user ID, and renewal refuses to run without write access |
| RFC-0022, [order of work](../0022-passkeys-and-oauth/steps.md#later) | Drop the separate sign-in with fewer rights for an agent outside a workload |
| [RFC-0023](../0023-spiffe-identities/index.md#parties-and-identities), approved | Add `af` sign-in tokens (`spiffe://DOMAIN/af-token/ID`, JSON Web Token (JWT) SVID, once) and `af` (`spiffe://DOMAIN/af/ID`, X.509-SVID, 24 hours) |
| RFC-0023, [lifetimes](../0023-spiffe-identities/lifecycle.md#lifetimes) | Add the 24-hour `af` certificate lifetime (`AFCertificateLifetime`) to the constants table |
| RFC-0023, [tokens and routes](../0023-spiffe-identities/tokens-and-routes.md), approved | Add the `af` API listener (`server.af_api_origin`), the audience `spiffe://DOMAIN/service/af-api`, and the `/af/ID` and `/af-token/ID` checks |
| RFC-0023, [authority](../0023-spiffe-identities/authority.md#certificates-that-the-server-knows), and [threat model](../0023-spiffe-identities/threat-model.md#each-pair) | Generalize the issued-certificate table to cover `af` certificates alongside workers' certificates, and add the `af` token, `af` certificate, and `af` API to the cross-proof refusal matrix |
| RFC-0023, [changes and plan](../0023-spiffe-identities/changes-and-plan.md#folders), approved | Note that join strings, key storage, OS secret stores, and terminal confirmation live under `internal/platform` |
| [Audit record](../../engineering/architecture/audit/record.md#the-actor) and [claims](../../engineering/architecture/audit/claims.md#in-the-record) | Record `af` API requests as the operator from that computer (`proof: certificate`, sign-in ID in `actor.session`, computer hostname) with agent attributes in `afakt.claims`. `client` means `af` or `afakt`. Remove the line saying telling the two apart requires a sign-in agents don't have |
| [Audited actions](../../engineering/architecture/audit/actions.md) | Add `auth-tokens.create`, `auth-tokens.delete`, `auth.login`, `auth.delete`, and refused proofs on the `af` API |
| [Agent identity](../../engineering/architecture/agents/identity.md) | Note that requests from outside a workload arrive over the `af` API with claims beside the caller |
| [Errors and exit codes](../../../../../rules/engineering/errors-and-exit-codes.yaml), approved | Exit status `4` also covers `not-signed-in` and `sign-in-expired` on any `af` request |
| [Command standard](../../../../../rules/engineering/go/cli.yaml#go-cli-007), approved | Ensure `auth` and `token` (nouns) and `login`, `logout`, and `status` (verbs) are on the vocabulary lists |
| [Security pages](../../engineering/security/index.md) | Add the `af` sign-in credential, boundary, threats, and controls once built |

## Questions for the operator

| Question | Recommendation | What it changes |
| --- | --- | --- |
| [What happens to the `af` API listener](listener-and-shared-code.md#after-person-sign-in-arrives) once RFC-0022 arrives? | Keep it, and exchange RFC-0022's person sign-in for the same `af` X.509-SVID | Replacing it with bearer tokens throws away this listener and loses key-bound proof of possession |
| [Where do the one-time token tables live](listener-and-shared-code.md#one-time-tokens-and-their-tables)? | Share the token rules in `identity`, and keep `worker_tokens` in `workloads` beside `workers` and `af_tokens` in `identity` beside `af_signins` | Putting one shared table in `identity` breaks `worker join`'s single-module transaction and foreign key, requiring two-step compensation |
| [What happens when a computer has no machine ID](sign-in.md#identity-of-a-user-on-a-computer)? | Fail closed with `no-machine-id` and tell the user how to initialize one | Falling back to an invented identifier changes the ID after each sign-out |
| [Should an active re-login keep a 60-second overlap](sign-in.md#the-key-and-lifetime) for the replaced key? | Yes, only on in-place replacement of an active sign-in (never after logout or delete) | Without overlap, a write command running during the daily re-login script can fail with 401 |
| [Which flag prints only the token string](sign-in.md#the-commands) for scripts? | `--plain` on `afakt auth token create` (and `afakt worker token create`) | Without it, scripts have to parse `--json` or strip prose |
| [Does `afakt` also send `Afakt-Agent`](attribution.md#the-header)? | Yes, because it uses the same client | Otherwise `afakt` commands run by an agent on the server's computer include no claims |
| [May Codex run `af agent` and `af workload` outside its sandbox](sign-in.md#codexs-sandbox)? | Yes, with the user's `~/.codex/rules` entry | Without it, `af` fails inside the sandbox unless the sandbox gets network access |
| [Which harness counts](attribution.md#a-harness-that-another-one-started) when one starts another? | The nearest parent process | A fixed order is simpler and names the wrong one |
| [Do launches keep the claims of their request](attribution.md#storage-on-the-server)? | Yes | Lists and reports would have to search the audit log |
| [Which subagent and model of Claude Code](attribution.md#hooks) ran a command? | Leave them out when unsure | Naming them takes hooks on each command |

## Left out

- Commands under `af agent` and `af workload`, and who may see, steer, and stop a run (the RFC on essential agent commands).
- Moving `secret` commands to `af` (they stay on `afakt` for now).
- Automatic certificate renewal by `af` commands (described briefly for a later step, not in the first build).
- User accounts, passkeys, and OAuth sign-in ([RFC-0022](../0022-passkeys-and-oauth/index.md), which comes later).
- Policies or rate limits specific to external agent sessions, and non-human programs such as continuous integration (CI).
