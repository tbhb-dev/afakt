---
type: RFC Page
title: Addresses and proxies
description: The server's listeners with their addresses, why the web UI and the API for programs don't share one, and a server behind a private network's proxy.
x-afakt-id: 01mb47dvv6f5arhf9d9tbtzebz
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T19:45:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, server, web-ui]
sidebar: {label: Addresses, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Addresses and proxies

## Five listeners

**Each service of the server has a listener with a port of its own:**

| Service | Who calls it | Proof | Full address |
| --- | --- | --- | --- |
| Web UI, with the sign-in and the [OAuth endpoints](oauth.md#endpoints) | Browsers, and the `afakt` command while it signs in | A session, or a code | `web_origin`, as today |
| REST API | Programs, such as `afakt` on another computer | An access token | `api_origin` (new) |
| Worker API | `afakt-worker` | The worker's own identity | A key in the RFC on that identity |
| Workload API | `afakt-workload` and its proxy | The workload's own identity | The same |
| [Artifacts](../../engineering/architecture/artifacts/serving.md) | Browsers | A session for one artifact | `artifacts_origin`, from its own design |

- **Each one always has its own port.** Behind that port are only the routes of its service, so a mistake in one listener can't open another one's routes.
- **A deployment can also give each one its own name,** which doesn't have to be below the web UI's. That's the reason for a key with the full address. The server doesn't work it out from the web UI's.
- **A person types only the web UI's address.** The command reads the REST API's from the metadata, in the field [`protected_resources`](https://www.rfc-editor.org/rfc/rfc9728.html#section-4).

## The web UI and the REST API

**The web UI's address [refuses an API request](../../../../../requirements/server/web-other-sites.yaml) that doesn't come from its own page.** A command isn't a browser, and doesn't send what that check looks for. For that reason, the REST API takes only tokens and ignores cookies. The other way round, the web UI's API ignores tokens.

These alternatives lost:

- **One address for both** would need a weaker rule: refuse a request without the browser's header, unless it has a token. That's possible, but each route would then have two ways in.
- **A path at the web UI's address, such as `/api/programs/`,** would take only tokens. But two approved rules hold for that whole address: it [never passes a request on to the API's router](../../../../../rules/engineering/web-bff.yaml#web-bff-014), and it [refuses each API request without the browser's header](../../../../../rules/engineering/web-bff.yaml#web-bff-015). Both would need an exception, and a mistake in matching the path could then open the whole API where browsers are.

**Another port of the web UI's name is the cheaper form.** The name and its certificate stay the same. A name of its own costs a second certificate. In return, browsers don't send the web UI's cookie there.

**Artifacts never share the web UI's name,** also not on another port, and neither do [previews](../../engineering/architecture/workloads/network-ingress.md#address). An agent wrote those pages, and browsers don't tell the ports of a name apart for cookies. The server refuses to start if the name in `artifacts_origin` is the web UI's, or below it.

## Behind a private network's proxy

One way to deploy the server is behind the proxy service of a private network, such as a [Tailscale Service](https://tailscale.com/docs/features/tailscale-services). The network gives each service of the server a name of its own, such as `web-server.<tailnet-name>.ts.net`, and decides which devices can connect to it.

| Service | What the proxy does | Listener of the server |
| --- | --- | --- |
| Web UI, REST API, and artifacts | Ends Transport Layer Security (TLS) with the name's certificate, and passes each request on over plain HTTP | A port on `127.0.0.1` and `::1` |
| Worker API and workload API | Passes the connection on without opening it, because both ends check each other's identity | A port of its own |

- **The proxy runs on the server's own computer.** The plain HTTP then never crosses a network.
- **`web_origin` has the name that people open,** and `api_origin` too. Neither has the address of the listener.
- **Such a service gives one name, and not one for each artifact.** Artifacts then need the [form with one name for all](../../engineering/architecture/artifacts/serving.md#the-address), or a domain of their own.
- **The listeners behind it are open on loopback only.** With another address, other computers could skip the proxy, and send tokens over plain HTTP.

**The proxy can read each cookie, token, and code.** The operator trusts it as they trust the computer that it runs on. If the proxy is on another computer, such as an ingress gateway, the way from there to the server [needs encryption, too](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.13).

### Headers behind a proxy

**Behind a proxy, a client can still send any header.** The proxy passes most of them on. So the server uses them only to refuse a request, and never to accept one:

| Part of a request | Use |
| --- | --- |
| `Host` | Has to be the name in `web_origin` or `api_origin`. A proxy that changes it breaks the web UI, and doesn't open it |
| `Origin`, `Sec-Fetch-Site` | Refuse pages of others. A program can make both up, so they don't prove who sent a request |
| `X-Forwarded-For`, `X-Forwarded-Host`, `X-Real-IP`, and `Forwarded` | None |
| Headers with a person's identity, such as [`Tailscale-User-Login`](https://tailscale.com/docs/features/tailscale-serve) | None. Being in the private network isn't a sign-in |
| Two of `Host`, `Sec-Fetch-Site`, or `Authorization`, or two session cookies | The request fails |
| The sender's address of the connection | [Only for records](security.md#network-addresses). Behind the proxy, it's the proxy's |

**Going around the proxy gains nothing.** Each program on the server's computer can connect to the listener on loopback, and the operator [trusts those](../../engineering/security/assumptions/trusted-computers.md). It gets the same answers as through the proxy. A page in a browser there fails at `Host`, and a workload [can't connect to loopback](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list). In a [trial](trials.md#made-up-headers), 13 kinds of requests got the same answers on both ways.

**The proxy's own log is safe.** A code, a token, or a cookie is never in a path or behind a `?`.

## Neighbors of the name

Other services of a private network often share a parent domain with the web UI. For a browser, two names below one registered domain are the same site. The [Public Suffix List](https://publicsuffix.org/list/public_suffix_list.dat) says where that domain begins. It has `ts.net`, so two services of one private network at Tailscale are the same site.

**The web UI treats a neighbor like any other stranger.** `SameSite=Lax` doesn't help against one, because the browser adds the cookie to its requests. In the [trial](trials.md#neighbors-of-the-name), these stopped each attempt:

| A neighbor's page tries to | What stops it |
| --- | --- |
| Send a request with the person's cookie | `Origin`, `Sec-Fetch-Site`, and the missing key |
| Show the web UI in a frame | `frame-ancestors 'none'` |
| Open the web UI in a window and control it | `Cross-Origin-Opener-Policy: same-origin` |
| Plant a session cookie | The prefix `__Host-`. Only a page on another port of the same name can plant one, and the next sign-in replaces it |
| Request a passkey for the web UI's name | The browser, or the address in the answer |
| Start a sign-in for a command | [`Sec-Fetch-Site`](oauth.md#a-browser-on-the-same-computer) on `/oauth/authorize` |

## On the open internet

**The web UI isn't meant for it.** Whoever puts it there anyway changes the [threat model](threat-model.md):

- Strangers from everywhere can start device codes and send them around. Turn the [device code](oauth.md#a-browser-on-the-same-computer) off.
- Each workload can connect to the web UI, because the built-in rules only keep it from private addresses. It could then trade a code that somebody gave it.
- A hole in the server or its libraries is open to everybody from the day that it's known. Updates can't wait for the weekend.
- Health and version need a session too, because they tell strangers which holes to try.
- Strangers can send so much that the operator doesn't get through. The server alone can't stop that.

The ratings on the page with the threat model don't hold there.
