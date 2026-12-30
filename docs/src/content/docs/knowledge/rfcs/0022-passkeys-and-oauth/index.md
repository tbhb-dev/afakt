---
type: RFC
title: Passkeys and an OAuth server
description: People sign in to afakt with a passkey that they enroll from the server's own machine, and afakt is the OAuth server for its own command.
x-afakt-id: 01mb3yy3gses8v176j5ehb68qs
x-afakt-label: RFC-0022
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
tags: [security, web-ui, server]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Passkeys and an OAuth server

## Summary

People can't sign in to afakt today. The web UI is an empty frame: a header with the name `afakt`, and a navigation without entries. Its address answers no request to the API. Everything else needs the Unix socket on the server's own machine.

1. **People sign in with a passkey.** That replaces the planned sign-in with GitHub.
2. **Each passkey starts on the server's machine.** `afakt admin passkey create` prints an address with a code. A page there enrolls a passkey, and the person confirms it with a number in the terminal.
3. **A session in the web UI** uses a cookie that scripts can't read. Whoever deletes a passkey also ends its sessions.
4. **afakt becomes an OAuth server** for its own programs. First comes the `afakt` command on another computer. It signs in with a short code that the person approves in the web UI, and with a number that comes back from there.
5. **Agents, workloads, and workers never get in this way.** They keep the identities that they have.

The operator decided these points:

- For now, people sign in with a passkey alone. Passwords, codes by email, and GitHub accounts don't work.
- `afakt admin passkey create` sets it up. It creates the operator's account, with every right, if there's none. It can run again for each further device.
- Commands use the noun `passkey`, with the verbs `create` and `delete`.
- afakt is an OAuth server and not an OpenID Connect provider.
- Its first use is the device code. Mobile and native clients come later, with an authorization code and Proof Key for Code Exchange (PKCE).

**The operator approved the rest of the design on 2026-12-30, and afakt hasn't built any of it.** Some of it [changed after that](#after-the-threat-model). Their approval includes these five points:

- **A [browser on the same computer](oauth.md#a-browser-on-the-same-computer) follows right after the device code,** and is then the default there. Somebody can trick a person into approving a stranger's device code, and with a browser on the same computer that's much harder. SSH and machines without a browser still get the device code.
- **[Your own computer](enrolling.md#your-own-computer) waits.** The web UI at `afakt.localhost` has no sign-in until its step.
- **A new passkey only counts after the operator has checked a [number from the page](enrolling.md#the-number) in the terminal.** Browsers keep the address with the code in their history, also when the page removes it at once. With the number, a stranger who finds the code can't enroll anything.
- **A person signs in to the web UI again** after 12 hours without use, and after 7 days at the latest. For the `afakt` command, it's 30 and 90 days. These and all other limits are [settings](limits.md).
- **The API for programs has [an address of its own](oauth.md#addresses).** People still only type the web UI's address.

## The smallest version

The first version is for a server at a real HTTPS name, with one operator. It has the three commands for passkeys, the sign-in page, and the session. After that, the operator can use the web UI from any computer or phone:

```console
$ ssh server.example.com
$ afakt admin passkey create
Open this address within 10 minutes:

  https://afakt.example.com/enroll#k7Qv0mXw2ZrT9bLs4NdYpA

Waiting for a passkey. Ctrl+C cancels it.

A browser made a passkey: Firefox on macOS
Type the number that its page shows: 4719

Created passkey_01mb3z0c5vexr8j2n6q4t7w9ya for the operator.
```

The [device code](oauth.md#approval-from-another-device) for the `afakt` command is the second step, and [each later step](steps.md#order) adds one thing.

## Pages

| Page | Covers |
| --- | --- |
| [Enrolling a passkey](enrolling.md) | Accounts, the path from the command to the stored passkey, names of the server, lost devices, and backups |
| [Sessions and approvals](sessions.md) | Signing in, the session of the web UI, what replaces today's design, and approvals |
| [The OAuth server](oauth.md) | Endpoints, clients, grants, tokens, the commands, life without OpenID Connect, libraries, and what the standards require |
| [Addresses and proxies](addresses.md) | The server's listeners, and a server behind a private network's proxy |
| [Limits](limits.md) | Each limit of time and number, its value, and what goes wrong with a higher or lower one |
| [Security](security.md) | Who never gets in, what can go wrong, and the risks that stay |
| [The threat model in phases](threat-model.md) | Who attacks, what there's to steal, each threat with its ratings, and what became of it |
| [Proposed requirements](requirements.md) | What the server and the command have to do, with a test for each |
| [Tests and trials](trials.md) | What trials found out about virtual passkeys, two libraries, and neighbors of the web UI, and the tests that follow |
| [Order of work](steps.md) | Where the code goes, the steps, work left out, and what comes later |

## The security review

A security review before this RFC proposed these points, and each one is in the design:

| Point | Here |
| --- | --- |
| `list` beside `create` and `delete` | Nobody can delete the right passkey without a list |
| A code that works once, for a short time, and a server that keeps only its hash | Stricter. The hash is only in memory, and the [terminal has to confirm](enrolling.md#the-number) the result |
| The command needs the server's Unix socket | The one for administration, which only the server's own account can open |
| Each enrollment and each deletion is in the audit log | In the same transaction |
| The server needs its lasting HTTPS name before the first enrollment | The command refuses to run without one |
| Metadata at `/.well-known/oauth-authorization-server` | As [RFC 8414](https://www.rfc-editor.org/rfc/rfc8414.html) has it |
| PKCE with a loopback address where a browser is on the same machine, and the device code elsewhere | As the step right after the device code |

## After the threat model

A [full threat model](threat-model.md) of this design came after its approval. It doesn't change an answer of the operator or a point that they decided, and there's no question for them. These parts of the design changed:

- **Enrolling:** the person [types the number](enrolling.md#the-number). In the approved form, the terminal showed it too, and they answered a question with `y`.
- **Device code:** the page shows [a number that has to come back](oauth.md#approval-from-another-device) to the command.
- **Browser on the same computer:** the server [refuses the sign-in page to every other page](oauth.md#a-browser-on-the-same-computer).
- **Signing in:** the server [doesn't store open challenges](sessions.md#signing-in), and its limits don't look at the sender's address.
- **Names:** another name of the server [ends each sign-in](enrolling.md#names-of-the-server).

Some [risks stay](security.md#risks-for-the-operator-to-accept). This page proposes to accept them, and the operator can object to each one.
