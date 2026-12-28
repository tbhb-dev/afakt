---
type: Architecture
title: The web UI's backend
description: The part of afakt-server that sends the web UI to the browser, checks each request, and answers a short list of open routes.
x-afakt-id: 01mayjwb40ecnrb57jvr9dawv8
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:07:38Z"
tags: [afakt, web-ui, architecture]
sidebar: {label: Backend, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The web UI's backend

A browser needs things that a command doesn't: the page's files, security headers, and later a session with a cookie. The part that gives it those is called a backend for frontend, or BFF. This page describes the plan for afakt's.

## Where it lives

**The BFF is a part of `afakt-server` of its own,** with its own listener and its own Go package.

| | A part of `afakt-server` (chosen) | A program of its own | The API itself |
| --- | --- | --- | --- |
| For it | Everything about browsers is in one place. There's one program to install, sign, and update | A mistake in it stays in its own process. It could use the API's Unix socket as it is | The least code |
| Against it | One more listener, and one more package | One more program to install, watch, and update together with the server. For the API, everyone in the browser would be the same user | Cookies and browser rules get mixed into code for commands and agents |

**The BFF has the session, and the API has the data.** If a screen needs data from several resources at once, the API gets a route for that. The BFF never puts answers together by itself. That way, a command can always do what a screen does.

## Routes

The web listener has **a router of its own, with a closed list.** It never passes a request on to the API's router. A mistake in the list can then only lead to a missing route, and not to an open API.

| Path | Answer |
| --- | --- |
| `GET /assets/…` | A file of the page. Its name has a hash, so browsers keep it for a year |
| `GET /api/v1/health` | Which of the server's checks pass |
| `GET /api/v1/version` | The server's version (new) |
| `GET /api/v1/llm-profiles` | The list of LLM profiles |
| Any other path below `/api/` or `/assets/` | `404` |
| `GET` of any other path | The page. The app decides what the address means, and shows "not found" by itself |
| Any other method | `405` |

- **Both listeners use the same handler for a route.** So a command and the browser get the same answer, and nobody writes it twice.
- **The web listener reuses the answer of the health route for one second.** Each request would otherwise run every check again, the database included, and anyone who can open the web UI can ask as often as they like.
- **A route is closed unless this table names it.** A new open route needs its own look by a security review, because launches, workloads, and secrets say much more than this list.
- **The list of LLM profiles has the ID and the name of each secret,** and never its value or its account. Requests about secrets themselves stay on the Unix socket, and so does every use of a profile.

## Checks of each request

**These protect against other pages in the same browser.** They don't protect against a program, because it can write any header. Only the private network and the computer's own address keep programs out.

| Check | Refuses |
| --- | --- |
| `Host` is exactly the server's one address | A page that points its own name at the server's address (DNS rebinding) |
| `Origin` is that address too, if the request has one | Requests that another site's page sends |
| Below `/api/`, `Sec-Fetch-Site` is `same-origin`. A request without it fails too | Requests from every other page, including one on another port of the same computer |

A refused request gets `403` and one sentence. The server never sends a header that lets another site read an answer (CORS).

**Each answer has these headers:**

| Header | Value |
| --- | --- |
| `Content-Security-Policy` | `default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'` |
| `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy` | `same-origin` |
| `Referrer-Policy` | `no-referrer` |
| `X-Content-Type-Options` | `nosniff` |
| `Cache-Control` | `no-store` for `/api/`, `no-cache` for the page, a year for files with a hash |

All scripts and styles are files from the server itself, so the policy needs neither a hash nor `unsafe-inline`.

**A workload can't reach the web listener.** The [supervisor](../workloads/network-egress.md) refuses loopback, the tailnet's range, and private addresses. `--allow-private` opens a private address of another computer only.

## Settings

| Setting in `[server]` | What it says | Without it |
| --- | --- | --- |
| `web_origin` | The full address that people open, such as `https://afakt.example.com` or `http://afakt.localhost:8082` | There's no web UI |
| `web_addresses` | The IP addresses to listen on. The server opens all of them or doesn't start | `127.0.0.1` and `::1` |
| `web_port` | The port to listen on | 8082 |

- **`web_origin` is one setting because it can't be put together from the others.** Behind an ingress gateway, the server gets plain HTTP on some port, while the browser says `https://` and no port in its `Origin`.
- **The server doesn't trust `X-Forwarded-*`.** It doesn't need them, and any program could send them.
- **Both loopback addresses count.** Browsers try `::1` as well for a name below `localhost`. If the server had only one of them, another program could take the other.
- **`unauthenticated_binds` covers these addresses too.** A listener without a sign-in only opens on an address that this setting allows. On a host, that's the server's own address on the ingress gateway's network.
- **On a host, the setting comes after the release.** The server doesn't start with a setting that it doesn't know. That also happens after going back to an older version, so the setting has to go first in that case.

## The page's files

**The Bazel build puts the page into the program.** Vite's output becomes one archive, and Go embeds it. Then a server and its page always have the same version, and one signature covers both.

A build with plain `go build`, such as the one that an editor or a lint check runs, has no archive. It embeds a page with one sentence instead, so nobody needs Node to work on the server.

## The Go side

| Package | What changes |
| --- | --- |
| `internal/adapter/inbound/web` (new) | The listener's router, the checks, the headers, and the files |
| `internal/adapter/inbound/httpapi` | Gives out a handler for each open route, without the check of the socket's user around it |
| `internal/config` | Reads and checks the three settings |
| `internal/bootstrap/server` | Makes the web listener's parts and passes them on. It decides nothing |

**The new package never imports the API's.** The wiring passes it handlers, as it does for webhooks today. The [layers test](../../../../../../rules/engineering/go/boundaries.yaml) gets a row for the package from its first commit, and no exception.

**These tests come with it:**

- One goes through every route of the server, and expects a refusal from the web listener for each one that the table above doesn't name. A new API route is part of it without anyone thinking of it.
- One sends wrong values of `Host`, `Origin`, and `Sec-Fetch-Site`, and none at all.
- One opens the built page in a real browser, reads the server's version on it, and expects no violation of the content security policy.
- One starts a page on another port, and expects that it can't read any answer.
