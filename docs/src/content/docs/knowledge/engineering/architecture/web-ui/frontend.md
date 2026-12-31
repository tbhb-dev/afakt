---
type: Architecture
title: The web UI's frontend
description: The folders of the web UI's code, what each one may import, how data gets onto a screen, and which test refuses a mistake.
x-afakt-paths:
  - web/
x-afakt-relations:
  describes:
    - "../../../../../../systems/server.yaml"
    - "../../../../../../requirements/server/web-server-state.yaml"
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

The code is in three kinds of folder: `app/`, `shared/`, and one folder for each module in `modules/`. A module is a part of the product as a person sees it. **Each folder may import only what its row names.** Anything else fails a test, including a new folder, an import of types only, and an npm package that the row doesn't have.

![The app folder wires the public files of each module, which lead to its pages, components, and data. Every folder can use the shared one, and the client there talks to the server.](./layers.d2)

| In `web/src/` | What belongs there | May import | Packages |
| --- | --- | --- | --- |
| `app/` | The wiring in `main.tsx`, which makes the client, the cache, and the router and starts the app. The router and the frame around all screens are here too | A module's `routes.ts` and `index.ts`, and `shared/` | `react`, `react-dom`, `react-router`, `@tanstack/react-query`, `@afakt/ui` |
| `modules/NAME/routes.ts` and `index.ts` | The module's two public files: its route objects for `app/`, and what other modules can use | Its own folders and `shared/` | `react`, `react-router`, `@afakt/ui` |
| `modules/NAME/pages/` | One screen for each address | Its `components/` and `api/`, `shared/`, and another module's `index.ts` | `react`, `react-router`, `@tanstack/react-query`, `@afakt/ui` |
| `modules/NAME/components/` | The module's components, and its decisions as plain functions | Its `api/`, `shared/`, and another module's `index.ts` | `react`, `react-router`, `@tanstack/react-query`, `@afakt/ui` |
| `modules/NAME/api/` | One file for each resource of the API, with its key in the cache and the function that loads it. Later it also has the ones that change it. No components | `shared/api` | `@tanstack/react-query`, `@afakt/sdk` |
| `shared/` | What no one module owns. `shared/api/` has the one client for the API, and what each of its errors means for a screen | `shared/` | `@afakt/sdk`, in `shared/api/` only |

A file can also import files of its own folder. **Modules don't import each other in a cycle.** When two need each other, `app/` puts their parts together. No file may import `app/main.tsx`.

**A test is beside the file that it tests.** Besides what its row names, it may import `vitest` and `react-dom`.

**What isn't on the list doesn't exist.** There's no `lib/`, `utils/`, `types/`, or `hooks/`, and no `components/` outside a module. These names say nothing about their content, so everything ends up in them. If two modules need the same thing, it has one of these places:

| What two modules share | Where it goes |
| --- | --- |
| A component | The design system, or `shared/ui/` if it knows about afakt |
| Data from the server | The module of its object, which lets others use it through its `index.ts` |
| A decision about an object | The module of that object, as a value that the route passes on. If it's a rule of the product, it belongs in the server's answer |

**A module has the name of its object** in the domain model. The code and the design of a screen then use the same words.

**These folders come later,** together with the first screen that needs them:

| Folder | For |
| --- | --- |
| `shared/auth/` | [Signing in](auth.md) and out, and clearing the cache afterward |
| `shared/live/` | Events from the server, which refresh entries of the cache |
| `shared/streams/` | Long connections, such as an agent's session or a terminal |

## Data on a screen

1. **The route's loader gets the data** before the screen appears. It calls `ensureQueryData` with a query from the module's `api/`.
2. **The component reads the same query** with `useSuspenseQuery`. It has no request of its own, and no effect that loads something.
3. **The cache has one entry for each resource.** Every screen that shows a resource reads this entry, so two screens never disagree.
4. **A person can refresh,** and the app does it by itself when its window gets the focus again. A screen also asks on a timer while it's visible, if its [experience](../../../product/experiences/index.md) says so. Events from the server replace both later.

**A loader is a function that gets the cache,** as in `llmProfilesRoute({ queries })`. Nothing outside `app/main.tsx` creates a client, a cache, or a router. A test can pass in its own.

**When a refresh fails, the screen keeps the old data** and shows its age. It never shows an empty list for a request that failed.

**Each error has one meaning for all screens.** `shared/api/` turns the server's answer into one kind of error, such as `unreachable`, `refused`, or `not found`. A screen chooses its words by the kind, and shows the request ID that the server sent. It never shows the raw answer. If a write has an unknown result, the screen refreshes the affected data before offering another try.

**After an update of the server,** an open page can ask for a file that no longer exists. The route's error element then loads the page again, once.

## Types and the client

**The types come from the API's contract.** Bazel uses `openapi-typescript` to generate them from the OpenAPI groups for `@afakt/sdk`. The production build, development server, and checks use that same package. The repository stores the OpenAPI files.

`shared/api/` creates a same-origin client through the SDK. The first screen uses the system group's health and version paths in the [web listener's list](bff.md#routes).

## Checks

Every check is a `bazel test` in `web/`. **None has a list of exceptions,** and they come before the first screen.

| Rule | What refuses a mistake |
| --- | --- |
| Each folder imports only what its row names | `boundaries_test`: dependency-cruiser with a list of what's allowed. Everything else is an error |
| The list still refuses what it should | `boundaries_rules_test`: a small wrong example for each row, and each has to fail |
| No file outside the folders in the table | `boundaries_test` for a file that imports something, and `knip_test` for one that nothing uses |
| `app/main.tsx` only wires | `eslint_test`: no condition, loop, component, or hook in this file |
| Requests use the SDK through the client in `shared/api/` | `eslint_test` refuses network globals in `web/src/` and limits SDK imports to `shared/api/` and a module's `api/` |
| The app doesn't use the browser's storage | `eslint_test`: `localStorage`, `sessionStorage`, `indexedDB`, and `document.cookie` are errors. Only `shared/auth/` may use them later |
| No comment turns off a rule | `eslint_test` ignores such a comment, and fails because of it |
| Each route has a designed experience | A test that looks for the page that the route names |
| Types, format, tests, and unused code | `tsc_test`, `biome_test`, `vitest_test`, and `knip_test` |
| The first page loads fast | A test of the built files: at most 200 KiB of JavaScript and 50 KiB of CSS after gzip |

**A review still has to look for these two mistakes,** because no test sees them:

- A decision inside a component. It belongs in a plain function beside it, with a unit test.
- A module for two objects at once.

## What went wrong in the Go code

The Go code needed a cleanup that took days. This is what it had, and what's different here:

| In the Go code | Here |
| --- | --- |
| Logic grew in the packages that wire a program together | The wiring is one file, and a test refuses decisions in it |
| All interfaces were in one package, far from the code that calls them | A type is beside the code that uses it, and never in a folder for types |
| The test of the layers came after the code, so it started with a list of exceptions | The tests come before the first screen, and there's no place to write an exception |
| New code went wherever similar code already was | A folder has to be in the table above before a file can go into it |

A wrong table would be as bad as none. The server's screen is the first code that goes through every layer. [A review](index.md#first-version) then looks at the structure before anyone starts the next screen.

## Development

`bazelisk run //web:dev` starts Vite with fast reloads and the built design tokens. The app serves its frame without making API requests. The first screen that reads server data needs a development proxy for same-origin requests.

## Choices

- **Layers inside one app, not a package for each feature.** Each package would need a manifest and a build file. The import test gives the same protection.
- **React Router together with TanStack Query.** The router drops its data when a person leaves a screen, and two screens can't share it. TanStack Query keeps it, and events can refresh it later.
- **A list of what's allowed, not of what's forbidden.** A list of forbidden imports only catches mistakes that somebody thought of.
- **No server rendering.** It helps search engines and slow phones, and this page is for neither. It would also need a second runtime beside Go.
