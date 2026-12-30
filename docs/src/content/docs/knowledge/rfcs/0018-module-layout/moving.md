---
type: RFC Page
title: The move to modules
description: How the new tree grows beside the present one in temporary programs, what that costs, and how one change switches over.
x-afakt-id: 01mb2qpp5we4ps610c4exahzsc
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:47:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: The move, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The move to modules

## Two trees

The new code goes in `internal/modules/`, `internal/platform/`, `internal/httpapi/`, `sdk/`, and `api/<group>/`, with programs of its own: `cmd/afakt-next`, `cmd/afakt-server-next`, `cmd/afakt-worker-next`, and one for each other program. The present programs still run during the move.

- **The trees don't import each other.** A test checks that from the first change.
- **`afakt-release` and `afakt-dev` don’t need `-next`,** because no present program has those names.
- **`afakt-dev` replaces the four old tools in one change,** for both trees. Nothing that’s installed uses them.
- **The first `osdrivers` folder comes with new patterns in `choose-jobs.sh`.** The old patterns stay until the switch.
- **A `-next` program has its own data folder and database.** It never opens the present ones.
- **[The web app](web.md) is the one part without two copies.** It changes in place, for the new server.
- **Each area moves as a whole,** from the bottom of the module graph up. A change copies the code and restructures it. It doesn't wrap the old code.
- **The end-to-end tests run against the `-next` programs too.** They're how to tell that an area does what it did.

## Order

1. The empty trees, the [rules](rules.md) as tests, and the parts of `internal/platform/` that a program without a database needs
2. The workload's own programs in `workloads`: `afakt-workload`, `afakt-workload-proxy`, and those in the guest, with [the guest's API](api.md#the-guest)
3. The rest of `internal/platform/`, with the outbox relay and the first reader of change events, which don't exist yet
4. `knowledge`, which touches little else, as the trial of a module with a database
5. `afaktdistrib`
6. `secrets`, `models`, `workers`, and `watchdog`
7. The server's and the worker's side of `workloads`, then `agents`

The second step doesn't wait for the third, because the network of a workload is due for a new design. Its programs run without the database, Temporal, or another module, and they give the layout its first trial.

`forge`, `github`, and `afaktdev` can move at any time after the third step. Before the first screen, `internal/modules/web` has to move. That screen shows the health and the version of the server. LLM profiles get their own screen when `models` moves, in the sixth step.

A test helper arrives with its first user. Each area brings its files, handlers, and client of [the API](api.md), and `sdk/go` takes the place of the part of `internal/adapter/outbound/serverapi` that serves people's commands. The second and fourth steps show a bad layout while little has moved. Events between modules get their first real trial later, with `secrets` and `workloads`.

## The switch

One change gives the new programs the present names and deletes the old programs, with `internal/domain`, `internal/app`, `internal/adapter`, and the other trees that they alone used. The change also deletes aliases and readers of old data.

## What it costs

- **Until the switch, afakt has two versions of some code.** Elsewhere, the change that brings a new way takes the old one out. This move is an exception that ends at the switch.
- **A change to an area that's already copied goes into both trees.** Move an area late, and make the switch soon after.
- **CI builds and tests the copied code twice.**
- **Copied code counts as added lines.** Each change stays within the limit for pull requests, or the operator exempts its paths.
