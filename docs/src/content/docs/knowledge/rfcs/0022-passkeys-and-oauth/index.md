---
type: RFC
title: Passkeys and an OAuth server
description: Proposes that people sign in to afakt with a passkey that they enroll from the server's own machine, and that afakt is the OAuth server for its own command.
x-afakt-id: 01mb3yy3gses8v176j5ehb68qs
x-afakt-label: RFC-0022
x-afakt-rfc-status: draft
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
2. **Each passkey starts on the server's machine.** `afakt admin passkey create` prints an address with a code. A page there enrolls a passkey, which the person then confirms in the terminal.
3. **A session in the web UI** uses a cookie that scripts can't read. Whoever deletes a passkey also ends its sessions.
4. **afakt becomes an OAuth server** for its own programs. First comes the `afakt` command on another computer. It signs in with a short code that the person approves in the web UI.
5. **Agents, workloads, and workers never get in this way.** They keep the identities that they have.

The operator decided these points:

- For now, people sign in with a passkey alone. Passwords, codes by email, and GitHub accounts don't work.
- `afakt admin passkey create` sets it up. It creates the operator's account, with every right, if there's none. It can run again for each further device.
- Commands use the noun `passkey`, with the verbs `create` and `delete`.
- afakt is an OAuth server and not an OpenID Connect provider.
- Its first use is the device code. Mobile and native clients come later, with an authorization code and Proof Key for Code Exchange (PKCE).

**Everything else in these pages is a proposal.** afakt hasn't built any of it.

## The smallest version

The first version is for a server at a real HTTPS name, with one operator. It has the three commands for passkeys, the sign-in page, and the session. After that, the operator can use the web UI from any computer or phone:

```console
$ ssh server.example.com
$ afakt admin passkey create
Open this address within 10 minutes:

  https://afakt.example.com/enroll#k7Qv0mXw2ZrT9bLs4NdYpA

Waiting for a passkey. Ctrl+C cancels it.

A browser made a passkey: Firefox on macOS, from 100.64.0.7
Does its page show the number 4719? [y/N] y

Created passkey_01mb3z0c5vexr8j2n6q4t7w9ya for the operator.
```

The [device code](oauth.md#approval-from-another-device) for the `afakt` command is the second step, and [each later step](steps.md#order) adds one thing.

## Pages

| Page | Covers |
| --- | --- |
| [Enrolling a passkey](enrolling.md) | Accounts, the path from the command to the stored passkey, names of the server, lost devices, and backups |
| [Sessions and approvals](sessions.md) | Signing in, the session of the web UI, what replaces today's design, and approvals |
| [The OAuth server](oauth.md) | Endpoints, clients, grants, tokens, the commands, life without OpenID Connect, and libraries |
| [Security](security.md) | Who never gets in, threats with their answers, and what the first version doesn't protect against |
| [Tests and trials](trials.md) | What a trial found out about virtual passkeys and two OAuth libraries, and the tests that follow from it |
| [Order of work](steps.md) | Where the code goes, the steps, work left out, and pages that change after approval |

## Proposals from the security review

The operator has read these and hasn't ruled on them. This RFC checked each one:

| Proposal | Here |
| --- | --- |
| `list` beside `create` and `delete` | Yes. Nobody can delete the right passkey without a list |
| A code that works once, for a short time, and a server that keeps only its hash | Yes, and stricter. The hash is only in memory, and the [terminal has to confirm](enrolling.md#the-number) the result |
| The command needs the server's Unix socket | Yes, the one for administration, which only the server's own account can open |
| Each enrollment and each deletion is in the audit log | Yes, in the same transaction |
| The server needs its lasting HTTPS name before the first enrollment | Yes. The command refuses to run without one |
| Metadata at `/.well-known/oauth-authorization-server` | Yes, as [RFC 8414](https://www.rfc-editor.org/rfc/rfc8414.html) has it |
| PKCE with a loopback address where a browser is on the same machine, and the device code elsewhere | Yes, as the step right after the device code. See the first question |

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | You named the device code first. May the sign-in through a [browser on the same computer](oauth.md#a-browser-on-the-same-computer) follow right after it, and then be the default there? | Yes. Somebody can trick a person into approving a stranger's device code. With a browser on the same computer, that trick fails. SSH and machines without a browser still get the device code |
| 2 | May [your own computer](enrolling.md#names-of-the-server) wait? Until its step, the web UI at `afakt.localhost` shows only the server's health and version | Yes. The standard allows a page without HTTPS at `localhost`, and doesn't mention names below it. A trial in Safari is still missing |
| 3 | Before a new passkey counts, should you compare a [number from the page](enrolling.md#the-number) in the terminal? It's one more step in your command | Yes. Browsers keep the address with the code in their history, also when the page removes it at once. With the number, a stranger who finds the code can't enroll anything |
| 4 | How often do you want to sign in again? | The web UI after 12 hours without use, and after 7 days at the latest. The `afakt` command after 30 days without use, and after 90 days at the latest |
| 5 | May the API for programs have [an address of its own](oauth.md#two-addresses), such as a second name or port? | Yes. The web UI's address refuses every API request that doesn't come from its own page, and one address for both would weaken that rule. It costs one more port in the ingress, or a second name with a certificate. You still only type the web UI's address |
