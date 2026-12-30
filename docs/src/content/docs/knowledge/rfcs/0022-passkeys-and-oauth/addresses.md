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

## Behind a private network's proxy

One way to deploy the server is behind the proxy service of a private network, such as a [Tailscale Service](https://tailscale.com/docs/features/tailscale-services). The network gives each service of the server a name of its own, such as `web-server.<tailnet-name>.ts.net`, and decides which devices can connect to it.

| Service | What the proxy does | Listener of the server |
| --- | --- | --- |
| Web UI, REST API, and artifacts | Ends Transport Layer Security (TLS) with the name's certificate, and passes each request on over plain HTTP | A port on `127.0.0.1` and `::1` |
| Worker API and workload API | Passes the connection on without opening it, because both ends check each other's identity | A port of its own |

- **The proxy runs on the server's own computer.** The plain HTTP then never crosses a network.
- **`web_origin` has the name that people open,** and `api_origin` too. Neither has the address of the listener.
- **Such a service gives one name, and not one for each artifact.** Artifacts then need the [form with one name for all](../../engineering/architecture/artifacts/serving.md#the-address), or a domain of their own.
