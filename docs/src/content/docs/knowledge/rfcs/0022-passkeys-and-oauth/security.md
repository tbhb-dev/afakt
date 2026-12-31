---
type: RFC Page
title: Security of the sign-in
description: Who never gets in with a person's sign-in, what can go wrong with its limits, and the risks that stay for the operator to accept.
x-afakt-id: 01mb3yy59be7ksm6tyz7sprh7g
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui, server]
sidebar: {label: Security, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

afakt's threat model [relies on](../../engineering/security/assumptions/trusted-computers.md) the operator, their computer, and the account that the server runs as. Workloads count as hostile, and so does any page on the internet. The tables behind this page are in the [threat model](threat-model.md).

## Who never gets in this way

| Who | How the server knows them | What keeps them out here |
| --- | --- | --- |
| A worker | The certificate of its connection | Its API doesn't take a person's token, and the routes for people don't take its certificate |
| A workload, and an agent in it | Its [token](../0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token) and the server's own records. On `main` today, the supervisor's connection takes the place of the token | The same. The server never takes such a request for a person's |
| A program that runs without a person | Not yet | It gets a grant of its own when there's a need |

**A person's token never gets to a guest:**

- afakt never copies the command's tokens into a workload, as a file, a variable, or an argument.
- The proxy [removes `Authorization`](../../engineering/architecture/agents/identity.md#attribution-of-a-request) from what a guest sends to afakt.
- The [internal names](../../engineering/architecture/workloads/network-egress.md#internal-names) for guests have none of the endpoints for signing in.

**Nobody signs in from a workload,** because a person's sign-ins [stay out of it](../../../../../requirements/no-credentials.yaml):

- **The command refuses.** `afakt auth login` stops when it finds [`/.afakt`](../../engineering/architecture/workloads/container-filesystem.md), the read-only folder that afakt mounts in each container of a workload. That prevents a mistake, and doesn't stop a hostile program.
- **The network refuses.** A workload can't connect to [the server's own addresses](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list). Whoever creates the workload can open one with `--allow-private`, but only a private IPv4 address that isn't the host's own. A workload could use an ingress gateway with a public address, so the gateway [doesn't offer the web UI there](../../engineering/architecture/web-ui/bff.md#workloads).

**What's left is a workload for which a person opened that address.** A hostile program in it can start a device code of its own and hope for a yes. Even then, it needs the [number from the page](oauth.md#approval-from-another-device).

## Threats and their limits

| Threat | What limits it | What stays |
| --- | --- | --- |
| Somebody talks the operator into approving a stranger's device code | [The number that has to come back](oauth.md#approval-from-another-device), typing the code, 5 minutes, and a passkey. The stranger also has to be in the private network, or in a workload for which a person opened the address | A stranger who's chatting with the operator can ask for the number too. The web UI lists the sign-in, and one click ends it |
| A page starts a sign-in for a command and gets its code, such as a page from a forwarded port | [Only a person or a program](oauth.md#a-browser-on-the-same-computer) can open that page, and never another page | A link in a chat or a terminal. The person still has to say yes |
| Somebody finds an enrollment code in a browser's history or in old output of a terminal | It works once, for 10 minutes, and [only with the number typed in the terminal](enrolling.md#the-number) | They can use up the code, and the operator runs the command again |
| Somebody steals an access token | It ends after an hour. It can't approve anything, add a passkey, or change a limit | That hour, with everything else that the person may do in the API |
| Somebody steals a refresh token | Each one works once. When the thief and the command have both used it, the sign-in ends. [The API refuses it](oauth.md#checking-a-request) | The time until the command's next renewal. Tokens don't belong to a device yet |
| Somebody steals a session, with both halves | Each approval needs a passkey, and so does a change of a limit | Everything else in the web UI, until the session ends |
| Somebody steals the database or a backup | It has public keys, hashes, and signatures | Names and times of sign-ins |
| An old backup comes back | [The commands after a restore](enrolling.md#after-a-restore) | Deleted passkeys and ended sign-ins work again until then |
| A page from a workload, opened through a forwarded port, uses the session | Another name, the key, and the [checks of each request](../../engineering/architecture/web-ui/bff.md#checks-of-each-request) | If the forwarded port is at the web UI's own name, its program gets the cookie. It's useless without the key |
| A page like that requests a passkey | The browser refuses a name that isn't the page's own. From another port or from a name below, the answer has the wrong address, and the server refuses it | The page gets the passkey's ID and the user's random value |
| A page on the internet sends a request | `Host`, `Origin`, `Sec-Fetch-Site`, and the key of the session | A link can open the web UI in a tab, with the session. That page can't read it or click in it |
| A program sends made-up headers through the proxy | The server [believes none of them](addresses.md#headers-behind-a-proxy) | A program with a stolen session passes, because it can send each of these |
| A hostile workload connects to the web UI, where a person allowed it | Without a session, it gets the sign-in page, the health, and the version. It can't get the number of a device code | It can start sign-ins and device codes, and push out those of others |
| Somebody guesses a code or a token | 128 bits or more. The short device code needs a session, and five wrong ones make it wait | With a stolen session, a right guess shows a computer's name. It doesn't give a token |
| Somebody sends requests without end | [The server doesn't store open challenges](sessions.md#signing-in), so there's no limit that locks the operator out | New device codes may not last long enough. Existing sessions and tokens go on |
| The wrong kind of token gets to an API | Each API [takes its own kinds](threat-model.md#credentials-that-somebody-could-mix-up), and tells them apart before it looks one up | A mistake in that code. A test sends each kind to each API |
| A hole in one of the two libraries | afakt's own checks, a daily scan, and updates within days | Whoever finds the hole first |

### The rows without a known gap

An earlier version of this page said in four rows that it knew of nothing left. Trials on [neighbors of the name](trials.md#neighbors-of-the-name) and [made-up headers](trials.md#made-up-headers) tried to break each one:

| Row | Tried | Result |
| --- | --- | --- |
| A forwarded page uses the session | `fetch`, a form, a frame, a window with its handle, planted cookies, and links | None got an answer with data. But the page could start a **sign-in for a command** with its own port as the callback. That was a gap, and the design now closes it |
| It requests a passkey | The web UI's name and its parent domain, from seven other addresses | The browser refused neighbors. It signed for another port and for names below, and the library refused these answers |
| A page on the internet sends a request | The same, from another site | Refused. A top-level link opens the page with the cookie, as it should |
| Somebody guesses | Arithmetic. Also other kinds of tokens in the place of an access token | A right guess would take longer than the codes last. But the library **took a refresh token for an access token,** and afakt has to check that itself |

## A passkey app that doesn't ask

**Some passkey apps sign without asking for a fingerprint or a code, and say that they did.** According to a [list of known issues](https://passkeys.dev/docs/reference/known-issues/) from November 2026, that's so for the browser extensions of 1Password and others when they run alone. 1Password's desktop and mobile apps ask. The extension can hand the request to the desktop app, and 1Password [has said](https://1password.com/blog/user-verification-passkeys) that the extension alone still lacks a good way.

**With such an app, an approval only proves a click** while the app is open. A program that controls the browser can click too, such as an agent that the operator lets use it. The server can't see the difference, because the app says the same in both cases, and the answer doesn't prove which app gave it.

- **Use the desktop app together with the extension, or a passkey on a phone or in the computer's own store.** `afakt admin passkey create` and the manual say so.
- **Never let an agent use a browser profile that's signed in to the web UI.**
- **Before the first release, a person tries it** with each app that they use: does it ask each time?

## Risks for the operator to accept

These stay after the changes to the design. The proposal is to accept them, and the operator decides on each one:

1. **An approval is only as strong as the passkey app,** because some apps sign after a click. Whoever sits at the open computer can then approve, and an agent that controls the browser can too.
2. **An agent outside a workload is the operator.** With the `afakt` command and its token, it can do everything that the API allows. It can't approve anything with those.
3. **An agent that runs as the server's own account can enroll its own passkey,** and then approve its own requests. On your own computer, that's any agent outside a workload. A server with an account of its own doesn't have this gap.
4. **The operator can approve something that they didn't understand.** The page shows facts from the server, and nobody can make sure that a person reads them.
5. **A hole in the server or its libraries** can open everything, until there's an update.
6. **A stolen session or token works** until it ends or somebody ends it. That's up to 7 days for a session. For a token on a computer that nobody uses anymore, it's up to 90 days.
7. **Whoever has the operator's 1Password account has their passkey,** and whoever controls the server's name with its certificate can show a page that the browser takes for the real one.
8. **A script inside the web UI's own page can do what the session can.** The policy for scripts protects against that. It could also show something else than what it requests, right before the operator approves.
9. **A hostile program on a computer of the operator** can wait for a sign-in and use it.

**Each new passkey has an audit record, and the web UI shows the list.** The operator can see one that they didn't make, but afakt doesn't raise an alarm yet.

## Network addresses

The server [doesn't trust headers](addresses.md#headers-behind-a-proxy) such as `X-Forwarded-For`, because any program can send them. Behind a proxy, it only sees the proxy's address. The pages and the terminal then leave the address out, and the numbers have to be enough. A [later step](steps.md#later) can show the address that a proxy adds, but the server never decides anything by it.

## Audit records

| Action | When | Holds |
| --- | --- | --- |
| `users.create` | With the first passkey | User |
| `passkeys.create`, `passkeys.delete` | On each enrollment and deletion | Passkey, its label, browser, and address |
| `sessions.create`, `sessions.delete` | As in the [present list](../../engineering/architecture/audit/actions.md#sign-ins) | Session, passkey, browser, address, and why it ended |
| `tokens.create`, `tokens.delete` | At the start and the end of a command's sign-in. A renewal has no record | Sign-in, computer, passkey, and the session that approved it. A used token that came back is a reason of its own |
| The action that somebody approved | With each approval | The [statement](sessions.md#the-statement-on-the-page), passkey, and session |

- **These answer who signed in, from where, and with which passkey, and who approved what.** The place is the address of the connection. If that's a proxy, the record says so.
- **A refused sign-in is a [refusal](../../engineering/architecture/audit/actions.md#refusals),** and repeated ones count together. A counter that went backward has a reason of its own.
- **No log, trace, or record has a code, a token, a cookie, or a key.** The types for these in Go print only their kind and never their value, also in an error. Logs and traces have the route's pattern instead of the address, and no headers or bodies. A test goes through each sign-in with marked values. It then searches for them in everything that the server and the command wrote.
