---
type: Index
title: Web UI architecture
description: What afakt's web UI is, how it gets to the browser, which parts it has, and in which order they get built.
status: draft
updated: "2026-12-28"
tags: [afakt, web-ui, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Web UI architecture

The web UI shows what afakt is doing, in a browser. It's a single-page app, and `afakt-server` has its files built in. **It isn't built yet.** These pages come before the first screen, so that its code grows into a structure that a test already checks.

## The whole in five minutes

![A browser opens the web UI's address. On a Mac it reaches the server directly, and on a host through the ingress gateway. In afakt-server, the web listener sends the page's files and answers a short list of open routes. These call the same handlers as the API's own listener, which then call the use cases and the database. Commands use the API over the Unix socket.](./overview.d2)

- **The [frontend](frontend.md) is one app in `web/`,** made with React and the parts of the [design system](../../../design/index.mdx). Its code has five layers. Each may only import the ones below it.
- **The [backend for frontend](bff.md) is a part of `afakt-server`,** with a listener of its own. It sends the page, checks where each request comes from, and answers only the routes on its list.
- **[Nobody signs in](auth.md#without-a-sign-in) at first.** The web UI only shows things, and only a private network reaches it. Launches, secrets, and every change stay on the Unix socket.
- **[A sign-in](auth.md) comes next.** It's designed here, so that the first version doesn't get in its way.
- **What a screen shows gets designed first,** as an experience with its objects. These pages only say how it's built.

## Where it runs

| Server | Address | How a request gets there |
| --- | --- | --- |
| On a person's computer | `http://afakt.localhost:8082` | Straight to the server, on `127.0.0.1` and `::1` |
| On a host | A name of its own with HTTPS | Through the ingress gateway, which only the private network reaches |

- **Each server knows its one address** from its [settings](bff.md#settings), and answers under no other name. Without that setting, it has no web UI.
- **Browsers resolve every name below `localhost` themselves.** So `afakt.localhost` needs no entry anywhere.
- **On a Mac, the address loses its port in a later step.** An ordinary program can't open port 80 on `127.0.0.1`, but launchd can open it for the server. It also keeps the port while the server is down, so no other program can take the web UI's place in that time. That works only while launchd runs the server as a service.

## First version

The first version goes through every layer once, from the browser to the use cases, and only reads.

| Screen | Shows | From |
| --- | --- | --- |
| Server | The server's version, and whether its database and services answer | `GET /api/v1/version` (new) and `GET /api/v1/health` |
| LLM profiles | Each profile's provider and name, whether it's ready, and why not | `GET /api/v1/llm-profiles` |

The server's screen comes first, because it has something to show everywhere. A server without a Unix socket has no way to create an LLM profile, so its list stays empty.

**Each step is a pull request of its own:**

1. These pages, with their rules and draft records.
2. The first experiences, with their objects.
3. An empty `web/` with every check of the [frontend](frontend.md#checks). No rule has an exception.
4. The web listener, with the server's screen.
5. The API's paths in its contract, and the client that gets generated from them.
6. The list of LLM profiles.

**Then the structure gets a review before anyone starts another screen.** Its one question is whether this code would need the same cleanup as the [Go code did](frontend.md#what-went-wrong-in-the-go-code).

## Records

These drafts come with the design:

- **Requirements:** the web UI [shows the server's state](../../../../../../requirements/server/web-server-state.yaml), [refuses other names](../../../../../../requirements/server/web-other-names.yaml) and [other sites](../../../../../../requirements/server/web-other-sites.yaml), and [only answers open routes](../../../../../../requirements/server/web-open-routes.yaml). All of them serve the need to [see what's going on](../../../../../../needs/see-whats-going-on.yaml), or the [threat](../../security/threats/web-ui-used-by-others.md) below.
- **Constraint:** macOS [keeps port 80 on `127.0.0.1`](../../../../../../constraints/macos-low-ports.yaml) from ordinary programs.
- **Threat:** [somebody else uses the web UI](../../security/threats/web-ui-used-by-others.md).
- **System:** none. The web UI is a part of the [server](../../../../../../systems/server.yaml).

**Faults.** The step that adds the code also adds these pages:

| Fault | What happens |
| --- | --- |
| Another program uses the web UI's port | The server doesn't start, and says which address is taken. That's the same as for [its other port](../../faults/server-port-taken.md) |
| The address in the settings isn't valid | The server doesn't start, and names the setting |
| The program was built without the page's files | The server starts, and the address answers with one sentence that says so |

**Alarms:** none. A web UI that doesn't answer means that the server is down, and the [watchdog](../fdir/watchdog.md) covers that.
