---
type: RFC
title: Trace requirements to tests
description: Proposes test tags that let afakt find what checks a requirement and tell reviewers when either side changes.
x-afakt-id: 01mb99svrmf0yrmyq8xfrhqhhy
x-afakt-label: RFC-0035
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [knowledge-base, requirements, testing]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trace requirements to tests

A reviewer needs to know which test to read when a requirement changes, and which requirement to read when a test changes. The checks listed in a [requirement](../../processes/requirements-management/manage-requirements.md) give reviewers no link to the individual tests.

## Decided

- Design tags in tests now. Only the storage of test run results waits for the server.
- A change to either side invalidates the pair until somebody confirms it.
- The brief for a reviewer or fixer automatically lists every affected pair.
- Any number of tests may tag the same check.

## Proposed

A pair links a test to a check of a requirement. Keep both hashes in one `afakt:verifies` comment above the test. A requirement-side hash alone misses edits to the test, and listing tests in the requirement would make edits to different tests compete for the same file. The command and site derive the reverse list from tags.

Follow recorded links from the requirement to its origin and the pages that describe it, then from each check to its tagged tests. Relations between records and pages use relative targets in `x-afakt-relations`. Show the missing steps. A page's existing paths may point readers to code. Code-level tags and rules for tracing changes to requirements are outside this RFC. The tag prefix leaves room for another word beside `afakt:verifies` for code.

Say a maker edits a tagged test. The check reports the pair and which side changed. After reading the requirement and test, the maker confirms the pair with a separate command. The reviewer sees it in the brief even after both hashes match.

The diff also shows deleted tests.

The hook prints the list without writing hashes. A requirement-only change can proceed even if it invalidates pairs. Untagged tests and changes without requirements stay outside the gate. Start with Go.

Coverage means that each required platform has a current pair. Passing evidence needs a recorded run on that platform for the confirmed versions. A skipped test doesn't count. A pass establishes only what the test exercised. [Verifications in work management](../../engineering/architecture/work-management/requirements.md#verifications)

The same `af` behavior applies on Linux, macOS, and Windows. Build after approval. As changes take effect, put the approved choices in the requirements procedure, the command reference, and the work management architecture. Then move the RFC to the archive.

## Pages

| Page | Covers |
| --- | --- |
| [Tags and checks](tags.md) | Test boundaries, hashes, platforms, and confirmation |
| [Changes and briefs](changes.md) | Commands, the hook, merge checks, and the build order |
| [Research and requirements](requirements.md) | The Git sample, related tools, and draft requirements |
