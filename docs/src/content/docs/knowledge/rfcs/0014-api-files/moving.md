---
type: RFC Page
title: The move
description: How the server's API goes from JSON Schema files to the new folders without two sources for one thing.
x-afakt-id: 01mb2b9y7q54c98m0zqvk4w5ge
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T02:09:29Z"
x-afakt-relations: {part-of: [index.md]}
tags: [api, code-generation]
sidebar: {label: The move, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The move

The server's API moves in one change, made by a script. That way each type and operation has one source at each moment, and nothing has to join old and new files.

Until then, work goes on in `api/server/v1/` as before. The script converts what's there when it runs. After the move, a JSON file in that folder fails the test of the tree, and the script converts it.

## The steps

1. **Tools first.** Before any API file changes, the bundle, the schemas, the tests, the Gazelle extension, and the Vale views pass on a tree of test files.
2. **`apigen` reads the bundle.** Its rules stay. Planned operations drop out there.
   Both `gen/openapi.json` and `gen/schema.json` come out as before, which spares whatever reads them.
3. **The files move over.** A script converts `api/server/v1/` and deletes the old files. An identical `types.gen.go`, byte for byte, is the proof.
4. **Paths change,** if the [open question](index.md#open-questions) says so, together with the clients.

The guest's and the events' schemas keep their folders, their `api/lint.json`, and today's way through `apigen`.

## What else changes

| What | Why |
| --- | --- |
| The catalog of schemas | It reads only JSON files, one folder deep |
| [Adding an action to the audit record](../../engineering/architecture/audit/adding-an-action.md) | Says where an operation's statement goes |
| [From an operation to a tool](../../engineering/architecture/mcp/tools.md) | Says where the types and operations are |
| [Frontend of the web UI](../../engineering/architecture/web-ui/frontend.md) | Says where the client's types come from |
