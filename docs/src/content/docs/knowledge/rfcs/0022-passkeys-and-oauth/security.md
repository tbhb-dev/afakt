---
type: RFC Page
title: Security of the sign-in
description: Who never gets in with a person's sign-in, the threats with an answer to each, and what the first version doesn't protect against.
x-afakt-id: 01mb3yy59be7ksm6tyz7sprh7g
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui, server]
sidebar: {label: Security, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

afakt's threat model [relies on](../../engineering/security/assumptions/trusted-computers.md) the operator, their computer, and the account that the server runs as. Workloads count as hostile, and so does any page on the internet.

## Who never gets in this way

| Who | How the server knows them | What keeps them out here |
| --- | --- | --- |
| A worker | The certificate of its connection | Its API doesn't take tokens, and the routes for people don't take its certificate |
| A workload, and an agent in it | The supervisor's connection, and the server's own records | The same. The server never takes a request over that connection for a person's |
| A program that runs without a person | Not yet | It gets a grant of its own when there's a need |

**A person's token never gets to a guest:**

- afakt never copies the command's tokens into a workload, as a file, a variable, or an argument.
- The proxy [removes `Authorization`](../../engineering/architecture/agents/identity.md#attribution-of-a-request) from what a guest sends to afakt.
- The [internal names](../../engineering/architecture/workloads/network-egress.md#internal-names) for guests have none of the endpoints for signing in.

**Nobody signs in from a workload,** because a person's sign-ins [stay out of it](../../../../../requirements/no-credentials.yaml):

- **The command refuses.** `afakt auth login` stops when it finds [`/.afakt`](../../engineering/architecture/workloads/container-filesystem.md), the read-only folder that afakt mounts in each container of a workload. That prevents a mistake, and doesn't stop a hostile program.
- **The network refuses.** A workload can't connect to [the server's own addresses](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list). Whoever creates the workload can open one with `--allow-private`, but only a private IPv4 address that isn't the host's own. A workload could use an ingress gateway with a public address, so the gateway [doesn't offer the web UI there](../../engineering/architecture/web-ui/bff.md#workloads).

**What's left is a workload for which a person opened that address.** A hostile program in it can start a device code of its own and hope for a yes. The page then [shows which computer asks](oauth.md#approval-from-another-device), and the person says no.

## Threats

| Threat | Answer | What's left |
| --- | --- | --- |
| Somebody talks the operator into approving a stranger's device code | [Typing the code](oauth.md#approval-from-another-device), the asking computer on the page, 5 minutes, and a passkey. The stranger also has to be in the private network, or in a workload for which a person opened the address | The operator can still say yes. The web UI lists the sign-in, and one click ends it |
| Somebody finds an enrollment code in a browser's history or in old output of a terminal | It works once, for 10 minutes, and [only with a yes in the terminal](enrolling.md#the-number) | They can use up the code, and the operator runs the command again |
| Somebody steals an access token | It ends after an hour, and can't approve anything or add a passkey | That hour, with everything else that the person may do in the API |
| Somebody steals a refresh token | Each one works once. When the thief and the command have both used it, the sign-in ends | The time until the command's next renewal. Tokens don't belong to a device yet |
| Somebody steals the database or a backup | It has public keys, hashes, and signatures | Names and times of sign-ins |
| A page from a workload, opened through a forwarded port, uses the session | It's at another name, and the cookie of a real HTTPS name doesn't go there. The server also [refuses its requests](../../engineering/architecture/web-ui/bff.md#checks-of-each-request) | Nothing known |
| A page like that requests a passkey | The browser refuses a name that isn't the page's own. On another port of the same name, the server refuses the address in the answer | Nothing known |
| A page on the internet sends a request | `Host`, `Origin`, `Sec-Fetch-Site`, and the key of the session | Nothing known |
| A hostile workload connects to the web UI, where a person allowed it | Without a session, it gets the health, the version, and the sign-in page. The person says no to a device code from there, because nobody signs in from a workload | It can start sign-ins and device codes until it meets the limit, and hope for a yes |
| Somebody guesses a code or a token | 128 bits or more. The short device code needs a session, and five wrong ones make it wait | Nothing known |
| Somebody floods the sign-in | A limit for each address and one for all open challenges. Existing sessions don't count against either | Nobody new can sign in during that time |

## Limits of the first version

- **A program that runs as the server's account.** It can run `afakt admin passkey create` with a passkey of its own, and answer the question in the terminal. On your own computer, that includes any agent that you start outside a workload, and it could then approve its own requests. A server with an account of its own doesn't have this gap.
- **A script inside the web UI's own page.** It can do what the session can do while the page is open. The policy for scripts protects against that. An approval would still need a finger on the device, but the script could show something else than what it requests.
- **A hostile program on the computer with the browser or the command.** It can wait for a sign-in and use it.
- **Somebody with the operator's 1Password.** A passkey there is as safe as that account.
- **Somebody who controls the name of the server,** with its certificate. They can show a page that the browser takes for the real one.

**Each new passkey has an audit record, and the web UI shows the list.** The operator can see one that they didn't make, but afakt doesn't raise an alarm yet.

## Network addresses

The server [doesn't trust headers](../../engineering/architecture/web-ui/bff.md#settings) such as `X-Forwarded-For`, because any program can send them. Behind an ingress gateway, it only sees the address of the gateway. The pages and the terminal then leave the address out, and the number and the code have to be enough. One limit then also counts for everybody behind that gateway.

## Audit records

| Action | When |
| --- | --- |
| `users.create` | With the first passkey |
| `passkeys.create`, `passkeys.delete` | On each enrollment and deletion, with the label and the network address |
| `sessions.create`, `sessions.delete` | As in the [present list](../../engineering/architecture/audit/actions.md#sign-ins), with the passkey |
| `tokens.create`, `tokens.delete` | At the start and the end of a command's sign-in, with the computer. A renewal has no record |

A refused sign-in is a [refusal](../../engineering/architecture/audit/actions.md#refusals), and repeated ones count together. No record has a code, a token, a cookie, or a key.
