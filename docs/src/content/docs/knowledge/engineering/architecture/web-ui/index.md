---
type: Index
title: Web UI architecture
description: The parts of afakt's web UI, how they get to the browser, and the order of the work.
x-afakt-paths:
  - web/
  - internal/adapter/inbound/web/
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
- **The [backend for frontend](bff.md) is a part of `afakt-server`,** with a listener of its own. It sends the page and checks where each request comes from. It refuses every route that isn't on its list.
- **[Nobody signs in](auth.md#without-a-sign-in) at first.** The web UI can't change anything, and people can open it on a private network only. Launches, secrets, and every change stay on the Unix socket.
- **[A sign-in](auth.md) comes next.** It's designed here, so that the first version doesn't get in its way.
- **The design of a screen comes first,** as an experience with its objects. These pages only say how it's built. [Propose a screen with a mockup](../../../processes/knowledge-management/web-ui-mockups.md) says when that design needs an RFC.

## Where it runs

| Server | Address | How a request gets there |
| --- | --- | --- |
| On a person's computer | `http://afakt.localhost:8082` | Straight to the server, on `127.0.0.1` and `::1` |
| On a host | A name of its own with HTTPS | Through the ingress gateway, on its address in the private network |

- **Each server knows its one address** from its [settings](bff.md#settings), and answers under no other name. Without that setting, it has no web UI.
- **`afakt.localhost` works without an entry in DNS.** Browsers send a name that ends in `localhost` to the computer itself.
- **On a Mac, the address loses its port in a later step.** An ordinary program can't open port 80 on `127.0.0.1`, but launchd can open it for the server. It also keeps the port while the server is down, so no other program can take the web UI's place in that time. That works only while launchd runs the server as a service.

### The web view on Mac (planned)

The [Mac app](../../../rfcs/0032-apple-clients/index.md) loads the selected server's web UI. Until afakt supports sign-in, the view shows public pages and opens work that needs sign-in in the system browser. Once sign-in works, the view also shows signed-in pages. How it obtains a session needs a separate design.

For [each approval](../../../rfcs/0022-passkeys-and-oauth/sessions.md#approvals), open the server page in the system browser for a fresh passkey check. This still applies when the web view has a session.

## First version

It goes through every layer once, from the browser to the use cases, and only reads.

| Screen | Shows | From |
| --- | --- | --- |
| Server | The server's version, and which of its checks pass | `GET /api/v1/system/version` and `GET /api/v1/system/health` |
| LLM profiles | Each profile's provider and name, whether it's ready, and why not. Also the name of its secret and its dates | After sign-in and with its API path in the SDK |

People see the server's screen first, because it has something to show everywhere. Without a Unix socket, a server can't create an LLM profile, so its list is often empty.

**Each step is a pull request of its own:**

1. These pages with their rules and draft records.
2. First experiences, with their objects.
3. An empty `web/` with every check of the [frontend](frontend.md#checks). No rule has an exception.
4. A web listener that sends the built page and answers the open routes.
5. The paths of these routes in the API's contract, and the client that the build makes from them.
6. The server's screen. It's the first code that goes through every layer.
7. The list of LLM profiles.

**The structure gets a review right after the server's screen,** before anyone starts the next one. Its reviewer asks whether this code would need the same cleanup as the [Go code did](frontend.md#what-went-wrong-in-the-go-code).

## Rules

These rules are new or change with this design:

| Rule | | What it says |
| --- | --- | --- |
| [`security-007`](../../../../../../rules/engineering/security.yaml#security-007) | Changed | If an approved design lists a page of the web UI as open, that page and the read-only routes it needs may answer without a sign-in on the same computer or a private network. A health check was the only exception before |
| [`go-service-007`](../../../../../../rules/engineering/go/service.yaml#go-service-007) | Changed | The listener of a browser app sends the page for a `GET` of an unknown path outside its API and its files. The other methods get 405, and an unknown path of the API or the files gets 404 |
| [`web-bff-014`](../../../../../../rules/engineering/web-bff.yaml#web-bff-014) | New | The backend has a router of its own with a closed list of routes |
| [`web-bff-015`](../../../../../../rules/engineering/web-bff.yaml#web-bff-015) | New | The backend answers under one address, and refuses requests from any other origin |
| [`web-bff-001`](../../../../../../rules/engineering/web-bff.yaml#web-bff-001) | Changed | The build makes the client's types, and the repository doesn't store them |
| [`typescript-testing-014`](../../../../../../rules/engineering/typescript/testing.yaml#typescript-testing-014) | Changed | The same for every generated client. A stored one still needs a test that compares it |
| [`typescript-boundaries-011`](../../../../../../rules/engineering/typescript/boundaries.yaml#typescript-boundaries-011) | New | A list says what each folder may import, from the first commit |
| [`typescript-boundaries-012`](../../../../../../rules/engineering/typescript/boundaries.yaml#typescript-boundaries-012) | New | The rules about the structure have no exceptions |
| [`web-042`](../../../../../../rules/engineering/web.yaml#web-042) | New | The entry file only wires the app together |
| [`web-043`](../../../../../../rules/engineering/web.yaml#web-043) | New | The browser app sends requests through the SDK client in `src/shared/api/` |
| [`web-003`](../../../../../../rules/engineering/web.yaml#web-003) | Changed | Each object of the product has one folder, with the object's name |
| [`web-007`](../../../../../../rules/engineering/web.yaml#web-007) | Changed | A loader and its screen read the same entry of the cache |
| [`web-032`](../../../../../../rules/engineering/web.yaml#web-032) | Changed | Only inline scripts need a hash, because the app's scripts are files of its own |
| [`web-034`](../../../../../../rules/engineering/web.yaml#web-034) | Changed | A Go server may have the built page inside it |

## Records

These drafts come with the design:

- **Requirements:** the web UI [shows the server's state](../../../../../../requirements/server/web-server-state.yaml) and [only answers open routes](../../../../../../requirements/server/web-open-routes.yaml). It refuses [other names](../../../../../../requirements/server/web-other-names.yaml) and [other sites](../../../../../../requirements/server/web-other-sites.yaml). Each one serves the need to [see what's going on](../../../../../../needs/see-whats-going-on.yaml), or the [threat](../../security/threats/web-ui-used-by-others.md) below.
- **Constraint:** macOS [keeps port 80 on `127.0.0.1`](../../../../../../constraints/macos-low-ports.yaml) from ordinary programs.
- **Threat:** [somebody else uses the web UI](../../security/threats/web-ui-used-by-others.md).
- **System:** none. The web UI is a part of the [server](../../../../../../systems/server.yaml).

**Faults.** The step that adds the code also adds these pages:

| Fault | What happens |
| --- | --- |
| Another program uses the web UI's port | The server doesn't start, and says which address the other program has. That's the same as for [its other port](../../faults/server-port-taken.md) |
| The address in the settings isn't valid | The server doesn't start, and names the setting |
| The program doesn't have the page's files | The server starts, and its page has one sentence that says so |

**Alarms:** none. A web UI that doesn't answer means that the server is down, and the [watchdog](../fdir/watchdog.md) covers that.
