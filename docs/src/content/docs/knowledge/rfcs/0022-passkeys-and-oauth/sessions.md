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

**A challenge works once, for five minutes, and only in the browser that requested it.** The server keeps open challenges in memory, with a limit on their number. A stranger can request one too, but it doesn't say who has an account or which passkeys exist.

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
- **Signing out deletes the row,** and the page clears what it had loaded.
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

A session shows that somebody signed in, perhaps hours ago. [Each approval needs a passkey](../../../../../rules/engineering/web-bff.yaml#web-bff-006), because that proves a person is there now. Their design comes later. Every kind of approval in it can use the same check, and this RFC describes that check so that nobody has to invent it twice:

1. For one action, the page requests a challenge. The server stores it with the action, the object and its revision, and the session.
2. A person answers with the passkey, as they do when they sign in.
3. If the answer is right and belongs to this challenge, the server records the approval. The same transaction uses up the challenge.

**An answer is only good for the one action that the server stored,** for two minutes. If the object has changed since, the person has to look at it again. Commands can't approve anything with their tokens, and neither does a new session count as an approval.

The device code is the first user of this part: [approving a command's sign-in](oauth.md#approval-from-another-device) needs the passkey, too.
