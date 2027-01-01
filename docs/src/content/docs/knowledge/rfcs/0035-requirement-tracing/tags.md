---
type: RFC Page
title: Tags and checks
description: Defines the test comment, what each hash covers, and which platforms have current links.
x-afakt-id: 01mb99svrmeqrv3cbkn7my43nq
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [requirements, testing]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tags and checks

**Proposed** throughout this page.

## One comment per pair

```text
afakt:verifies <requirement ID> <check name> <requirement hash> <test hash>
```

Use the permanent requirement ID and the check name from `x-afakt-verification`. The check must have method `test`. Keep one line per pair. A test for two checks gets two adjacent tags. In Go, put a `//afakt:verifies` directive directly above the function. Use `//` in TypeScript and JavaScript and `#` in Python and shell. A tag must be a line comment in the specified position. Refuse duplicates and tags with missing fields. The first release uses this form.

Use lowercase, full SHA-256 for both hashes. Encode the requirement fields as a fixed-order array of the sentence parts (`where`, `while`, `when`, `if`, `system`, `shall`) followed by the selected check's name, method, level, platforms, and `shows`. Use compact UTF-8 JSON with fixed escaping. Encode absent optional fields as null, except an omitted platform list means all three. Sort platforms. YAML layout, other checks, and status fall outside this hash.

Hash the UTF-8 span of the test after removing any tag lines. Normalize CRLF to LF on every platform. Keep the other bytes, including indentation, comments, literals, and punctuation. Edits to imports can affect behavior outside this span. A path or build constraint can change where the test runs. Show changes in location or known platforms even when the test hash matches.

## Test boundaries

| Language | Proposed unit |
| --- | --- |
| Go, first version | Parse a top-level Go test declaration in a `_test.go` file. Take the bytes from `func` through the closing brace. Table rows and nested tests belong to their enclosing function. |
| TypeScript and JavaScript | Parse the full `test` or `it` call statement, including a supported parameterized call and its callback. Attach inside a suite directly above the call. Flag registrations that the parser can't resolve. |
| Python | Parse the complete test function or method, from its first decorator through its last body line. Attach above the decorator or definition. Parameter cases share the function. |
| Shell | For a script run as one test, take the whole file and place tags in its leading comments after any interpreter line. For a runner with named cases, parse the whole named case and attach directly above it. |
| Script with companion files | Put the tag in the entry script's leading comments. It initially covers that file. A later version can hash an explicit list of companion files with the entry script. |

Start with Go, where one parser provides the boundaries. Flag unsupported placements. Shared helpers and test data can change without invalidating a pair. Show that limit during the pilot. If it hides changes reviewers need, try including fixtures and companion scripts that the test target lists. Hash their sorted paths and contents and count the pairs each input affects before adopting it. A general dependency walk would bring in unrelated edits.

## Current pairs and coverage

A pair is current when both hashes match and its check still exists on a live requirement. Confirm each pair independently. For each platform in `platforms`, the check needs at least one current pair whose test can run there. Show every stale pair. Read the operating system suffix and build constraints from the file, plus restrictions from the test target. Mark uncertain eligibility as unknown. List each uncovered platform as a gap. A Linux-only test leaves gaps for macOS and Windows when the check expects all three. A test can still skip on a platform where it can run.

A maker may confirm their own pair after reading both sides. They claim that the test exercises the check for the current sentence. The independent reviewer still judges the claim for the submitted head. Each sentence change returns the requirement to `draft`. An agent who didn't write it approves it under [Manage requirements](../../processes/requirements-management/manage-requirements.md). A draft can have current pairs. Approval can't make a stale hash current.
