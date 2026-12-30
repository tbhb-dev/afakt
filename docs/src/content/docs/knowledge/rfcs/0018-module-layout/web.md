---
type: RFC Page
title: The web app
description: The folders of the web app by module, what each can import, which Go module serves its page, and what happens to the present server.
x-afakt-id: 01mb2w258rekkvatj009tsdm22
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T07:10:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: The web app, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The web app

`web/` changes in place and gets modules too. It's written for the new server only. There's little to carry over, because it has no real screen yet.

```text
web/
  package.json
  src/
    app/                          main.tsx, providers, router, root layout
    shared/
      ui/                         pieces that know about afakt
      api/                        the client from sdk/ts, and kinds of error
      auth/                       the session, and guards of routes
    modules/
      workloads/
        routes.ts                 routes and navigation entries, for app/
        index.ts                  what other modules can use
        api/                      useWorkload.ts, with its query options
        components/               WorkloadTable.tsx
        pages/                    WorkloadsPage.tsx, WorkloadDetailPage.tsx
      agents/
```

A module here is a part of the product as a person sees it. Its name doesn't have to match a Go module.

## Imports

| In `web/src/` | Can import |
| --- | --- |
| `app/` | A module's `routes.ts` and `index.ts`, and `shared/` |
| A module's `routes.ts` and `index.ts` | Its own folders and `shared/` |
| A module's `pages/` | Its `components/` and `api/`, `shared/`, and another module's `index.ts` |
| A module's `components/` | Its `api/`, `shared/`, and another module's `index.ts` |
| A module's `api/` | `shared/api` and `sdk/ts` |
| `shared/` | `shared/`, and in `shared/api` also `sdk/ts` |

A file can also import files of its own folder. Each row lists its npm packages too, as the check does today.

- **A module has two public files.** `routes.ts` loads each page on demand, which keeps pages out of the first download. `index.ts` is only there when another module embeds something, such as a table.
- **Modules don't import each other in a cycle.** When two need each other, `app/` puts their parts together.
- **Outside a module there's still no `lib/`, `utils/`, `hooks/`, or `components/`.**

## Data

A module's `api/` has query options for each resource, and hooks that use them. A route's loader can't call a hook, and with the options both read the same entry of the cache.

`app/` makes the client and the cache. It passes them to the function in each module's `routes.ts`, and components get the same client from a React context.

## What `shared/` has

- **`ui` has only pieces that know about afakt,** such as an error with its request ID. A generic component goes in the [design system](../../design/index.mdx).
- **`api` makes the client and gives each error one meaning.** Requests go through `sdk/ts`, and `web/src` has no `fetch` of its own. A Bazel target builds `sdk/ts` with its types, for the web app's build, checks, and development server.
- **Only `auth` uses the browser's storage.** A route's guard only hides screens. The server still refuses a call that the person can't make.
- **Live events and long streams** get folders here with their first user. A module says which events make its data old.

Much of [the present design](../../engineering/architecture/web-ui/frontend.md) stays, among it the limit on the first download and the rules for loaders.

## The server's side

`internal/modules/web` is the Go module for the listener. Everything in `internal/adapter/inbound/web` moves there, with the page's files and the checks of each request. Its [closed list of routes](../../engineering/architecture/web-ui/bff.md#routes) stays, and the [sign-in](../../engineering/architecture/web-ui/auth.md) goes there later.

```go
// internal/httpapi/models/handler.go
func (h *Handler) RegisterWeb(routes webroutes.Registry) error
```

The [handler of a group](api.md#handlers) has this method beside `RegisterHTTP`, and `cmd/` calls both. The browser then reaches the same code as any other client. Each entry of the list is a method and a path as `api/` has it, such as `GET /api/v1/workloads/{id}`, where `{id}` stands for one segment. Registering anything else is an error, and so is a pattern for everything below a path. Until people sign in, the list has the server's [open routes](wiring.md#who-can-call), which are its health and its version. Screens with a module's data wait for that sign-in. After its checks of a request, `internal/modules/web` calls the handler. No handler imports it, because the interface is in `internal/platform/webroutes`.

The first screen reads the health and the version of the server. They're in the group `system`, which `cmd/afakt-server` serves without a module.

## The present server

`web/` has one build. Once it needs the new server, the present one stops getting it and serves the one sentence that a build without the files has today. The change that gives `internal/modules/web` the files also moves the test that runs the built app. `afakt-server-next` has a web port and an origin of its own.
