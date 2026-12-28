---
type: Guide
title: Releases and versioning
description: How to check that builds are reproducible.
x-afakt-id: 01mamgepeyfaevqb2vmq5a3rwh
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:47:38Z"
---

# Releases and versioning

The [release rules](../../../../../rules/engineering/releases-and-versioning.yaml) make each release point to one accepted commit. This page describes a check for one of them.

## Check that a build is reproducible

Build twice from the same commit, each time in an output base of its own. Then compare the assets in a Bazel test. A difference means that something other than the commit went into the build, which breaks `releases-and-versioning-002`.
