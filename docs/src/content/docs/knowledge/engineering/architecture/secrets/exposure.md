---
type: Architecture
title: Exposure of secrets
description: What someone who breaks into each part gets, what afakt keeps out of logs and backups, and what it can't prevent.
x-afakt-id: 01magajv3ze6s901f61z11xnsg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:19:25Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:19:25Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Exposure, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Exposure of secrets

This page follows a value through each place where it exists, even for a moment, and says what an attacker finds there. It's for people who review the design, and for people and agents who change a part that touches a value. For the attackers that the design expects, see the [threat model](../../security/threat-model/index.md).

## Places

| Place | For how long | Who can get it there |
| --- | --- | --- |
| The person's clipboard and terminal, for an API key | Until something overwrites it | Every program of that user |
| Connection from the command to the server | One request | Whoever has the private key of the server's certificate. On one machine, the user |
| Memory of the vendor's tool and the provider | Seconds to minutes | The administrator. On some systems, other programs of the same user |
| The sign-in folder | One run | Programs of the same user, and the administrator |
| The store | Until afakt deletes the version | See [the adapters](stores.md#adapters) |
| Memory of the server | While a grant lasts, and for some time after | The administrator, and whoever takes over the server |
| Connection from the gateway to the vendor | Each request | The vendor |
| The output of `decrypt` | Up to the person | Whoever sees the screen or the file |

## Effects of a break-in

| Someone controls | They get | They don't get |
| --- | --- | --- |
| A workload or its agent | Model requests through the gateway, until the launch ends | Any value, or a list of secrets |
| A worker | The same, for each workload on it | Any value |
| The database, read-only | Names, types, accounts, and the audit log | Any value |
| The database, with writes | Also the power to point a profile at another secret of the right type | Any value |
| A backup of the database | The same as with read access | Any value |
| Another program of the server's user | On Linux and Windows, everything in the store. On macOS, a prompt appears first | |
| The server process | Every value that it can read from the store | Values of other deployments |
| The machine's administrator | Everything | |

A thief can use a value until someone revokes it at the vendor. For that reason, each account has a secret of its own, and a deployment has accounts of its own.

## Protections

- **Memory dumps:** the server turns core dumps off at start. On Linux, the same [setting](https://man7.org/linux/man-pages/man2/PR_SET_DUMPABLE.2const.html) keeps other programs of the same user from reading its memory. On macOS, a signed release uses the [hardened runtime](https://developer.apple.com/documentation/security/hardened-runtime), which protects the process against others. A normal program on Windows can't do that.
- **Logs and traces:** a value has its own Go type, which prints as `[secret]` in every format. The request log leaves out the bodies of requests for secrets and the headers with a credential.
- **Crash reports:** in a stack trace, Go doesn't print the contents of strings. The server never sends a report by itself.
- **Command lines and environment:** a value never appears in either. Both are visible to other programs of the user. The commands have no option that takes a value, so a shell's history doesn't get one.
- **Backups:** the database has no values, and the encrypted file store needs a key that isn't beside it.
- **Tests:** each type has a made-up value that a test looks for afterward in logs, the database, traces, and the output of every command.

## Limits

- **The administrator of the machine gets everything,** and so does someone who controls the server's process.
- **An agent on the person's own computer runs as that person.** Until the API has authentication, it can manage secrets through the server's socket, though it can't see one.
- **On Linux and Windows, the keychain doesn't stop a program of the same user.** Run the server as a user of its own if that matters. The [encrypted file store](stores.md#linux-server) works that way.
- **Go can't reliably erase memory.** Copies of a value can remain until the program ends. Go has [an experiment](https://pkg.go.dev/runtime/secret) for that. It can come later without changing the design.
- **A vendor's tool can change.** It could write a token to a new place, and the tests wouldn't notice. The list of tested versions and the short environment make that less likely.
- **A deleted file can leave traces on a disk.** That affects the sign-in folder on macOS and Windows.
- **The vendor knows the secret.** A break-in there is beyond afakt's control.

## After a suspected leak

1. Revoke the value at the vendor. `afakt secret view` prints the address for its type.
2. Run `afakt secret rotate` with a new value.
3. Read the audit entries of the secret for uses that nobody expected.
4. Compare them with the vendor's own usage page. A thief doesn't use the gateway, so afakt's log can't show that use.

## Open questions

1. **Does the server on a personal computer run as a user of its own?** Then other programs of the person couldn't read its store or its memory. Recommendation: no, at first. The login keychain and the prompts for `decrypt` belong to the person's session, and a second user has neither.
2. **Does afakt turn on Go's experiment for erasing memory?** Recommendation: not until Go supports it without an experiment flag.
