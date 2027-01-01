---
type: RFC Page
title: Sign-in flow and key storage
description: The commands, pasted string, deterministic identity, key lifecycle, concurrent access, trust bundle, storage, trials, and workload behavior for signing in.
x-afakt-id: 01mb7mge0qe4eb9yd34x0xpyg3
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2027-01-01T09:40:00Z"
tags: [security, cli]
sidebar: {label: Sign-in, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sign-in flow and key storage

One paste signs `af` in. Without user accounts, `af` signs in to a remote server by exchanging a one-time pasted string for a 24-hour X.509-SVID, following the same flow as a worker join in [RFC-0023](../0023-spiffe-identities/joining.md).

![On the server's computer, the operator runs afakt to call POST /api/v1/auth/tokens over the Unix socket and receives an encoded string. Next, the login command on the other computer reads that string from a hidden terminal prompt, standard input, or a file. Unless the caller passes the yes flag, the command prints the server and trust domain and asks at the terminal. It then derives a deterministic UUIDv5 ID and gets its private key, which it makes if there's none. With a certificate request ready, it connects over Transport Layer Security (TLS) 1.3 and checks the exact SPIFFE ID /server against the trust bundle. After that check passes, it posts the one-time token, UUIDv5 ID, hostname, and certificate request to /v1/auth/login. The server spends the token and saves the sign-in with its public key. It returns a 24-hour X.509-SVID and the current trust bundle. Last, the login command checks the certificate with GET /v1/auth/whoami and replaces signin.json atomically.](./sign-in.d2)

## The commands

**Server side (`afakt`, on the server's Unix socket only).**

| Command | Does |
| --- | --- |
| `afakt auth token create` | Creates a one-time sign-in token valid for 5 minutes. At a terminal, prints the encoded string once and the `af auth login` command apart, with no line that has both (printing the string once is fine because it works once, for five minutes). `--plain` (also for `afakt worker token create`) prints only the encoded string for pipes and scripts. `--json` prints the structured object |
| `afakt auth token list` | Shows each token with its ID, when it ends, and which sign-in ID and computer name used it. Never prints the token itself |
| `afakt auth token delete ID` | Deletes an unused token (with `--dry-run` support). Refuses a token that somebody already used |
| `afakt auth list` | Lists active `af` sign-ins with their ID, computer hostname, sign-in time, and certificate expiry (plus sign-in kind once RFC-0022 adds person sign-in) |
| `afakt auth delete ID` | Ends a sign-in on the server at once (with `--dry-run` support). It revokes the certificates and cancels open streams |

The server routes live on the Unix socket only, never on the `af` API listener: `POST` and `GET /api/v1/auth/tokens`, `DELETE /api/v1/auth/tokens/{id}`, `GET /api/v1/auth/sessions`, and `DELETE /api/v1/auth/sessions/{id}`.

**Client side (`af`, on the user's computer).**

| Command | Does |
| --- | --- |
| `af auth login` | Without an argument at a terminal, asks for the sign-in string with a hidden prompt that doesn't show what somebody pastes, and refuses without a terminal. Also reads from standard input with `-` (refusing if standard input is a terminal, naming `af auth login` without an argument) or from a file with `--token-file PATH`, and never takes the string as a command-line argument. Prints the server and trust domain, then asks at the terminal unless the caller passes `--yes`. After confirmation, exchanges the token for a 24-hour certificate for this computer's key, which it makes if there's none |
| `af auth status` | Shows the server address, trust domain, `af` SPIFFE ID, computer hostname, key storage location, certificate expiry (or that it has ended), and the agent attributes detected in this shell |
| `af auth logout` | Calls the server to end this sign-in and deletes the local private key and `signin.json`. The sign-in ends at once only when the server confirms it. If `af` can't reach the server (or can't read the key), it still deletes the local files and says that open streams and certificates continue until their end, or until `afakt auth delete ID` |

**Fitting beside [RFC-0022](../0022-passkeys-and-oauth/oauth.md#commands).**

- `af auth login` (with no positional argument, `-` for standard input, or `--token-file PATH`) creates a **superuser sign-in** using a one-time token from the server's computer. Only somebody who can run `afakt` on the server's computer can create that token, matching `afakt admin passkey create`. It stays permanently beside passkey sign-in: until accounts exist, it stands for the operator without an account. Once RFC-0022's operator account exists, it's a sign-in of that account, and never of another person's. On the `af` API's allowlisted routes, it may act on any run or workload whoever started it, while secrets, workers, sign-in tokens, and administration stay refused on the `af` API.
- Later, `af auth login https://afakt.example.com` (an `https://` address as the positional argument, with no `--token-file`) runs RFC-0022's passkey-approved person sign-in and exchanges its grant for the same kind of `af` X.509-SVID, bound to that person's user ID. A person's certificate never outlasts the sign-in's own end in [RFC-0022](../0022-passkeys-and-oauth/limits.md), and deleting the passkey ends it. Its details belong to the step that brings person sign-in. Because the first version has only superuser sign-ins, `af_sign_ins` has no sign-in-kind column yet. When person sign-in arrives, `af_sign_ins` adds the sign-in kind and user ID, and the server tells a superuser sign-in apart from a person's sign-in only from its own `af_sign_ins` record, never from anything the client sends.
- Giving both an address and `--token-file` is a flag usage error. Because an empty argument and `-` are never `https://` addresses, all forms coexist cleanly on one command.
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
- **Hidden prompt and confirmation before sending.** Running `af auth login` without an argument prompts for the string at the terminal with `Session.Secret` of `internal/platform/cliprompt`. It reads key by key without echoing pastes and drops line breaks inside a paste up to 32 KiB, ending on Enter after a marked paste or on Ctrl+D (so the prompt names Ctrl+D). A sign-in string (about 1,700 to 2,100 characters) is longer than the 1,024-byte line that a macOS terminal takes in line mode, so the prompt can't read a line at a time. The string never appears on the screen, in shell history, or on a command line. Without a terminal (including under `--json`, `CI`, or a detected agent), it refuses with `interactive-required` before reading or sending anything. Running `af auth login -` when standard input is a terminal also refuses before reading anything (because the terminal would show the string), and its error names `af auth login` without an argument. Piping (`ssh server.example.com afakt auth token create --plain | af auth login -`) displays the string nowhere. When copying by hand, `afakt auth token create` prints the string once and `af auth login` apart (never on the same line), which is fine because the string works once for five minutes. Before sending the token, unless the caller passes `--yes`, `af auth login` prints `Server:` and `Trust domain:`, states that signing in lets `af` start, read, and stop runs and workloads on that server, and asks `Sign in? [y/N]` on the terminal (even while standard input holds a piped string). Without a terminal and without `--yes`, it refuses with `interactive-required` and doesn't send anything.

### A login sent again

Only one concurrent `POST /v1/auth/login` wins a token, because one database statement marks it used.

- **Same token, same ID, and same key within 5 minutes.** If the network drops an answer and `af auth login` sends the same token again with the same UUIDv5 `ID` and public key within the token's 5 minutes, the server answers as at the first time with a 24-hour certificate and the trust bundle, if that sign-in is still the current one. If somebody has deleted that sign-in (`af auth logout` or `afakt auth delete ID`) or replaced it with another key since, the server refuses (`TokenUsed`), and the person creates a new token with `afakt auth token create`.
- **Same token with a different ID or key.** Within the token's 5 minutes, the server refuses it with `TokenUsed` (naming the token ID), which tells the operator that somebody else used it first. After the 5 minutes end, the server refuses the token as expired before it looks up whether somebody used it. `afakt auth token list` on the server shows whether somebody used it and which sign-in did.
- **Interrupted after sending.** If the person stops `af auth login` after it has sent the string and before the server's answer arrives, `af` says that the sign-in may have worked and names the next command: the same `af auth login` with the same string within the 5 minutes, and otherwise a new string from `afakt auth token create`.

## Identity of a user on a computer

A signed-in `af` gets the SPIFFE ID `spiffe://DOMAIN/af/ID`, where `DOMAIN` is the server's trust domain (the same one workers use) and `ID` is a deterministic Version 5 Universally Unique Identifier (UUIDv5) derived from the local user and computer. Signing out and signing in again on the same computer as the same user produces the same `ID`.

### What goes into the hash

`af` computes UUIDv5 using a fixed afakt namespace UUID (a constant in code, never changed) over the NUL-delimited triple `<os>\x00<machine-id>\x00<username>`:

| System | Machine ID source | Notes |
| --- | --- | --- |
| macOS | `IOPlatformUUID` from `IOPlatformExpertDevice` (`IOKit`) | Normalized to lowercase, read in process without spawning a child |
| Linux | `/etc/machine-id` (fallback `/var/lib/dbus/machine-id`) | Trimmed and required to be non-empty |
| Windows | `MachineGuid` under `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Cryptography` | Normalized to lowercase |

- **No hostname or hardware address.** A hostname changes when somebody renames the computer, and a hardware address changes with the network adapter or private Wi-Fi addresses. Neither belongs in the hash.
- **The raw machine ID never leaves the computer.** `af` sends only the one-way UUIDv5 hash to the server.
- **Missing machine ID.** If the system has no readable machine ID (for example, a minimal Linux container without `/etc/machine-id` or an all-zero value), `af auth login` fails closed with `no-machine-id`, naming where it looked and how to initialize one (such as `systemd-machine-id-setup` on Linux). It doesn't fall back to a hostname or a random value on its own.
- **Cloned virtual machines.** Cloned virtual machines that haven't reset their machine ID produce the same UUIDv5 for the same user name. A clone made before the first sign-in makes its own key. Its sign-in ends the original's [at once](#the-key-and-lifetime). A clone made after it has a copy of the key, so both stay signed in as one and nothing stops either. The audit record of each sign-in has the hostname and network address. To separate them, reset the clone's machine ID, run `af auth logout` and sign in again on it, and then sign in again on the original, because that logout ended the shared sign-in.
- **The hash doesn't prove anything.** The one-time token is the proof that authorizes the sign-in. The UUIDv5 only identifies which record it belongs to.
- **Human-readable hostname.** `af auth login` also sends the computer's sanitized hostname (lowercase ASCII letters, digits, dots, and hyphens, up to 63 characters, stripping control characters as in RFC-0022) so `afakt auth list` and audit records show a name people can read.
- **Audit records.** Until RFC-0022 adds user accounts, the server records requests from a superuser sign-in over the `af` API as the operator with sign-in kind `superuser` from that computer (`afakt.proof` is `certificate`, `actor.session.uid` is the `af` sign-in ID, and `src_endpoint.hostname` is the recorded computer name), plus the claimed agent attributes in `afakt.claims`. Once accounts exist, a superuser sign-in records the operator's account and a person's passkey sign-in records that person's user ID, with the sign-in kind read from `af_sign_ins`.

## The key and lifetime

- **One key until the sign-out.** `af auth login` makes an ECDSA P-256 private key if there's none, and stores it before it sends anything. Otherwise, it uses the key that's there and asks for a new certificate for it. A daily sign-in changes only the certificate, and a later renewal does the same. The private key never leaves the computer. `af auth logout` deletes it.
- **A stolen key takes a sign-out.** Somebody who thinks that a thief has the key runs `af auth logout` and signs in again, which makes a new key. `afakt auth delete ID` alone ends the certificates at once, but the key stays on the computer, and the next sign-in gets a certificate for it.
- **Earlier certificates stay good.** A certificate from before the daily sign-in lasts until its own 24 hours end, because it's for the key of the current sign-in. Commands and long requests that are already running go on. With person sign-in (RFC-0022), a later sign-in on the same computer for another user or another sign-in kind ends earlier certificates and cancels open streams at once, even if the key is the same (see [Later](listener-and-shared-code.md#later)).
- **Public-key check on every request.** The server stores the public key of the current sign-in in the sign-in record for `ID`. On every request, it compares the presented certificate's public key against that record alongside the authority signature, expiry, and `identity_certificates`. A sign-in with the same `ID` and another key ends the one before at once: the server refuses its certificates and cancels its open streams. A certificate from before a confirmed sign-out stays refused, because the sign-out removes it from `identity_certificates` and the next sign-in has another key.
- **24-hour lifetime.** `af` certificates last 24 hours, valid from 10 minutes before issue (`CertificateBackdate`) to tolerate clock skew. This is a constant (`AFCertificateLifetime`) in `internal/modules/identity/lifetimes.go`, beside the worker's 1-hour lifetime in RFC-0023.
- **Daily scripts.** Until afakt builds automatic renewal, a daily job signs in again by piping `afakt auth token create --plain` on the server into `af auth login - --yes` on the user's computer. The daily script runs without a terminal on either computer.
- **After the 24 hours end.** Before dialing, `af` checks its saved certificate's `NotAfter` (and if the local clock is behind, the server rejects the expired certificate at handshake or request check). Any `af` command that needs a sign-in exits at once with status **`4`** (`sign-in-expired` or `not-signed-in`) and never starts a sign-in or opens a prompt (`af auth login`, `af auth status`, and commands that don't call the server run without exiting with status `4`):

```text
error: sign-in-expired: your sign-in to https://af-api.example.com:8444 ended; on the server run `afakt auth token create`, then run `af auth login` here
```

- **Open long requests at expiry.** As on the worker API (`whileProven` in `internal/httpapi/worker/proof.go`), the server bounds each request's context to the presented certificate's `NotAfter`. When a 24-hour certificate ends while a long request (such as following a run's output) is open, the server cancels the open stream. `af` exits with status `4` and prints the sign-in command, noting that **the run itself continues on the server.**
- **Running launches continue.** A launch or workload that `af` started runs on the server and its workers independently of `af`'s client certificate. Expiry, sign-out, or deletion of an `af` sign-in never stops running launches or workloads.

### A missing or unreadable key

| What's wrong | What `af auth login` does | How the person gets on |
| --- | --- | --- |
| The store has no key, such as after somebody deleted the Keychain item or the file | Makes a new key in the same store and says so. The server takes it in place of the one before | Nothing more to do. Until this sign-in, commands that need a sign-in exit with status `4` |
| `af` can't open or read the store | Fails with a [code below](#key-storage), and doesn't make another key | Opens the store, or runs `af auth logout` and then `af auth login --key-in-file` |
| The key doesn't parse, or other users can read its file | Fails with `key-unreadable`, names the item or file, and doesn't overwrite it | Runs `af auth logout`, then signs in again |

`af auth logout` can't tell the server without the key. It then removes the local files and says that open streams and certificates continue until their end, or until `afakt auth delete ID` or a sign-in with a new key ends them. If the store also refuses to delete the key, `af` still removes `signin.json`, and its message says which item to delete by hand. Until then, a sign-in that uses the system's store takes that key again.

### Later: automatic renewal

Renewal isn't part of the first version. In a later step, when any `af` command sees that its 24-hour certificate is in the second half of its lifetime, it acquires an exclusive lock on `signin.lock` and re-reads `signin.json` (skipping renewal if another command already renewed). Next, it builds a certificate request for the **same** private key and calls `POST /v1/auth/token` using the current certificate. Last, it atomically replaces `signin.json` with the new certificate and trust bundle and releases the lock. `af` doesn't run a background daemon for renewal. If a command runs in a read-only sandbox that can't open the lock or replace `signin.json`, it skips renewal and uses the current certificate until expiry.

## Commands at the same moment

Sessions of Claude Code, Codex, and agy run `af` side by side. At any moment, a daily script or the user can replace the certificate with `af auth login`, and each `af` command on Linux, macOS, or Windows still needs a key and a certificate that match, without taking a write lock that a read-only sandbox would refuse:

1. **One key under one name.** It's the item `afakt-af/key` in the Keychain or Credential Manager, or the file `af.key`. A sign-in doesn't change it.
2. **One atomic file.** Only after the server returns the new certificate and `GET /v1/auth/whoami` succeeds does `af auth login` replace `signin.json` (`{address, trustDomain, trustBundle, clientId, certificate, keyInFile}`) using `internal/platform/atomicfile.Replace`. That helper writes and syncs a temporary file, then renames through `os.OpenRoot` (which works on Windows NTFS even while concurrent readers hold the file open) and syncs the folder.
3. **Readers take no lock.** An ordinary `af` command reads `signin.json` with `atomicfile.Read` and then the key. The certificates from before and after a daily sign-in are for the same key, so either one works. A read can fail only if somebody signs out at that moment, and then the answer `not-signed-in` is right.
4. **Writers take a lock.** `af auth login`, `af auth logout`, and later renewal serialize on `signin.lock` via `internal/platform/osdrivers/files.WaitLock`. A sign-in holds it from its look for the key until it has replaced `signin.json`, so two first sign-ins at once don't make two keys.

## The trust bundle and a new authority

The pasted string contains the server's current SPIFFE trust bundle, and the login response returns the current bundle as well. `af` keeps the newer one (by `spiffe_sequence`) in `signin.json`, never accepting a lower sequence number.

In the first version, the server has one authority key (as in [RFC-0023](../0023-spiffe-identities/authority.md#changing-the-authority)). If the operator replaces the authority with `afakt admin authority create`, the server discards all old certificates and closes open connections. On the next request from another computer, `af`'s Transport Layer Security (TLS) handshake fails because the server presents a certificate signed by the new authority. `af` fails with `server-untrusted`, explaining that the server's certificate doesn't match the saved trust bundle (either the server rotated its authority or another server answered) and telling the user to sign in again with `af auth login` using a fresh string from `afakt auth token create`. Running `af auth login` (or piping to `af auth login -`) replaces the trust bundle and certificate without requiring `af auth logout` first, and keeps the key.

Later, when RFC-0023 adds planned authority rotation (90-day dual-root overlap) and `af` adds automatic renewal, each renewal response updates `signin.json`'s trust bundle automatically before the server switches signers.

## Ending a sign-in

The server looks up the active sign-in record and `identity_certificates` at **every** request, as it checks workers on the worker API. Deleting a sign-in ends it at once when the server confirms it: `afakt auth delete ID` or a confirmed `af auth logout` removes the sign-in record and its rows from `identity_certificates` and cancels any open streams for that sign-in, and `af auth logout` also deletes the local key. Any further request with that certificate fails at once with `401` (`not-signed-in`), and `af` exits with status `4`. If `af auth logout` can't reach the server, it deletes the local key and `signin.json` and says that open streams and certificates continue until their end, or until `afakt auth delete ID`.

## Key storage

A private key never leaves this computer. For it, `af` uses the same storage places and shared platform code as a worker's lasting key:

| System | Private key store | Certificate, bundle, and settings |
| --- | --- | --- |
| macOS | Login Keychain, item `afakt-af/key` (outside `afakt/` so server secret recovery never deletes it) | `signin.json` in `af`'s state folder (not secret) |
| Windows | Credential Manager, target `afakt-af/key` (an encoded P-256 private key is about 138 bytes, well under the 2,560-byte limit) | `signin.json` in `af`'s state folder |
| Linux | Private file `af.key` (mode `0600`, verified with `files.CheckPrivateFile`) in `af`'s `0700` state folder. Secret Service comes later, as for workers | `signin.json` in `af`'s state folder |
| Any system, with `--key-in-file` or `AFAKT_AF_KEY_IN_FILE=true` | The same private file (`0600` on Unix, or restricted to user, SYSTEM, and Administrators on Windows) | `signin.json`, which records `"keyInFile": true` so later `af` commands find the file automatically |

**One choice of store lasts until the sign-out.** At the first sign-in, `af` takes the system's store, or a file if the person asks for one. On a computer whose key is in the system's store, `af` refuses a later `af auth login` with `--key-in-file` or the variable, and says to sign out first.

**An interrupted first sign-in keeps that choice.** `signin.json`, which records where the key is, doesn't exist before the first answer. Instead, `af` looks in its state folder for the key's file, `af.key`, before it makes a key. If the file is there, `af` uses that key and keeps the choice of the file. That's how the next `af auth login` finds the key of the interrupted one, also without `--key-in-file` or the variable. For the system's store, `af` records the choice in an empty file, `signin.store`, once the store answers and before it makes a key there, and from then until `af auth logout` it refuses `--key-in-file`, also with a locked store.

**No prompts on macOS.** `internal/modules/secrets/internal/adapters/secretstore/osdrivers/macos/keychain_darwin.go` already checks `kSecUnlockStateStatus` before opening a locked keychain and defines `ForbidPrompts()` (`SecKeychainSetUserInteractionAllowed(false)`), though on `main` only tests call `ForbidPrompts()`. The shared platform adapter exposes that option, and **`af` always enables `ForbidPrompts()` on macOS** so a background agent or SSH session never hangs or pops up a Keychain dialog.

**Releases don't include `af` today.** Neither the release's build nor the list of macOS programs that `ci/release/macos-sign.sh` signs has it. A [build step](listener-and-shared-code.md#sign-in-to-a-remote-server) adds it, signed like the others with the Developer ID certificate and a fixed identifier. With that, the macOS Keychain should let an updated release read `afakt-af/key` without a prompt, which the first trial below has to show.

**Explicit failure, never automatic fallback.** When `af` can't read or write the system store, it fails fast with a specific code and next step, and never switches to a file on its own:

| Failure | Code | Next step shown |
| --- | --- | --- |
| Locked keychain (such as over SSH) | `keychain-locked` | Open the keychain (`security unlock-keychain` on macOS), or run `af auth logout` and sign in again with `--key-in-file` |
| Keychain denies access without a prompt (such as a locally rebuilt binary whose signature changed) | `keychain-denied` | Use a signed release of `af`, or run `af auth logout` and sign in again with `--key-in-file` |
| No credential store (such as a Windows SSH logon without Credential Manager) | `no-key-store` | Sign in with `--key-in-file` (or `AFAKT_AF_KEY_IN_FILE=true` for scripts), after `af auth logout` if the key is in the system's store |

### Required trials before a release

Run these trials on real systems before releasing `af`'s key storage. The first needs releases that sign `af`:

1. **Signed release update on macOS.** Sign in with signed release `N`, then upgrade to signed release `N+1` with the same Developer ID and identifier. Confirm `af` reads the Keychain item with `ForbidPrompts()` enabled and no dialog.
2. **Locally built `af` on macOS.** Build `af` locally twice (changing its ad-hoc signature) and confirm the second build fails cleanly with `keychain-denied` rather than hanging or prompting. Confirm that `af auth logout` and then `--key-in-file` recover, and that `--key-in-file` works across local rebuilds. See whether that logout can delete the item.
3. **SSH session with a locked keychain on macOS.** Over SSH with the login keychain locked, confirm `af` fails at once with `keychain-locked` and no hang. Confirm that `security unlock-keychain` recovers, and also `af auth logout` followed by `--key-in-file`.
4. **Codex's sandbox and `allow` rule in a live session on macOS and Linux.** Run `af agent` and `af workload` in a live Codex session with the `~/.codex/rules` `allow` rule, verifying that both run outside the sandbox without asking and reach the `af` API over TLS using the macOS Keychain or Linux `af.key`, while `af auth login` remains outside the rule.

### Codex's sandbox

A prior trial on Linux ran probes under `codex sandbox` (Codex 0.171.0) without a model session:

| Probe | Default and `workspace-write` | With `network_access = true` |
| --- | --- | --- |
| Connect to a Unix socket, or over TCP to loopback | Refused | Works |
| Create a lock file outside the writable folders | Refused | Not tried |
| Read a file there | Works | Not tried |

Codex documents no way to give one command network access inside its sandbox, so by default `af` can't reach a remote server from inside it. With Codex, the user puts one `allow` rule in `~/.codex/rules` so Codex [runs `af agent` and `af workload` outside the sandbox](https://learn.chatgpt.com/docs/agent-configuration/rules) without asking:

```python
prefix_rule(pattern = ["af", ["agent", "workload"]], decision = "allow")
```

- **afakt doesn't write Codex's settings.**
- **Policy check on macOS.** A check with `codex execpolicy check` of Codex 0.180.0 on macOS showed that this rule matches `af` by its name and not by its full path, and doesn't allow `af auth login`.
- **Live session trial pending.** A trial in a live Codex session hasn't run yet and stays in the [required trials above](#required-trials-before-a-release).
- **Because readers take no lock,** `af` on Linux can still read `signin.json` and `af.key` when the user enables `network_access = true` without the rule, whereas `af auth login` needs write access outside the sandbox.
- **When `CODEX_SANDBOX_NETWORK_DISABLED` exists in the environment** and a connection fails, `af`'s error advises running `af` outside the sandbox.
- **Nobody has checked the sandboxes of Claude Code and agy yet.**

## Inside a workload

Inside a workload (`/.afakt` exists), `af` relies on the workload's own identity instead of a computer sign-in or Keychain key:

- `af auth login` and `af auth logout` refuse at once with `in-workload`, stating that a workload uses its own identity from the host.
- `af auth status` reports that `af` is running inside a workload under the workload's identity.
- Normal commands (`af agent …`, `af workload …`) connect to `https://api.afakt.internal` using `AFAKT_TOKEN`, which the workload proxy replaces with the workload's JWT-SVID per [RFC-0023](../0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload).
- afakt never copies a user's `af` private key or `signin.json` into a workload.
