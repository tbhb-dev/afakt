---
type: Architecture
title: Exposure of secrets
description: What someone who breaks into each part gets, what afakt keeps out of logs and backups, and what it can't prevent.
x-afakt-id: 01magajv3ze6s901f61z11xnsg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:44:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Exposure, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Exposure of secrets

This page says what an attacker gets, and what limits it. It's for people who review the design, and for people and agents who change a part that touches a value. For the attackers that the design expects, see the [threat model](../../security/threat-model/index.md).

## Effects of a break-in

| Someone controls | They get |
| --- | --- |
| A workload or its agent | Model requests through the gateway, until the launch ends. No value, and no list of secrets |
| A worker | The same, for each workload on it. No value |
| The database, read-only, or a backup of it | Names, types, accounts, and the audit log. No value |
| The database, with writes | Also the power to point a profile at another secret of the right type. No value |
| Another program of the server's user | What's in the clipboard, and on some systems the [temporary home](providers.md#vendors-tools) during a run. On Linux and Windows, everything in the store. On macOS, a prompt appears first. Through the socket, [tokens](access.md#tokens-for-private-images) that read private images (proposed). For the seconds of a [check](providers.md#checks), a Gemini key (proposed) and the Claude token in a mode `0600` settings file inside the temporary home |
| The server process | Every value that it can read from the store, but none of other deployments |
| The machine as administrator | Everything |

A thief can use a value until someone revokes it at the vendor. For that reason, each account has a secret of its own, and a deployment has accounts of its own.

## Protections

- **Memory:** the server turns core dumps off at start. On Linux, the same [setting](https://man7.org/linux/man-pages/man2/PR_SET_DUMPABLE.2const.html) keeps other programs of the same user from reading its memory. On macOS, the [hardened runtime](https://developer.apple.com/documentation/security/hardened-runtime) of a signed release does. Windows has nothing like it for a normal program.
- **Logs, traces, and crash reports:** a value has its own Go type, which prints as `[secret]` in every format. The request log leaves out the bodies of requests for secrets and the headers with a credential. The gateway replaces a provider's `401` with an answer of its own, and doesn't search other answers for a value.
- **Command lines and environment:** other programs of the user can see both. A value is never in a command line, and no command has an option that takes one.
- **Backups:** the database has no values, and the key of the encrypted file store isn't beside it.
- **Tests:** each type has a made-up value that a test looks for afterward in logs, the database, traces, and the output of every command.

## Limits

- **On Linux and Windows, the keychain doesn't stop a program of the same user.** Run the server as a user of its own if that matters, with the [encrypted file store](stores.md#linux-server). On a personal computer the server runs as the person (proposed), because the login keychain and the prompts for `reveal` belong to the person's session.
- **Go can't reliably erase memory.** Copies of a value can remain after a grant, until the program ends.
- **A provider runs inside the server,** so a mistake in one, such as in reading a tool's output, can reach every value.
- **A vendor's tool can change.** It could write a token to a new place, and the tests wouldn't notice. On macOS, afakt checks who signed `claude` before running it, which proves the signer rather than harmless behavior.

## After a suspected leak

[Stop all model use at once](../../../../manual/guides/workloads/stop-model-use.md) has the steps that work today. Once `afakt secret` exists:

1. Revoke the value at the vendor. `afakt secret view` prints the address for its type.
2. Run `afakt secret rotate` with a new value.
3. Read the audit entries of the secret for uses that nobody expected.
4. Compare them with the vendor's own usage page. A thief doesn't use the gateway, so afakt's log can't show that use.
