---
type: RFC Page
title: Sign-in flow and key storage
description: The commands, pasted string, deterministic identity, key lifecycle, concurrent access, trust bundle, storage, trials, and workload behavior for signing in.
x-afakt-id: 01mb7mge0qe4eb9yd34x0xpyg3
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-neon
  at: "2027-01-01T03:30:00Z"
tags: [security, cli]
sidebar: {label: Sign-in, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sign-in flow and key storage

One paste signs `af` in. Without user accounts, `af` signs in to a remote server by exchanging a one-time pasted string for a 24-hour X.509-SVID, following the same flow as a worker join in [RFC-0023](../0023-spiffe-identities/joining.md).

![On the server's computer, the operator runs afakt to call POST /api/v1/auth/tokens over the Unix socket and receives an encoded string. Next, the login command on the other computer reads that string. Unless the caller passes the yes flag, the command prints the server and trust domain and asks at the terminal. It then derives a deterministic UUIDv5 ID and stores a fresh private key with a certificate request before connecting over Transport Layer Security (TLS) 1.3 and checking the exact SPIFFE ID /server against the trust bundle. After that check passes, it posts the one-time token, UUIDv5 ID, hostname, and certificate request to /v1/auth/login. The server spends the token and saves the sign-in with its public key. It returns a 24-hour X.509-SVID and the current trust bundle. Last, the login command checks the certificate with GET /v1/auth/whoami, replaces signin.json atomically, and deletes any old key.](./sign-in.d2)

## The commands

**Server side (`afakt`, on the server's Unix socket only).**

| Command | Does |
| --- | --- |
| `afakt auth token create` | Creates a one-time sign-in token valid for 5 minutes and prints the command to paste. `--plain` (proposed) prints only the encoded string for scripts. `--json` prints the structured object |
| `afakt auth token list` | Shows each token with its ID, when it ends, and which sign-in ID and computer name used it. Never prints the token itself |
| `afakt auth token delete ID` | Deletes an unused token (with `--dry-run` support). Refuses a token that somebody already used |
| `afakt auth list` | Lists active `af` sign-ins with their ID, computer hostname, sign-in time, and certificate expiry |
| `afakt auth delete ID` | Ends a sign-in on the server at once (with `--dry-run` support), revoking its certificate, and cancelling open streams |

The server routes live on the Unix socket only, never on the `af` API listener: `POST` and `GET /api/v1/auth/tokens`, `DELETE /api/v1/auth/tokens/{id}`, `GET /api/v1/auth/sessions`, and `DELETE /api/v1/auth/sessions/{id}`.

**Client side (`af`, on the user's computer).**

| Command | Does |
| --- | --- |
| `af auth login -` | Reads the pasted string from standard input (`--token STRING` and `--token-file PATH` also work, though `--token` shows in process lists). It prints the server and trust domain, then asks at the terminal unless the caller passes `--yes`. After confirmation, it exchanges the token for a 24-hour certificate |
| `af auth status` | Shows the server address, trust domain, `af` SPIFFE ID, computer hostname, key storage location, certificate expiry (or that it has ended), and the agent attributes detected in this shell |
| `af auth logout` | Calls the server to end this sign-in and deletes the local private key and `signin.json`. If the server is unreachable or already ended the sign-in, it still deletes the local files and says so |

**Fitting beside [RFC-0022](../0022-passkeys-and-oauth/oauth.md#commands).**

- `af auth login -` (or `--token` / `--token-file` with no positional argument) signs in with a pasted one-time token string.
- Later, `af auth login https://afakt.example.com` (an `https://` address as the positional argument, with no token flag) runs RFC-0022's person sign-in.
- Giving both an address and a token source is a flag usage error. Because `-` is never an `https://` address, both forms coexist cleanly on one command.
- `afakt admin passkey`, `afakt admin session`, and `afakt secret` remain on `afakt`. As in RFC-0022, `af` targets one server at a time.

## The pasted string

The string has the prefix `afakt_af_` followed by base64url (without padding) of the same four-field JSON object that `afakt worker token create` produces:

```json
{
  "address": "https://af-api.example.com:8444",
  "trustDomain": "prod.example.com",
  "trustBundle": {"spiffe_sequence": 1, "keys": ["…"]},
  "joinToken": "eyJhbGciOiJFUzI1NiIs…"
}
```

- **Distinct prefix.** `afakt_af_` belongs to `af`, while `afakt_wt_` belongs to workers. Neither `af auth login` nor `afakt worker join` accepts the other's prefix. The prefix also avoids colliding with RFC-0022's `afakt_at_`, `afakt_rt_`, `afakt_dc_`, and `afakt_ac_`.
- **Single-use, 5-minute JSON Web Token (JWT) SVID.** The `joinToken` field is a JWT-SVID that expires after 5 minutes. Its subject is `spiffe://DOMAIN/af-token/ID`, and its single audience is `spiffe://DOMAIN/service/af-api`.
- **No shell quoting hazards.** Base64url contains only American Standard Code for Information Interchange (ASCII) letters, digits, `-`, and `_`, so it passes unchanged through `sh`, `bash`, `zsh`, and PowerShell. `af auth login` reuses `worker join`'s byte-order-mark stripping for files written by Windows PowerShell.
- **Confirmation before sending.** Without `--yes`, `af auth login` prints `Server:` and `Trust domain:`, states that signing in lets `af` start, read, and stop runs and workloads on that server, and asks `Sign in? [y/N]` on the terminal (even while standard input holds the piped string). Without a terminal and without `--yes` (including under `--json`, `CI`, or a detected agent), it refuses with `interactive-required` and doesn't send anything.

## Identity of a user on a computer

A signed-in `af` gets the SPIFFE ID `spiffe://DOMAIN/af/ID`, where `DOMAIN` is the server's trust domain (the same one workers use) and `ID` is a deterministic Version 5 Universally Unique Identifier (UUIDv5) derived from the local user and computer. Signing out and signing in again on the same computer as the same user produces the same `ID`.

### What goes into the hash

`af` computes UUIDv5 using a fixed afakt namespace UUID (a constant in code, never changed) over the NUL-delimited triple `<os>\x00<machine-id>\x00<username>` (proposed):

| System | Machine ID source | Notes |
| --- | --- | --- |
| macOS | `IOPlatformUUID` from `IOPlatformExpertDevice` (`IOKit`) | Normalized to lowercase, read in process without spawning a child |
| Linux | `/etc/machine-id` (fallback `/var/lib/dbus/machine-id`) | Trimmed and required to be non-empty |
| Windows | `MachineGuid` under `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Cryptography` | Normalized to lowercase |

- **No hostname or hardware address.** A hostname changes when somebody renames the computer, and a hardware address changes with the network adapter or private Wi-Fi addresses. Neither belongs in the hash.
- **The raw machine ID never leaves the computer.** `af` sends only the one-way UUIDv5 hash to the server.
- **Missing machine ID (proposed).** If the system has no readable machine ID (for example, a minimal Linux container without `/etc/machine-id` or an all-zero value), `af auth login` fails closed with `no-machine-id`, naming where it looked and how to initialize one (such as `systemd-machine-id-setup` on Linux). It doesn't fall back to a hostname or a random value on its own.
- **Cloned virtual machines.** Cloned virtual machines that haven't reset their machine ID produce the same UUIDv5 for the same user name. Because a new sign-in with the same ID replaces the active public key on the server, signing in on the clone invalidates the original's key at once instead of letting both computers share one record unnoticed. Resetting the clone's machine ID gives it its own identity.
- **The hash doesn't prove anything.** The one-time token is the proof that authorizes the sign-in. The UUIDv5 only identifies which record it belongs to.
- **Human-readable hostname.** `af auth login` also sends the computer's sanitized hostname (lowercase ASCII letters, digits, dots, and hyphens, up to 63 characters, stripping control characters as in RFC-0022) so `afakt auth list` and audit records show a name people can read.
- **Audit records.** Until RFC-0022 adds user accounts, the server records requests over the `af` API as the operator from that computer (`afakt.proof` is `certificate`, `actor.session.uid` is the `af` sign-in ID, and `src_endpoint.hostname` is the recorded computer name), plus the claimed agent attributes in `afakt.claims`.

## The key and lifetime

- **Fresh key per sign-in.** `af auth login` generates a new ECDSA P-256 private key and stores it locally before sending anything. Then it sends a certificate request signed with that key. The private key never leaves the computer and stays the same until sign-out or replacement by a new sign-in.
- **Public-key check on every request.** The server stores the public key of the current sign-in in the sign-in record for `ID`. On every request, it compares the presented certificate's public key against that record alongside the authority signature, expiry, and `identity_certificates`. **Because the deterministic `ID` comes back after a sign-out and a new sign-in, this check matters:** without it, an unexpired certificate from before the sign-out would start working again as soon as the user signed back in.
- **24-hour lifetime.** `af` certificates last 24 hours, valid from 10 minutes before issue (`CertificateBackdate`) to tolerate clock skew. This is a constant (`AFCertificateLifetime`) in `internal/modules/identity/lifetimes.go`, beside the worker's 1-hour lifetime in RFC-0023.
- **Re-signing in before expiry.** Running `af auth login -` while already signed in works without running `af auth logout` first, and replaces the sign-in record's public key with the new key. To prevent commands already in flight at that moment from failing with a spurious `401` (such as non-retried writes that submit a launch), the server keeps the replaced key in a `previous_public_key` slot for a **60-second overlap window** (proposed), capped at the old certificate's expiry, **only when replacing an active sign-in.** Sign-out and `afakt auth delete` clear both keys and forget all issued certificates at once with zero overlap.
- **Daily scripts.** Until afakt builds automatic renewal, a daily job signs in again by piping `afakt auth token create --plain` on the server into `af auth login - --yes` on the user's computer. The daily script runs without a terminal on either computer.
- **After the 24 hours end.** Before dialing, `af` checks its saved certificate's `NotAfter` (and if the local clock is behind, the server rejects the expired certificate at handshake or request check). Any `af` command exits at once with status **`4`** (`sign-in-expired` or `not-signed-in`) and never starts a sign-in or opens a prompt:

```text
error: sign-in-expired: your sign-in to https://af-api.example.com:8444 ended; on the server run `afakt auth token create` and paste its command here
```

- **Open long requests at expiry.** As on the worker API (`whileProven` in `internal/httpapi/worker/proof.go`), the server bounds each request's context to the presented certificate's `NotAfter`. When a 24-hour certificate ends while a long request (such as following a run's output) is open, the server cancels the open stream. `af` exits with status `4` and prints the sign-in command, noting that **the run itself continues on the server.**
- **Running launches continue.** A launch or workload that `af` started runs on the server and its workers independently of `af`'s client certificate. Expiry, sign-out, or deletion of an `af` sign-in never stops running launches or workloads.

### Later: automatic renewal

Renewal isn't part of the first version. In a later step, when any `af` command sees that its 24-hour certificate is in the second half of its lifetime, it acquires an exclusive lock on `signin.lock` and re-reads `signin.json` (skipping renewal if another command already renewed). Next, it builds a certificate request for the **same** private key and calls `POST /v1/auth/token` using the current certificate. Last, it atomically replaces `signin.json` with the new certificate and trust bundle and releases the lock. `af` doesn't run a background daemon for renewal. If a command runs in a read-only sandbox that can't open the lock or replace `signin.json`, it skips renewal and uses the current certificate until expiry.

## Commands at the same moment

Concurrent Claude Code, Codex, and agy sessions run `af` on the same computer while a daily script or the user runs `af auth login` to replace the key and certificate. Each `af` invocation needs a matching key and certificate on Linux, macOS, and Windows without taking a write lock (which fails in read-only sandboxes):

1. **Generation-named keys.** Each `af auth login` picks a fresh random `keyId` (`rand.Text()`) and generates a new private key. It writes that key under its own immutable name (`afakt-af/<keyId>` in the Keychain or Credential Manager, or `key-<keyId>.key` with mode `0600` on Linux or with `--key-in-file`) without touching the previous key.
2. **One atomic pointer file.** Only after the server returns the new certificate and `GET /v1/auth/whoami` succeeds does `af auth login` replace `signin.json` (`{address, trustDomain, trustBundle, clientId, certificate, keyId, keyInFile}`) using `internal/platform/atomicfile.Replace`. That helper writes and syncs a temporary file, then renames through `os.OpenRoot` (which works on Windows NTFS even while concurrent readers hold the file open) and syncs the folder.
3. **Lock-free readers with one retry.** Ordinary `af` commands take no lock. They read `signin.json` with `atomicfile.Read` and load the exact key named by `keyId`. Because `signin.json` stores both the certificate and its `keyId`, a reader never mixes an old certificate with a new key or vice versa.
4. **Writer serialization and cleanup.** Writers (`af auth login`, `af auth logout`, and later renewal) serialize on `signin.lock` via `internal/platform/osdrivers/files.WaitLock`. After replacing `signin.json`, `af auth login` deletes the old `keyId`. If a reader hits the microsecond window between reading `signin.json` and the writer deleting that old `keyId`, the key store returns not-found, and the reader re-reads `signin.json` **once** to pick up the new `{certificate, keyId}` pair.

## The trust bundle and a new authority

The pasted string contains the server's current SPIFFE trust bundle, and the login response returns the current bundle as well. `af` keeps the newer one (by `spiffe_sequence`) in `signin.json`, never accepting a lower sequence number.

In the first version, the server has one authority key (as in [RFC-0023](../0023-spiffe-identities/authority.md#changing-the-authority)). If the operator replaces the authority with `afakt admin authority create`, the server discards all old certificates and closes open connections. On the next request from another computer, `af`'s Transport Layer Security (TLS) handshake fails because the server presents a certificate signed by the new authority. `af` fails with `server-untrusted`, explaining that the server's certificate doesn't match the saved trust bundle (either the server rotated its authority or another server answered) and telling the user to sign in again with a fresh command from `afakt auth token create`. Running `af auth login -` replaces the trust bundle, key, and certificate without requiring `af auth logout` first.

Later, when RFC-0023 adds planned authority rotation (90-day dual-root overlap) and `af` adds automatic renewal, each renewal response updates `signin.json`'s trust bundle automatically before the server switches signers.

## Ending a sign-in

The server looks up the active sign-in record and `identity_certificates` at **every** request, as it checks workers on the worker API. Deleting a sign-in with `afakt auth delete ID` or `af auth logout` removes the sign-in record and its rows from `identity_certificates`. The server also cancels any open streams for that sign-in. Any further request with that certificate fails at once with `401` (`not-signed-in`), and `af` exits with status `4`.

## Key storage

The private key stays on this computer. `af` uses the same storage places and shared platform code as a worker's lasting key:

| System | Private key store | Certificate, bundle, and settings |
| --- | --- | --- |
| macOS | Login Keychain, item `afakt-af/<keyId>` (outside `afakt/` so server secret recovery never deletes it) | `signin.json` in `af`'s state folder (not secret) |
| Windows | Credential Manager, target `afakt-af/<keyId>` (an encoded P-256 private key is about 138 bytes, well under the 2,560-byte limit) | `signin.json` in `af`'s state folder |
| Linux | Private file `key-<keyId>.key` (mode `0600`, verified with `files.CheckPrivateFile`) in `af`'s `0700` state folder. Secret Service comes later, as for workers | `signin.json` in `af`'s state folder |
| Any system, with `--key-in-file` or `AFAKT_AF_KEY_IN_FILE=true` | The same private file (`0600` on Unix, or restricted to user, SYSTEM, and Administrators on Windows) | `signin.json`, which records `"keyInFile": true` so later `af` commands find the file automatically |

**No prompts on macOS.** `internal/modules/secrets/internal/adapters/secretstore/osdrivers/macos/keychain_darwin.go` already checks `kSecUnlockStateStatus` before opening a locked keychain and defines `ForbidPrompts()` (`SecKeychainSetUserInteractionAllowed(false)`), though on `main` only tests call `ForbidPrompts()`. The shared platform adapter exposes that option, and **`af` always enables `ForbidPrompts()` on macOS** so a background agent or SSH session never hangs or pops up a Keychain dialog.

**Signed macOS releases.** Release builds sign `af` for macOS with a Developer ID certificate and a fixed identifier. Updates work without a prompt. That way, the macOS Keychain access list treats an updated release as the same program and lets it read `afakt-af/<keyId>`.

**Explicit failure, never automatic fallback.** When `af` can't read or write the system store, it fails fast with a specific code and next step, and never switches to a file on its own:

| Failure | Code | Next step shown |
| --- | --- | --- |
| Locked keychain (such as over SSH) | `keychain-locked` | Open the keychain (`security unlock-keychain` on macOS) or sign in again with `--key-in-file` |
| Keychain denies access without a prompt (such as a locally rebuilt binary whose signature changed) | `keychain-denied` | Use a signed release of `af`, or sign in again with `--key-in-file` |
| No credential store (such as a Windows SSH logon without Credential Manager) | `no-key-store` | Sign in with `--key-in-file` (or `AFAKT_AF_KEY_IN_FILE=true` for scripts) |

### Required trials before the build

Run these trials on real systems before releasing `af`'s key storage:

1. **Signed release update on macOS.** Sign in with signed release `N`, then upgrade to signed release `N+1` with the same Developer ID and identifier. Confirm `af` reads the Keychain item with `ForbidPrompts()` enabled and no dialog.
2. **Locally built `af` on macOS.** Build `af` locally twice (changing its ad-hoc signature) and confirm the second build fails cleanly with `keychain-denied` rather than hanging or prompting. Confirm `--key-in-file` works across local rebuilds.
3. **SSH session with a locked keychain on macOS.** Over SSH with the login keychain locked, confirm `af` fails at once with `keychain-locked` and no hang. Confirm both `security unlock-keychain` and `--key-in-file` recover.
4. **Codex's sandbox on macOS and Linux.** Run `af` inside Codex's sandbox to test Keychain access on macOS and private file reads on Linux, along with outbound TLS to the `af` API.

### Codex's sandbox

A prior trial on Linux ran probes under `codex sandbox` (Codex 0.171.0) without a model session:

| Probe | Default and `workspace-write` | With `network_access = true` |
| --- | --- | --- |
| Connect to a Unix socket, or over TCP to loopback | Refused | Works |
| Create a lock file outside the writable folders | Refused | Not tried |
| Read a file there | Works | Not tried |

By default, `af` can't reach a remote server from inside Codex's sandbox. Proposed: the operator adds an `allow` rule to `~/.codex/rules` so Codex [runs `af` outside the sandbox](https://learn.chatgpt.com/docs/agent-configuration/rules) without asking:

```python
prefix_rule(pattern = ["af", ["agent", "workload"]], decision = "allow")
```

- **afakt doesn't write Codex's settings.**
- **Because readers take no lock,** `af` on Linux can still read `signin.json` and `key-<keyId>.key` when the user enables `network_access = true` without the rule, whereas `af auth login` needs write access outside the sandbox.
- **When `CODEX_SANDBOX_NETWORK_DISABLED` exists in the environment** and a connection fails, `af`'s error advises running `af` outside the sandbox.
- **Nobody has checked the sandboxes of Claude Code and agy yet.**

## Inside a workload

Inside a workload (`/.afakt` exists), `af` relies on the workload's own identity instead of a computer sign-in or Keychain key:

- `af auth login` and `af auth logout` refuse at once with `in-workload`, stating that a workload uses its own identity from the host.
- `af auth status` reports that `af` is running inside a workload under the workload's identity.
- Normal commands (`af agent …`, `af workload …`) connect to `https://api.afakt.internal` using `AFAKT_TOKEN`, which the workload proxy replaces with the workload's JWT-SVID per [RFC-0023](../0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload).
- afakt never copies a user's `af` private key or `signin.json` into a workload.
