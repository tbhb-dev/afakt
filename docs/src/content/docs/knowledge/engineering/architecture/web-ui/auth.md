---
type: Architecture
title: Signing in to the web UI
description: What anyone can do without a sign-in, how a person signs in later on this computer and on a second one, and how the command line gets the same.
x-afakt-id: 01mayjwc28fbzr8r5pkvr8k6w8
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:07:38Z"
tags: [afakt, web-ui, security, architecture]
sidebar: {label: Sign-in, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signing in to the web UI

The first version has no sign-in. The rest of this page is the step after it, and nothing of that gets built before the first screens have had their [review](index.md#first-version).

## Without a sign-in

| Who can open the web UI | On a person's computer | On a host |
| --- | --- | --- |
| The person | Yes | Yes, from the private network |
| Another account on the same computer | Yes | Yes. Agents run under such accounts too |
| Another device in the private network | No | Yes |
| A workload | No | No |
| Anyone on the internet | No | No, if the ingress gateway takes this name only from the private network |

**That's acceptable only because the web UI shows so little and changes nothing.** The [backend's list of routes](bff.md#routes) is the limit. Anything that's worth protecting stays on the Unix socket, where the server sees which user is asking.

## Who is calling

The server needs one answer to the question of who sent a request, whether it's a person, a command, or an agent. **Each way in finds that out by itself, and the request never says it.** Behind the way in, the code sees a small value from the domain with two parts:

- **A kind,** such as a person or a workload.
- **An ID,** which says which one.

It knows nothing about cookies, sockets, or launches. Then each route says which callers it takes, and refuses everyone else. **A route that says nothing refuses browsers.** A browser session never counts as the user of the Unix socket, even if it's the same person.

This page is about people. How an agent or a workload proves who it is belongs to the design of agents.

## Sign-in on the same computer

**`afakt web open` opens the browser, signed in.** There's no password and nothing to set up, because the server already knows the person: its Unix socket shows which user runs the command.

1. The command asks the server for a code, over the Unix socket.
2. The server makes a code with at least 128 random bits. It works once, for one minute. The server keeps only its hash.
3. The command writes a small private file that sends the browser to the web UI, with the code in the part after `#`. Browsers don't send that part to servers. A program's arguments would be visible to other accounts. The command deletes the file once the code has been used or has expired.
4. The page removes the code from its address before it does anything else, and exchanges it for a session. That request goes through the [same three checks](bff.md#checks-of-each-request) as every other one.
5. The server answers with the [two halves](#two-halves-of-a-session) of the session, and writes `sessions.create` to the audit log.

**A session ends** when the person signs out, after 12 hours without use, or when the server stops. Requests that a page sends by itself don't count as use. After that, the person runs the command again.

**Sessions are only in the server's memory. That's a rule, not a shortcut.** If the server is gone and another program gets its port, that program can collect whatever browsers still send. All of it is worthless, because the sessions went away with the server.

### Two halves of a session

A cookie alone isn't enough here. [Browsers share cookies between all ports](../../../../../../constraints/cookies-shared-by-ports.yaml) of a name. A page from a workload, opened through a port forward, can send the browser to the web UI's name on its own port, and then gets the cookie. In a test, `SameSite=Strict` only delayed that by one step.

So each request to the API needs both:

| Half | Where it is | Who can't get at it |
| --- | --- | --- |
| A cookie with `HttpOnly`, `Secure`, and `SameSite=Lax`, for this host only | The browser | Scripts in the page |
| A key, sent as a header | The browser's storage, which belongs to the name and the port | A page on any other port |

- **Both belong to one record in the server,** and it compares them there. The key also protects against requests from other sites, so there's no other token for that.
- **A request with two cookies of the same name fails.** A page on another port can set one of its own.
- **The key never goes into an address.** On a long connection such as a WebSocket, it's the first message, and the server does nothing before that.
- **The halves don't stop a script inside the web UI's own page.** The browser would add the cookie for it. What helps there is the content security policy, and that a session may do so little.
- **Without HTTPS, the cookie can't have the prefix `__Host-`,** because WebKit refuses it. With HTTPS it gets the prefix.

### A fixed name and an old page

A browser can keep a service worker, a script that answers in place of the server. If another program ever had the web UI's port, its service worker could still answer later, and take the code. In tests with three browsers, it did.

**So a person signs in only at an address that nobody else could have had:**

- **launchd holds port 80** on both loopback addresses, also while the server is down. Signing in works only if the server got both from launchd, and there's no other port to fall back on.
- **`http://afakt.localhost` only leads on to a second name,** such as `k3f9.afakt.localhost`. afakt picks it when launchd starts to hold the port, and again after each time that it let go. The person still types the first one (not tried yet).
- **`afakt web open` goes to the second name directly.** It refuses if port 80 belongs to the server of another account.

## With a second computer

A session that comes over a network needs more:

- **HTTPS on a real name.** Nobody else can answer under it, so the second name isn't necessary, and the cookie gets the prefix `__Host-`.
- **A sign-in with GitHub,** because there's no Unix socket to vouch for the person. The server keeps GitHub's user ID and login in a `users` table, and nothing more. It has a list of who may sign in. No token from GitHub ever reaches the browser.
- **Sessions in the database,** so that they outlast an update of the server. This needs another security review first, because the rule about memory above ends with it.

**No table gets a column for a person before this step.** A column without a sign-in behind it could only hold a guess.

## The command line on another computer

`afakt auth login` shows a short code and opens the web UI. The person is already signed in there, compares the code, and confirms it. The command then gets a token of its own, which the person can see and end in the web UI.

It's the same idea as `afakt web open`, only the other way around: **someone whom the server knows vouches for a new way in, once, for a short time.**

## Approvals

A session shows that somebody signed in once. It doesn't show that a person is there now, and an agent that runs as the same user could run `afakt web open` too. **So each approval needs a passkey,** which asks for a fingerprint or a password every time. The web UI has no approvals until that works.

The server has to check the full address in the passkey's answer, with its port. Whether a passkey for `afakt.localhost` works under the second name needs a test before anyone builds this.
