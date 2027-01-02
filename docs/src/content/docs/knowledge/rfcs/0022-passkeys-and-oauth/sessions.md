---
type: RFC Page
title: Sessions and approvals
description: How a person signs in to the web UI, what a session is and how long it lasts, what changes in today's design, and how approvals fit.
x-afakt-id: 01mb3yy4eyf4zvqrjm86ge5zn2
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui]
sidebar: {label: Sessions, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sessions and approvals

## Signing in

The sign-in page has one button. The person picks one of the passkeys that the browser offers for this name, and the server checks the answer.

**A challenge works once, for five minutes, and only in the browser that requested it.** The server doesn't store open ones:

- It puts the challenge and its time into a cookie, and signs both. That key is only in memory, and the server makes a new one at each start.
- After a right answer, the server remembers the challenge until its five minutes are over. Nobody can use the answer twice.
- **Strangers can request challenges without end,** and the server's memory doesn't grow. It doesn't need a limit that could also keep the operator out. An earlier form had one for each address, and behind a [proxy](addresses.md#behind-a-private-networks-proxy) all requests have the same address.
- **A wrong answer only leaves a record.** There's no password to guess, so a wait would only help somebody who wants to lock the operator out.

A challenge doesn't say who has an account or which passkeys exist.

## The session

A session is a row in the table `sessions`. The browser has two random values of 256 bits, and the row has the hash of each:

| Half | Kept by | Used for |
| --- | --- | --- |
| The cookie `__Host-afakt-session`, with `Secure`, `HttpOnly`, and `SameSite=Lax` | The browser, hidden from scripts | Finding the session |
| A key, sent as a header | The storage of the page | Proof that the request comes from the web UI's own page |

[Today's design](../../engineering/architecture/web-ui/auth.md#the-halves-of-a-session) has the same two halves for a server on your own computer. At a real HTTPS name, the cookie with its prefix `__Host-` would be enough for that. The key has a second job there. Each request that changes something needs [a proof that belongs to the session](../../../../../rules/engineering/web-bff.yaml#web-bff-005), and the key serves as one. Both kinds of server then have the same form of session.

**No OAuth token ever gets to the page.** An earlier trial compared a session in the server with tokens in the page. An injected script could read the tokens, and not the cookie.

| [Limit](limits.md) | Value |
| --- | --- |
| Without use | 12 hours. Requests that the page sends by itself don't count |
| In total | 7 days |

- **Sessions are in the database,** so they outlast an update of the server. A copy of that table has only hashes, and nobody can sign in with those.
- **Each request looks up its row.** When somebody ends a session, the next request fails.
- **A long connection ends with its session,** such as one for events or for an agent's terminal. The server closes it at once, also at the end of the session's time. The REST API does the same with a command's sign-in.
- **Signing out deletes the row.** The header [`Clear-Site-Data`](https://www.w3.org/TR/clear-site-data/) clears the page's cache and storage. It leaves out cookies, because the browser would also delete those of neighbors. Other tabs then get a refusal with their next request, and show the sign-in page.
- **Both halves are new at each sign-in.** A cookie that another page had planted before never becomes a session.
- **A session belongs to the address that it began at.** After [a change of name](enrolling.md#names-of-the-server), the server deletes it.
- **The web UI lists the open sessions and passkeys,** with the browser and the last use, and can end a session. Enrolling and deleting passkeys stay on the server's machine.

## Changes to today's design

The page on [signing in](../../engineering/architecture/web-ui/auth.md) is a draft, and nobody has built its sign-in.

| Part of that page | Fate |
| --- | --- |
| Who can open the web UI without a sign-in | **Stays** for a server without an HTTPS name, which has no sign-in |
| Each way in finds out by itself who's calling | **Stays.** A session and a token both lead to the kind `person` with the user's ID |
| `afakt web open` signs the browser in | **Dropped.** It would be a second way to sign in. Its code and its private file go too |
| The halves of a session | **Stays,** now in the database |
| Sessions only in memory | **Replaced by** the table. The old reason was a program that takes over the port of a stopped server. At a real HTTPS name, that program has no certificate |
| A second name for an old page | **Later,** with the step for [your own computer](enrolling.md#your-own-computer) |
| A sign-in with GitHub | **Replaced by** passkeys. The table of users doesn't have GitHub accounts |
| `afakt auth login` with a code | **Stays,** as the [device code](oauth.md#approval-from-another-device) |
| A passkey for each approval | **Stays,** see the next section |

### From a web UI without a sign-in

Today, the web UI is an empty frame: a header with the name `afakt`, and a navigation without entries. Its address answers no request to the API. The design has routes for the server's health and version there, and nobody has built them.

An update brings the sign-in, and there's no switch for the old way.

- **With an HTTPS address in `web_origin`,** the server shows the sign-in page from its first start with the new version. The operator runs `afakt admin passkey create` once.
- **The first step shows a signed-in person their sessions and passkeys,** with a button to sign out. Whoever isn't signed in sees the sign-in page.
- **The server's health and version come with [their own screen](../../../../../requirements/server/web-server-state.yaml).** In its design, anybody can read these two without a session. Everything else needs one, and that includes every screen with a module's data.
- **With another address,** nothing changes before the step for your own computer.
- **The closed [list of routes](../../engineering/architecture/web-ui/bff.md#routes) stays.** It gets a column that says which routes need a session. The server refuses each route that isn't in the list, also with a session.
- **The limit to private addresses stays,** because health and version are still open to anybody who can connect.

## Approvals

A session shows that somebody signed in, perhaps hours ago. [Each approval needs a passkey](../../../../../rules/engineering/web-bff.yaml#web-bff-006), so that a person has to act now. How much that proves [depends on the passkey's app](security.md#a-passkey-app-that-doesnt-ask). Their design comes later. Every kind of approval in it can use the same check, and this RFC describes that check so that nobody has to invent it twice:

1. For one action, the page requests a challenge. The server stores it with its kind, the action, the object and its revision, and the session.
2. A person answers with the passkey, as they do when they sign in.
3. The server uses up the challenge, whatever the answer is. If the answer is right, the same transaction records the approval.

**An answer is only good for the one action that the server stored,** for two minutes. The passkey signs the challenge and the web UI's address, and not the action. For the library, one right answer is as good as another. In a [trial](trials.md#one-answer-for-two-requests), it accepted the answer for one action with a second one. It also took the answer to a sign-in for an approval. Only the server's own record ties them together, so that check has a test of its own. If the object has changed since, the person has to look at it again. Commands can't approve anything with their tokens, and neither does a new session count as an approval.

### The statement on the page

An agent may have written the text that somebody approves, or read something hostile before. These rules hold for each kind of approval:

- **The server writes the statement** from its own record. It has the action with its object and effect, and who requested it.
- **An agent's text is a quote.** It appears apart from that, with the agent's name, and never takes the place of a fact.
- **The server's statement stays in the audit record** with the passkey and the session, so it's clear later what the person saw. The agent's text [stays out of it](../../../../../requirements/audit-no-content.yaml).

The device code is the first user of this part: [approving a command's sign-in](oauth.md#approval-from-another-device) needs the passkey, too.
