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
- **`afakt-release`, `afakt-dev`, and `afakt-entrypoint` don’t need `-next`,** because no present program has those names.
- **`afakt-dev` replaces the old tools in one change,** for both trees. Nothing that’s installed uses them.
- **The first `osdrivers` folder comes with new patterns in `choose-jobs.sh`.** The old patterns stay until the switch.
- **A `-next` program doesn't share files or addresses with a present one.** The `-next` in its name is also in its data folder, configuration file, prefix for environment variables, and Temporal namespace, and in the names of the programs that it starts. Its default ports differ. It starts with an empty database, and never with a copy of the present one.
- **No release has a `-next` program.** The updater tries each program in a release, so a broken one would block every update.
- **The checks that go by path get the new paths first.** Among them are the analyzer for Temporal workflows, `.golangci.yml`, the coverage check, and the list of top folders. Such a check passes when its path is wrong, and nobody notices.
- **[The web app](web.md) is the one part without two copies.** It changes in place, for the new server.
- **Each area moves as a whole,** from the bottom of the module graph up. A change copies the code and restructures it. It doesn't wrap the old code.
- **All drivers move in one change,** and at the switch the old ones go in one change too. Each change to them starts the macOS and Windows jobs in CI.
- **The end-to-end tests run against the `-next` programs too,** as soon as `afakt-next workload run` works against `afakt-server-next` and `afakt-worker-next` on the same computer. They're how to tell that an area does what it did.

## Order

1. The empty trees, the [rules](rules.md) as tests, `internal/modules/shared`, the bundler for [the API's files](api.md), and the parts of `internal/platform/` that a program without a database needs
2. The workload's own programs in `workloads`: `afakt-workload`, `afakt-workload-proxy`, and those in the guest, with [the guest's API](api.md#the-guest)
3. The rest of `internal/platform/`, with the outbox relay and the first reader of change events, which don't exist yet
4. `projects`, as the trial of a module with a database, then `audit`, `secrets`, and `models`
5. The server's and the worker's side of `workloads`, with the records of workers, then `agents`

The second step doesn't wait for the third, because the network of a workload is due for a new design. It brings `-next` images for the VM and a signed `afakt-workload-next` for macOS. Until `afakt-next` exists, this step has a small test of its own. The test puts the programs in an empty folder and makes sure that no present program is among them. Then it starts a workload and runs a command that uses the network. This test alone starts a workload without a server and a worker, because those come with the fifth step. It cancels a second command before it stops the workload. Its programs run without the database and Temporal, and from the other modules they need only the part of `models` that passes on model requests. They give the layout its first trial.

`knowledge`, `afaktdistrib`, `watchdog`, and `afaktdev` have no database, so they can move at any time after the first step. `github` keeps its App's key and the secret of its webhook in `secrets`, so it follows that module, and `forge` follows `github`. Before the first screen, `internal/modules/web` has to move. That screen shows the health and the version of the server. LLM profiles get their own screen after `models` moves and people can sign in.

A test helper arrives with its first user. Each area brings its files, handlers, and client of [the API](api.md), and `sdk/go` takes the place of the part of `internal/adapter/outbound/serverapi` that serves people's commands. The second and fourth steps show a bad layout while little has moved. Events between modules get their first real trial later, with `secrets` and `workloads`.

## The switch

One change gives the new programs the present names and deletes the old programs, with `internal/domain`, `internal/app`, `internal/adapter`, and the other trees that they alone used. The change also deletes aliases and readers of old data, with one exception. The updater on a computer runs the new `afaktup check --json` on its present state before it switches, so the first release after this change still has to read that state and answer in today's form.

The new server starts with an empty database. People enter their projects, secrets, and LLM profiles again.

## What it costs

- **Until the switch, afakt has two versions of some code.** Elsewhere, the change that brings a new way takes the old one out. This move is an exception that ends at the switch.
- **A change to an area that's already copied goes into both trees.** Move an area late, and make the switch soon after.
- **CI builds and tests the copied code twice.**
- **Copied code counts as added lines.** Each change stays within the limit for pull requests, or the operator exempts its paths.
