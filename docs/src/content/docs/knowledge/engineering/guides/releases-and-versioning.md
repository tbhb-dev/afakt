---
type: Guide
title: Releases and versioning
description: How to check that builds are reproducible, and how to read the output of version-check.
x-afakt-id: 01mamgepeyfaevqb2vmq5a3rwh
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:18:00Z"
---

# Releases and versioning

The [release rules](../../../../../rules/engineering/releases-and-versioning.yaml) make each release point to one accepted commit. This page describes two checks for them.

## Check that a build is reproducible

Build twice from the same commit, each time in an output base of its own. Then compare the assets in a Bazel test. A difference means that something other than the commit went into the build, which breaks `releases-and-versioning-002`.

## Compare the hosts with a release

Run `version-check --expect <commit>` after each release, as `releases-and-versioning-008` asks. The command comes from outside this repository. It only reads the hosts, so you can run it at any time.

| Exit status | Meaning |
| --- | --- |
| 0 | Every host is `ok`. |
| 1 | A host is stale or unknown. |
| 2 | The command line has an error. |
| 3 | The command can't reach a host, and the others aren't stale. |

A host that isn't `ok` needs an open task or a hold.
