---
type: Architecture
title: Exposure of secrets
description: What someone who breaks into each part gets, what afakt keeps out of logs and backups, and what it can't prevent.
x-afakt-id: 01magajv3ze6s901f61z11xnsg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:31:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:31:22Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Exposure, order: 9}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/command-line-tool/hidden-sign-in.yaml
    - ../../../../../../requirements/server/secrets-stay-inside.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Exposure of secrets

This page says what an attacker gets, and what limits it. It's for people who review the design, and for people and agents who change a part that touches a value. For the attackers that the design expects, see the [threat model](../../security/threat-model/index.md).

## Effects of a break-in

| Someone controls | They get |
| --- | --- |
| A workload or its agent | Model requests through the gateway, until the launch ends, or without an agent the instance, and whatever its entries allow. afakt gives it no value and no list of secrets, but a site can [repeat a value or issue a short-lived credential](../../../rfcs/0009-credential-brokering/security.md#limits-of-the-protection) |
| A workload's proxy | The values of that workload's entries. In the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#gaps), it has no sandbox, and so the rights of the user's account |
| A worker's computer | What each workload on it has, [also the values of its entries](../../../rfcs/0023-spiffe-identities/security.md#accepted). The worker itself never gets a value |
| The database, read-only, or a backup of it | Names, types, LLM profiles, and the audit log. No value |
| The database, with writes | Also the power to point a profile at another secret of the right type. No value |
| Another program of the server's user | What's in the clipboard, and on some systems the [temporary home](providers.md#vendors-tools) during a run. On Linux and Windows, everything in the store. On macOS, a prompt appears first. Through the socket, asking the server to download any version of the [private image](access.md#tokens-for-private-images) that the workflow ever signed into the user's cache (never the token or a link). For the seconds of a [check](providers.md#checks), a Gemini key (proposed) and the Claude token in a mode `0600` settings file inside the temporary home |
| The server process | Every value that it can read from the store. On macOS, that includes the values of the user's other deployments, because the keychain only checks which program asks |
| The machine as administrator | Everything |

A thief can use a value until someone revokes it at the vendor. For that reason, each account has a secret of its own, and a deployment has accounts of its own.

**The values of a workload's entries are on its host** (planned). Each comes from the server to the supervisor and then to the proxy, the one place on the host that keeps it, in memory only. A guest that takes over the proxy gets them. To limit that, use a token with only the necessary rights and an end date, or a GitHub App, whose tokens work for an hour at most. After a leak, revoke a stored token at the site, and then rotate it. Taking the right away in afakt doesn't reach a running proxy until somebody builds withdrawal. Until then, end the workload. Model accounts, signing keys, and the keys of GitHub Apps stay in the server.

## The way of a Claude token

With [`afakt llm profile create`](../../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude), a new token goes through these places:

| Place | How long the token is there |
| --- | --- |
| The terminal where the person runs `claude setup-token`, and the lines that it keeps | Until the person closes it. afakt doesn't read it |
| The clipboard, and any program that keeps its history | Until the person copies something else |
| The memory of the command | From the paste to the server's answer |
| The server's Unix socket | During one request. The command first checks that the server runs as the same user |
| The memory of the server | During the request, and later while a [grant](access.md#grants) uses it |
| A settings file with mode `0600` in the [temporary home](providers.md#vendors-tools) | For the seconds of the [check](providers.md#checks) |
| The login keychain | Until someone deletes it |

Once the command has asked for a token, it reminds the person of the first two, also when something failed. It never shows the token, and no error or log has it.

The terminal hides everything that arrives from the prompt until the command ends. If someone pastes a second time during the check, the command drops that, so it doesn't get into the shell or its history. A paste that arrives after the end goes to the shell.

## Protections

- **Memory (proposed):** the server turns core dumps off at start. Today, it doesn't. The [supervisor and the proxy](../../../rfcs/0019-workload-trust-boundary/credentials.md#forbidden-places-for-a-value) turn theirs off too. On Linux, the same [setting](https://man7.org/linux/man-pages/man2/PR_SET_DUMPABLE.2const.html) keeps other programs of the same user from reading its memory. On macOS, the [hardened runtime](https://developer.apple.com/documentation/security/hardened-runtime) of a signed release does. Windows has nothing like it for a normal program.
- **Logs, traces, and crash reports:** a value has its own Go type, which prints as `[secret]` in every format. The request log leaves out the bodies of requests for secrets and the headers with a credential. The gateway passes a provider's answers on unchanged, and doesn't search them for a value.
- **Command lines and environment:** other programs of the user can see both. A value is never in a command line, and no command has an option that takes one.
- **Backups:** with a keychain, the database has no values. With a key file, it has them encrypted, and the key [doesn't belong in the same backup](stores.md#linux-server).
- **Tests:** each type has a made-up value that a test looks for afterward in logs, the database, traces, and the output of every command.

## Limits

- **On Linux and Windows, the keychain doesn't stop a program of the same user.** Run the server as a user of its own if that matters, with the [values encrypted in the database](stores.md#linux-server). On a personal computer the server runs as the person (proposed), because the login keychain and the prompts for `reveal` belong to the person's session.
- **Go can't reliably erase memory.** Copies of a value can remain after a grant, until the program ends.
- **A provider runs inside the server,** so a mistake in one, such as in reading a tool's output, can reach every value.
- **A vendor's tool can change.** It could write a token to a new place, and the tests wouldn't notice.

## After a suspected leak

[Stop all model use at once](../../../../manual/guides/workloads/stop-model-use.md) has the steps that work today. Once `afakt secret` exists:

1. Revoke the value at the vendor. `afakt secret view` prints the address for its type.
2. Run `afakt secret rotate` with a new value.
3. Read the [audit records](../audit/reading.md) of the secret for uses that nobody expected.
4. Compare them with the vendor's own usage page. A thief doesn't use the gateway, so afakt's log can't show that use.
