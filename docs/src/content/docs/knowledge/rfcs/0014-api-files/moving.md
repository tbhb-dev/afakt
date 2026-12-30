---
type: RFC Page
title: The move
description: How the server's API goes from JSON Schema files to the new folders without two sources for one thing.
x-afakt-id: 01mb2j4mdkew7vzxp5kkj6wfpq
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

Until then, work goes on in `api/server/v1/` as before. The script moves all it finds there when it runs, including JSON Schema files in a group's own folder, such as `api/server/secrets/v1/`. After the move, a hand-written JSON file under `api/server/` fails the test of the tree.

## The steps

1. **Tools first.** Before any API file changes, the bundle, the schemas, the tests, the Gazelle extension, and the Vale views pass on a tree of test files.

2. **`apigen` reads the bundle.** Its rules stay. Planned operations drop out there.

   Both `gen/openapi.json` and `gen/schema.json` come out as before, which spares whatever reads them. `apigen` keeps writing OpenAPI 3.0.3 there, from a bundle in 3.2.

3. **The files move over.** A script converts `api/server/v1/` and deletes the old files. The Go types split into one package for each group, and every import changes in the same change, with no alias for an old name. In `.go-arch-lint.yml`, `api_server` names one folder and other components depend on it, so those change too. Schemas that more than one group uses, such as `Error` and `FieldError` in `secret.json`, go to `api/server/v1/schemas/`. For proof, `gen/openapi.json` and `gen/schema.json` are the same as before. Each old Go type turns up once in the new packages.

   The server checks a message by the name of its schema, so one `gen/schema.json` with every schema is enough. The checker reads only the `*.json` files at the root of the files that it gets, so `api/server/v1/schema.go` embeds `gen/schema.json` and hands out the `gen` folder, with `fs.Sub`, and `embedsrcs` in that folder's `BUILD.bazel` names the generated file. Callers don't change. Without the `fs.Sub`, the checker starts without an error and doesn't know any schema.

   Names change to the `Request` and `Response` endings after the move, and descriptions that start another way get new words.

4. **Paths change,** if the [open question](index.md#open-questions) says so, together with the clients.

The guest's and the events' schemas keep their folders, their `api/lint.json`, and today's way through `apigen`.

## What else changes

| What | Why |
| --- | --- |
| The catalog of schemas | Its pages move to the API's pages, under `manual/reference/api` |
| The `schemas` target in `api/BUILD.bazel` | It takes the files of each group's folder |
| [Adding an action to the audit record](../../engineering/architecture/audit/adding-an-action.md) | Says where an operation's statement goes |
| [From an operation to a tool](../../engineering/architecture/mcp/tools.md) | Says where the types and operations are |
| [Frontend of the web UI](../../engineering/architecture/web-ui/frontend.md) | Says where the client's types come from |
