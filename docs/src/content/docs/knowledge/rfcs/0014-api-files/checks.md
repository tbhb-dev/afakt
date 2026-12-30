---
type: RFC Page
title: Checks and builds
description: What checks each file, what checks the whole tree, how the files become one document, and how Bazel learns about them.
x-afakt-id: 01mb2b9y7q16yatzs54bkzra9p
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T02:09:29Z"
x-afakt-relations: {part-of: [index.md]}
tags: [api, code-generation]
sidebar: {label: Checks and builds, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Checks and builds

## One file at a time

Each file gets a Bazel test of its own. It checks the file against the schema for its folder: the schema of [OpenAPI 3.2](https://spec.openapis.org/oas/v3.2.0.html), with rules of afakt's own on top. Those rules include what `api/lint.json` asks today, such as a description on each field, a bound on each string, and no unknown fields.

The test needs the file and that schema, and nothing that the file refers to. Changing one file runs one test of this kind.

## The whole tree

One test for each version of the API checks what a test of one file can't see:

- Each `$ref` has a target.
- `index.yaml` reaches each file.
- No two components of one kind have the same name, also when only the case differs.
- No groups use each other in a cycle, and what's shared doesn't use a group.
- Each request body and response is a named schema, and its name ends as [the types' rules](index.md#go-types) say.
- A description starts as [doc comments](index.md#doc-comments) need.
- An operation's file has the name of its `operationId`.
- The group in a path is the group of its operation's folder. This check starts with [the change of the paths](moving.md#the-steps).
- No type contains itself, and each required name has its field, as today.

## The bundle

[`@redocly/cli`](https://redocly.com/docs/cli/commands/bundle) joins the files into `api/server/v1/openapi.json`. Bazel writes it, and Git ignores it. In a trial, the result passed the official schema of 3.2.0, and `oapi-codegen` made Go types from it. For comparison, `libopenapi` and `kin-openapi` failed to resolve the same files. As a pinned Bazel target on a Mac, with no network, it gave the same bytes as outside Bazel. CI and Linux haven't run it.

The bundler isn't a check. It only warns when it renames a second component of the same name, and it leaves out a file that `index.yaml` doesn't reach without a word. Both fail the test of the whole tree.

## Gazelle

An extension for Gazelle, written in Starlark, adds one `openapi_folder` call for each folder, with the folder's files. The call makes one test for each file. With one rule for each file instead, a deleted file kept its rule in the build file. A `glob` in the macro would give the same list of files, so what Gazelle adds is the build file of a new folder.

In a trial, a pair of files that refer to each other passed, and so did an empty file. The same trial showed work to do:

- When the extension doesn't load, `gazelle` and `gazelle.check` still succeed. CI fails instead, through a pair of guards. The script that runs Gazelle looks for the message about the failed load, and a test looks for a YAML file under `api/` that no build file names. On a developer's machine, the message is the only sign.
- `api/server/v1/BUILD.bazel` tells Gazelle to ignore it. That line goes, and the hand-written library rule gets `# keep`.
- A group's Go library needs a dependency for each group it uses. Gazelle's Go rules can't read them from `types.gen.go`, which git ignores, so the extension for the API files has to write them. The trial didn't cover this.

## Prose

Vale reads the prose in these files through [views](https://docs.vale.sh/topics/views), one for each kind of component. Each view selects every `description` and `summary` at any depth, plus the texts of `x-afakt-audit`. Nobody has tried them.

A wrong selector is silent: the view skips the text and still succeeds. A test file for each view has to raise an alert.
