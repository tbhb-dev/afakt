---
type: Architecture
title: The web UI's frontend
description: The folders of the web UI's code, what each one may import, how data gets onto a screen, and which test refuses a mistake.
x-afakt-id: 01mayjw9p0e0mrgj3qwcmqbbja
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:07:38Z"
tags: [afakt, web-ui, architecture]
sidebar: {label: Frontend, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The web UI's frontend

This page describes the planned code in `web/`. It's a React app that Vite builds, with React Router in Data Mode. Components, colors, and spacing come from the [design system](../../../design/index.mdx) in `design/`, and `web/` never makes its own.

## Layers

The code has five layers. **Each one may import only what its row names.** Anything else fails a test, including a new folder, an import of types only, and an npm package that the row doesn't have.

![main.tsx imports all other layers and wires them. Routes import features and data. Features import data and the design system. Data imports the API client. Only the API client talks to the server.](./layers.d2)

| In `web/src/` | What belongs there | May import | Packages |
| --- | --- | --- | --- |
| `main.tsx`, one file | The wiring. It makes the API client, the cache, and the router, passes them on, and starts the app | Every layer | `react`, `react-dom`, `react-router`, `@tanstack/react-query` |
| `routes/` | One route object for each address: which feature it shows, which data it loads first, and its error element. The frame around all screens is here too | `routes`, `features`, `data` | `react`, `react-router`, `@afakt/ui` |
| `features/NAME/` | One object of the product, such as `server` or `llm-profiles`: its components, and its decisions as plain functions | Its own folder and `data`. Never another feature | `react`, `react-router`, `@tanstack/react-query`, `@afakt/ui` |
| `data/NAME.ts` | One file for each resource of the API: its key in the cache, how to load it, and later how to change it. No components | `api` | `@tanstack/react-query` |
| `api/` | The one client for the API, and what each of its errors means for a screen | `api` | `openapi-fetch` |

**What isn't on the list doesn't exist.** There's no `lib/`, `utils/`, `types/`, `hooks/`, or `components/`. These names say nothing about their content, so everything ends up in them. If two features need the same thing, it has one of these places:

| What two features share | Where it goes |
| --- | --- |
| A component | The design system |
| Data from the server | `data/` |
| A decision about an object | The feature of that object, as a value that the route passes on. If it's really a rule of the product, it belongs in the server's answer |

**A feature has the name of its object** in the domain model, and so does its file in `data/`. The code and the design of a screen then use the same words.

**These folders come later,** together with the first screen that needs them. Until then, a file in them fails the test:

| Folder | For |
| --- | --- |
| `session/` | [Signing in](auth.md) and out, and clearing the cache afterward |
| `live/` | Events from the server, which refresh entries of the cache |
| `streams/` | Long connections, such as an agent's session or a terminal |

## Data on a screen

1. **The route's loader asks for the data** before the screen appears. It calls `ensureQueryData` with a query from `data/`.
2. **The component reads the same query** with `useSuspenseQuery`. It has no request of its own, and no effect that loads something.
3. **The cache has one entry for each resource.** Every screen that shows a resource reads this entry, so two screens never disagree.
4. **A person can refresh,** and the app does it by itself when its window gets the focus again. Events from the server replace that later.

**A loader is a function that gets the cache,** as in `llmProfilesRoute({ queries })`. Nothing outside `main.tsx` creates a client, a cache, or a router. A test can pass in its own.

**Old data stays visible when a refresh fails.** The screen then says how old it is. It never shows an empty list for a request that failed.

**Each error has one meaning for all screens.** `api/` turns the server's answer into one of a few kinds, such as `unreachable`, `refused`, or `not found`. A screen chooses its words by the kind, and shows the request ID that the server sent. It never shows the raw answer.

**After an update of the server,** an open page can ask for a file that no longer exists. The route's error element then loads the page again, once.

## Types and the client

**The types come from the API's contract,** and nobody writes them by hand. `openapi-typescript` turns `gen/openapi.json` into types in the build. No generated file is in the repository, so none can be out of date.

The contract has types today, but no paths, and a typed client needs both. The paths go into `api/server/v1/`, beside the types. Each one names its method, its answers, and what it writes to the audit log. A test compares them with the routes that the server really has.

## Checks

Every check is a `bazel test` in `web/`. **None has a list of exceptions,** and all of them come before the first screen.

| Rule | What refuses a mistake |
| --- | --- |
| Each layer imports only what its row names | `boundaries_test`: dependency-cruiser with a list of what's allowed. Everything else is an error |
| The list still refuses what it should | `boundaries_rules_test`: a small wrong example for each row, and each has to fail |
| No file outside the five layers | `boundaries_test` for a file that imports something, and `knip_test` for one that nothing uses |
| `main.tsx` decides nothing | `eslint_test`: no condition, loop, component, or hook in this file |
| Only `api/` talks to the server | `eslint_test`: `fetch`, `XMLHttpRequest`, `WebSocket`, and `EventSource` are errors elsewhere |
| Nothing uses the browser's storage | `eslint_test`: `localStorage`, `sessionStorage`, `indexedDB`, and `document.cookie` are errors. Only `session/` may use them later |
| No comment turns off a rule | `eslint_test` ignores such a comment, and fails because of it |
| Each route has a designed experience | A test that looks for the page that the route names |
| Types, format, tests, and unused code | `tsc_test`, `biome_test`, `vitest_test`, and `knip_test` |
| The first page stays small | A test of the built files: at most 200 KiB of JavaScript and 50 KiB of CSS after gzip |

**A review still has to look for two things,** because no test sees them:

- A decision inside a component. It belongs in a plain function beside it, with a unit test.
- A feature that does the work of two objects.

## What went wrong in the Go code

The Go code needed a cleanup that took days. This is what it had, and what's different here:

| In the Go code | Here |
| --- | --- |
| Logic grew in the packages that wire a program together | The wiring is one file, and a test refuses decisions in it |
| All interfaces were in one package, far from the code that calls them | A type is beside the code that uses it. No folder exists only for types |
| The test of the layers came after the code, so it started with a list of exceptions | The tests come before the first screen, and there's no place to write an exception |
| New code went wherever similar code already was | A folder has to be in the table above before a file can go into it |

A wrong table would be as bad as none. That's why the first version goes through every layer with two small screens, and [a review](index.md#first-version) looks at the structure before the third.

## Development

`bazel run //web:dev` starts Vite with fast reloads. It passes requests for `/api/` to a running server, and sets `Host` to that server's address so that [its checks](bff.md#checks-of-each-request) accept them. Nothing in the app knows whether it runs that way.

## Choices

- **Layers inside one app, not a package for each feature.** Packages would need a manifest, a lock entry, and a build file for each feature. The import test gives the same protection.
- **React Router together with TanStack Query.** The router's own data is gone when a person leaves a screen, and two screens can't share it. TanStack Query keeps it, and events can refresh it later.
- **A list of what's allowed, not of what's forbidden.** A list of forbidden imports only catches mistakes that somebody thought of.
- **No server rendering.** The page needs no search engine and no fast first view on a slow phone, and it would need a second runtime beside Go.
