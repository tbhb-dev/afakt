---
type: Architecture
title: The web UI's backend
description: The part of afakt-server for the browser, with its open routes and the checks of each request.
x-afakt-paths:
  - internal/adapter/inbound/web/
x-afakt-relations:
  describes:
    - "../../../../../../requirements/server/web-open-routes.yaml"
    - "../../../../../../requirements/server/web-other-names.yaml"
    - "../../../../../../requirements/server/web-other-sites.yaml"
    - "../../../../../../requirements/server/web-server-state.yaml"
    - "../../security/threats/web-ui-used-by-others.md"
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

A browser needs more than a command does. It needs the page's files and security headers, and later a session with a cookie. People call such a part of a server a backend for frontend. This page describes the plan for afakt's.

## Where it lives

**The web UI's backend is a part of `afakt-server`.** It has a listener and a Go package of its own.

| | A part of `afakt-server` (chosen) | A program of its own | The API itself |
| --- | --- | --- | --- |
| For it | Everything about browsers is in one place. There's one program to install, sign, and update | A mistake in it stays in its own process. It could use the API's Unix socket without a change | The least code |
| Against it | One more listener, and one more package | One more program to install, watch, and update together with the server. For the API, everyone in the browser would be the same user | The code for commands and agents would also have cookies and browser rules in it |

**The web UI's backend has the session, and the API has the data.** If a screen needs data from two or more resources at once, the API gets a route for that. The backend never puts answers together by itself. That way, a command can always do what a screen does.

## Routes

The web listener has **a router of its own, with a closed list.** It never passes a request on to the API's router. A mistake in the list can then only lead to a missing route, and not to an open API.

| Path | Answer |
| --- | --- |
| `GET /assets/…` | A file of the page. Its name has a hash, so browsers keep it for a year |
| `GET /api/v1/health` | Which of the server's checks pass |
| `GET /api/v1/version` | The server's version |
| `GET /api/v1/llm-profiles` | The list of LLM profiles |
| Any other path below `/api/` or `/assets/` | `404` |
| `GET` of any other path | The page. For an address that it doesn't know, the app itself shows that nothing is there |
| Any other method | `405` |

- **A route that both listeners have gives the same answer on both,** so nobody writes it twice.
- **The version's route is on the web listener alone,** because the API doesn't check `Host` on its TCP address. Any website could read the version there, and commands on the socket already have `GET /api/v1/server`.
- **The web listener reuses the answer of the health route for one second.** Each request would otherwise run every check again, the database included. Without a sign-in, anyone in the private network can send them without a limit. The price is that for up to a second, the answer can still say that all is well after a service has stopped.
- **For the web listener, the checks get three seconds in total,** and each one that hasn't passed by then counts as failed. A check that hangs past the limit also delays the next run until it returns.
- **The listener refuses every route outside this table.** Opening another one needs its own security review, because launches, workloads, and secrets say much more than this list.
- **The health route checks the server's files and external services,** such as a PostgreSQL database. It leaves out built-in services because they stop with the server.
- **The list of LLM profiles has the ID and the name of each secret,** and never its value or its account. Requests about secrets themselves stay on the Unix socket, and so does every use of a profile.

## Checks of each request

**These protect against other pages in the same browser.** They don't protect against a program, because it can write any header. Only the private network and the computer's own address keep programs out.

| Check | Refuses |
| --- | --- |
| `Host` is the server's one address | A page that points its own name at the server's address (DNS rebinding) |
| `Origin` is that address too, if the request has one | Requests that another site's page sends |
| Below `/api/`, `Sec-Fetch-Site` is `same-origin`. A request without it fails too | Requests from every other page, including one on another port of the same computer |

A refused request gets `403` and one sentence. The server never sends a header that lets another site read an answer, such as `Access-Control-Allow-Origin`.

**Each answer has these headers:**

| Header | Value |
| --- | --- |
| `Content-Security-Policy` | `default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'` |
| `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy` | `same-origin` |
| `Referrer-Policy` | `no-referrer` |
| `X-Content-Type-Options` | `nosniff` |
| `Cache-Control` | `no-store` for `/api/`, `no-cache` for the page, a year for files with a hash |

The policy has no hash and no `unsafe-inline`, because all scripts and styles are files from the server itself.

### Workloads

**A workload can connect to the web UI only if a person opened a way for it.** The [supervisor](../workloads/network-egress.md) refuses loopback, the tailnet's range, private addresses, each address of its own computer, and every other address in one of that computer's networks. A person can make an exception with `--allow-private ADDRESS:PORT`, but only for a private IPv4 address that isn't the computer's own.

| Address of the web UI | Can a workload connect to it? |
| --- | --- |
| An address of the workload's own computer | No, not even with the exception |
| On the tailnet | No, not even with the exception |
| Any other private IPv4 address, such as one of an ingress gateway, or of a container on the same computer | Only if a person allowed this address and port for the workload |
| A public address in one of the computer's own networks | No, not even with the exception |
| Any other public address, such as one of an ingress gateway | Yes, without an exception, if the gateway lets in the workload's computer |

**For that reason, an ingress gateway offers the web UI only at a tailnet address or a private one,** and its name leads only there. A check of the sender's address isn't enough, because the workload's computer is in the private network itself.

A workload that can connect reads the [open routes](#routes) like any other device in that network. It can't change anything. Once there's a sign-in, it also needs a session.

## Settings

| Setting in `[server]` | What it says | Without it |
| --- | --- | --- |
| `web_origin` | The full address that people open, such as `https://afakt.example.com` or `http://afakt.localhost:8082` | There's no web UI |
| `web_addresses` | The IP addresses to listen on. If it can't open one of them, it doesn't start | `127.0.0.1` and `::1` |
| `web_port` | The port to listen on | 8082 |

- **`web_origin` is a setting of its own because the server can't work it out from the others.** Behind an ingress gateway, the server gets plain HTTP on some port, while the browser says `https://` and no port in its `Origin`.
- **The server doesn't trust `X-Forwarded-*`.** It doesn't need them, and any program could send them.
- **Both loopback addresses count.** Browsers try `::1` as well for a name below `localhost`. If the server had only one of them, another program could take the other.
- **`unauthenticated_binds` covers these addresses too.** A listener without a sign-in only opens on an address that this setting allows. On a host, that's the server's own address on the ingress gateway's network.
- **On a host, the setting has to wait for the release,** because an older server refuses to start with a setting that it doesn't know. Before going back to such a version, remove it again.

## The page's files

**The Bazel build puts the page into the program.** Vite's output becomes one archive, and Go embeds it. Then a server and its page always have the same version, and one signature covers both.

A build with plain `go build`, such as the one that an editor or a lint check runs, has no archive. It embeds a page with one sentence instead, so nobody needs Node to work on the server.

## The Go side

| Package | What changes |
| --- | --- |
| `internal/adapter/inbound/web` (new) | The listener's router, the checks, the headers, and the files |
| `internal/adapter/inbound/httpapi` | Gives out a handler for each open route, without the check of the socket's user around it |
| `internal/config` | Reads and checks the three settings |
| `internal/bootstrap/server` | Only makes the web listener's parts and passes them on |

**The new package never imports the API's.** The wiring passes it handlers, as it does for webhooks today. The [layers test](../../../../../../rules/engineering/go/boundaries.yaml) gets a row for the package from its first commit, and no exception.

**These tests come with it:**

- One goes through every route of the server. For each one that the table above doesn't name, it expects a refusal or the page from the web listener, and that the route's handler didn't run. A new API route is part of it without anyone thinking of it.
- One sends wrong values of `Host`, `Origin`, and `Sec-Fetch-Site`, and none at all.
- One opens the built page in a real browser, and fails if the browser reports a violation of the page's policy (`Content-Security-Policy`). Once the server's screen is there, it also reads the version on it.
- One starts a page on another port, and expects that it can't read any answer.
