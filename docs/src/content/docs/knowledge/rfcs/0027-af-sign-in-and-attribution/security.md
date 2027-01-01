---
type: RFC Page
title: Security and threat model
description: The new sign-in credential in afakt's threat model, covering its storage, access, scope, lifecycle, cross-proof refusal matrix, and audit records.
x-afakt-id: 01mb7mge0zf4e8764h4zywrk73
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
      at: "2027-01-01T08:25:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T09:01:00Z"
tags: [security, cli, agents]
sidebar: {label: Security and threats, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security and threat model

The operator trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md). Agents running in Claude Code, Codex, or agy sessions on the operator's computer share that account and its sign-in. Everything inside a workload remains hostile.

This page extends the threat models of [RFC-0022](../0022-passkeys-and-oauth/threat-model.md) and [RFC-0023](../0023-spiffe-identities/threat-model.md) with the new `af` sign-in credential.

## The new credential

| Asset | Class | Where it's stored | Who can read it | What it opens | How it ends |
| --- | --- | --- | --- | --- | --- |
| **`af` sign-in private key** (ECDSA P-256) | Restricted | Created at the first `af auth login` on the user's computer and kept until `af auth logout`, in macOS Keychain (`afakt-af/key`), Windows Credential Manager (`afakt-af/key`), or a `0600` file (`af.key`) on Linux or with `--key-in-file`. Never leaves the computer | On macOS, signed `af` releases with the same identifier (without prompting). On Windows, programs of the user's logon. In a file, any program of the user's account | **Only** the allowlisted `agent` and `workload` routes, `GET /v1/auth/whoami`, `DELETE /v1/auth/session`, and `GET /api/v1/system/version` on the `af` API. For a **superuser sign-in** (one-time token), that lets the caller act on any run or workload on the server regardless of who started it, without per-person limits, acting as the operator's account once accounts exist, while secrets, workers, administration, new sign-in tokens, and passkey-protected actions under RFC-0022 remain refused. Later, a person's passkey sign-in opens only what that person's rights allow on those same routes | Deleted by `af auth logout`. The server refuses its certificates at once on a confirmed sign-out, `afakt auth delete ID`, a sign-in with the same ID and another key, or `afakt admin authority create`. Once people can sign in, a sign-in for another user or sign-in kind also ends earlier certificates even with the same key. Each certificate ends after 24 hours. A person's certificate never outlasts the sign-in's own end in [RFC-0022](../0022-passkeys-and-oauth/limits.md), and deleting the passkey ends it |
| **`af` pasted sign-in string** (`afakt_af_…`) | Confidential | Created on the server's Unix socket, and never stored on the server. Sent through an SSH pipe to `af auth login -`, copied from the server terminal into `af auth login`'s hidden prompt, or read from a file passed to `--token-file` (which `af` doesn't delete) | Whoever sees the server terminal where `afakt auth token create` printed it once, the clipboard while copying it, or (with `--token-file`) whoever can read that file's path. `af` doesn't delete the `--token-file` file. After the first use of its string, the string can't sign in another key or another ID. Within its 5 minutes, the same key with the same ID can [repeat the sign-in](sign-in.md#a-login-sent-again) while that sign-in is still the current one, which is the answer to a lost reply. After the 5 minutes, the string can't sign in at all. Prefer piping directly over SSH (`af auth login -`), and when using `--token-file`, use a file that only the user can read. `af auth login` reads pastes through a hidden prompt and has no command-line flag for the string. It also refuses `-` when standard input is a terminal | One superuser `af` sign-in (`POST /v1/auth/login`). Only somebody who can run `afakt` on the server's computer can create it, matching `afakt admin passkey create` | On first use for any other key or ID, after 5 minutes for every key, or on `afakt auth token delete ID` while unused |
| **`af` X.509-SVID and `signin.json`** | Internal (not secret) | `signin.json` in `af`'s state folder | Programs of the user's account | Useless without the matching private key | Replaced in the file at the next sign-in, while the earlier certificate still works until its 24 hours end. Deleted on `af auth logout` |

**New trust boundary.** The boundary sits between the user's computer (`af`) and the server's `af` API listener over Transport Layer Security (TLS) 1.3 and HTTP/2. Both sides prove their identity with X.509-SVIDs (or server X.509-SVID plus one-time token at login), with the server terminating TLS directly and `SessionTicketsDisabled: true`. As in [RFC-0023](../0023-spiffe-identities/threat-model.md#boundaries-phase-4), the `af` API assumes a private network by default. Opening it to the internet requires per-address rate limits first.

## Risks and limits

| Risk | What limits it | What stays |
| --- | --- | --- |
| Somebody steals the private key and certificate of a superuser `af` sign-in | The allowlist on the `af` API blocks secrets, workers, sign-in tokens, and administration, and anything requiring a passkey under RFC-0022 remains unavailable. Each request checks the server. On the server, `afakt auth delete ID`, a confirmed `af auth logout`, a sign-in for the same ID with a new key, or `afakt admin authority create` revokes its certificates and cancels open streams at once. Each certificate also ends after 24 hours. Running `af auth logout` and signing in again replaces the local key so later sign-ins don't issue new certificates for the stolen key | Until ended, the thief has superuser access across the allowlisted `agent` and `workload` routes: they can start, read, follow, steer, and stop any run or workload on the server, whoever started it, bypassing any per-person rights added later. `afakt auth delete ID` alone stops current certificates at once, while a daily sign-in on that computer issues a new certificate for the same key until `af auth logout` deletes it |
| Somebody replays a certificate from before a sign-out or deletion after the user signs back in with the same UUIDv5 ID | Sign-out and deletion forget all rows in `identity_certificates`, and every request also compares the certificate's public key against the server's active sign-in record | None once the server has confirmed the sign-out. If `af` couldn't reach the server, open streams and certificates go on until their end, or until `afakt auth delete ID` or a sign-in with a new key |
| Somebody intercepts the pasted `afakt_af_` string and uses it first | Single-use atomic update, 5-minute expiry. Within the 5 minutes, the operator's paste fails with `TokenUsed` naming the token ID. Afterward, the server refuses the token as expired before it looks up whether somebody used it. Either way, `afakt auth token list` on the server shows whether somebody used it and which sign-in did, and `afakt auth delete ID` ends it | Their superuser sign-in can act on every run and workload on the allowlisted routes until the operator deletes it |
| The operator pastes a stranger's string | `af auth login` shows the server address and trust domain and asks before sending anything (unless the caller passes `--yes`) | A stranger's string with `--yes`, or accepted by mistake, connects `af` to that server |
| A route accepts one proof in place of another (worker, workload, server, `af`, or OAuth) | Separate listeners, exact SPIFFE subject kinds, single audience per token, distinct pasted prefixes, and an automated test for every cell in the [matrix below](#cross-proof-refusal-matrix) | A new route added without its check (caught by the route test) |
| A person's passkey sign-in tries to pass as a superuser sign-in (once RFC-0022 adds person sign-in) | In the first version there's only one sign-in kind. When person sign-in arrives, `af_sign_ins` adds the sign-in kind (`superuser` or `person`) when issuing the certificate, and the server checks only its own record on every request, never anything the client sends. Only the server's Unix socket can create a superuser one-time token | Compromise of the server's computer or database allows creating a superuser sign-in, which is outside this threat boundary |
| A later sign-in on the same computer changes user or sign-in kind while keeping the same private key (once RFC-0022 adds person sign-in) | The server compares the new user ID and sign-in kind against the active sign-in record. If either changes, it removes earlier rows from `identity_certificates` and cancels open streams at once, even though the key is the same | None once person sign-in enforces this check. Until people can sign in, every `af` sign-in has the same superuser kind |
| Somebody forges an `af` certificate with a stolen authority key | `identity_certificates` check at every request refuses unknown certificates and raises an alarm. `afakt admin authority create` replaces the authority | Passing for the server toward `af` until the operator replaces the authority, same as RFC-0023 |
| Cloned virtual machines share a machine ID | A clone made before the first sign-in has its own key. Its sign-in ends the original's | A clone made after it has the key too, and both act as one sign-in until the operator [separates them](sign-in.md#identity-of-a-user-on-a-computer) |
| A hostile workload tries to use an `af` sign-in | `af` refuses when `/.afakt` exists. Workload egress blocks the server's private addresses, and workload certificates fail the `/af/ID` check on the `af` API | A workload explicitly granted network access to the `af` API plus a leaked `afakt_af_` string, mitigated by keeping strings out of workloads |
| A token, private key, pasted string, or certificate request enters logs or errors | Redacted Go types (`[secret]`), flag error scrubbing (`withoutString`), no command-line flag for the string on `af auth login`, a hidden prompt that doesn't echo pastes, `af auth login -` refusing terminal standard input, `afakt auth token create` printing the string and `af auth login` apart, and an automated log-leak test | The server's terminal output, the clipboard when copying by hand instead of piping directly, or a `--token-file` file (which whoever can read its path can read, and which `af` doesn't delete). After its first use, the string in the file can't sign in another key or another ID. Within its 5 minutes, the same key with the same ID can [repeat the sign-in](sign-in.md#a-login-sent-again) while that sign-in is still the current one, which is the answer to a lost reply. After the 5 minutes, the string can't sign in at all. Prefer piping directly to `af auth login -`, and when using `--token-file`, use a file that only the user can read |
| A misled external agent misuses `af` | Same boundary as any program in the user's account. The allowlist on the `af` API blocks secrets, workers, and administration, and `afakt.claims` records which session each request claims to come from | Anything allowed on the `agent` and `workload` routes |

## Cross-proof refusal matrix

This extends [RFC-0023's proof table](../0023-spiffe-identities/threat-model.md#each-pair) with the `af` API and its two credentials. Step 7 tests the proof checks and step 12 tests the `af` API routes (with step 13 adding the allowlisted `agents` and `workloads` routes), testing the pairs below except OAuth tokens (which wait for RFC-0022's passkeys).

| Somebody shows | `POST /v1/auth/login` (`af` API) | Rest of the `af` API | `POST /v1/join` (worker API) | `POST /v1/token` (worker API) | Rest of the worker API | Workload API | REST API (RFC-0022) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `af` sign-in token (`/af-token/ID`, aud `af-api`) | **Works** (once, 5 min) | No certificate | Audience | `typ` | No certificate | Audience | Audience |
| `af` X.509-SVID (`/af/ID`) | Doesn't count | **Works** (if active, unexpired, listed, key matches) | Refused, by its ID | Refused, by its ID | Refused, by its ID | Doesn't count | Doesn't count |
| Worker join token (`/worker-token/ID`, aud `worker-api`) | Audience | No certificate | **Works** (with statement) | `typ` | No certificate | Audience | Audience |
| Worker signed statement | `typ` | No certificate | **Works** (join statement in body) | **Works** (renewal statement, no certificate) | No certificate | `typ` | `typ` |
| Worker X.509-SVID (`/worker/ID`) | Refused, by its ID | Refused, by its ID | Doesn't count | **Works** | **Works** | Doesn't count | Doesn't count |
| Workload JSON Web Token (JWT) SVID (`/workload/ID`) | Audience | No certificate | Audience | `typ` | No certificate | **Works** (own aud) | **Works** (`api` aud) |
| Workload X.509-SVID (`/workload/ID`) | Refused, by its ID | Refused, by its ID | Refused, by its ID | Refused, by its ID | Refused, by its ID | Doesn't count | Doesn't count |
| Server X.509-SVID (`/server`) | Refused, by its ID | Refused, by its ID | Refused, by its ID | Refused, by its ID | Refused, by its ID | Doesn't count | Doesn't count |
| Person OAuth token (`afakt_at_…`) | Form | No certificate | Form | Form | No certificate | Form | **Works** |
| Guest placeholder (`afakt_placeholder_…`) | Form | No certificate | Form | Form | No certificate | Form | Form |

On the `af` API, a connection presenting any certificate whose subject isn't `spiffe://DOMAIN/af/ID` fails during the TLS handshake (`VerifyConnection`) on every route, including `POST /v1/auth/login`. When `af` dials the `af` API, it accepts only `spiffe://DOMAIN/server` signed by its trust bundle and refuses worker, workload, and `af` certificates.

## Audit records

| Action | When | Holds |
| --- | --- | --- |
| `auth-tokens.create`, `auth-tokens.delete` | Operator creates or deletes a sign-in token on the socket | Token ID, expiry, and actor |
| `auth.login` | `af` exchanges a sign-in token (or later an OAuth grant) for a certificate | Token ID (for a one-time token), `af` sign-in ID, sign-in kind (`superuser` in the first version, and `superuser` or `person` once accounts exist), user ID once accounts exist, computer hostname, public-key SHA-256, certificate serial, network address, and whether it replaced an active sign-in |
| `auth.delete` | `af auth logout` or `afakt auth delete ID` ends a sign-in | `af` sign-in ID, computer hostname, and who ended it |
| Refused proof (as in [audited actions](../../engineering/architecture/audit/actions.md#refusals)) | Invalid token, wrong certificate, mismatched public key, or unlisted certificate on the `af` API | Route pattern, rule name, network address, and (for an unlisted certificate) subject ID and serial |

Every API action performed by a signed-in `af` records `afakt.proof: certificate`, `actor.session.uid` set to the `af` sign-in ID, `src_endpoint.hostname` set to the computer's recorded hostname, and any detected agent attributes in `afakt.claims`. The record also specifies the sign-in kind: `superuser` from the first version on, and `superuser` or `person` (read from `af_sign_ins`) once RFC-0022 adds passkey sign-in. Before RFC-0022 adds accounts, a superuser sign-in records the operator. Once accounts exist, it records the operator's account and a person's passkey sign-in records that person's user ID. No audit record, log line, or error contains a private key, token, pasted string, or certificate request.

## After a restore

As in [RFC-0023](../0023-spiffe-identities/security.md#after-a-restore), restoring an older database backup can resurrect an `af` sign-in deleted since the backup (while omitting certificates issued since the backup, which then fail until the user signs in again). After restoring a backup, run `afakt auth list` and delete any sign-in that shouldn't remain active.

## Accepted risks

1. **Trusted user computer and accounts.** Any program or agent session running as that user on the operator's computer can run `af` (or read `af.key` when stored in a file) with that sign-in's access on the allowlisted `agent` and `workload` routes. For a superuser sign-in, that includes any run or workload on the server, whoever started it.
2. **A stolen `af` key works with its certificates until a sign-in with a new key replaces it.** For a superuser sign-in, that grants access to any run or workload on the allowlisted routes until ended by `afakt auth delete ID`, a confirmed `af auth logout`, a sign-in with a new key, `afakt admin authority create`, or the certificate's 24-hour expiry. `afakt auth delete ID` stops current certificates at once, while a later sign-in on that computer reuses the old key until `af auth logout` deletes it. Even then, the key opens only what [the table above](#the-new-credential) lists, leaving out secrets, workers, administration, and new sign-in tokens.
3. **Agent attributes come from the caller as claims.** Audit records and displays show which session says that it ran `af`, but authorization checks never read it. That includes the case of an agent whose command doesn't have its harness among the parent processes and so looks like the person.
4. **An old database backup can bring back a deleted sign-in** until the operator removes it with `afakt auth delete`.

---

*An AI model drafted this security analysis. Review it before relying on it for production risk decisions.*
