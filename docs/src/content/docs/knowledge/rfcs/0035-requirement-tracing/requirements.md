---
type: RFC Page
title: Research and requirements
description: Records the Go test edit sample, related traceability tools, and the proposed requirements for the knowledge base.
x-afakt-id: 01mb99svrmf759ajj6n7pjt698
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [requirements, research, testing]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Research and requirements

## Go test edits

The sample covers 200 merged pull requests on the first-parent history of `main`, from `3c5fca89d` back through `d4338b986`. Use Git's rename detection. For each changed Go test file, match existing top-level tests by package and function name against the first parent, then compare their bodies. New and deleted functions, undetected moves, and edits outside the body don't count.

| Existing bodies changed per pull request | Pull requests |
| --- | ---: |
| 0 | 103 |
| 1 to 3 | 56 |
| 4 to 10 | 26 |
| 11 to 41 | 15 |

The raw comparison found 552 body edits in 97 pull requests. Comparing Go tokens without comments or whitespace found 551 edits in the same 97. **Proposed.** Use declaration bytes with normalized line endings in the pilot. Token comparison would have avoided one body review. How often token edits preserve a test's meaning remains open.

## Existing comments

Locations of the requirement comments on `main`

| Go tests | Lines |
| --- | --- |
| Guest HTTP link | 995 |
| Workload boot files | 205 |
| Linux guest agent link | 420 |
| macOS workload boot | 300, 345 |
| Guest certificate checks | 197, 252 |

**Proposed.** Read both sides, replace each comment with a tag if the test exercises a named check, and remove it otherwise. Remove the old link comment in either case.

## Similar tools

- Doorstop stores a parent fingerprint on a link and reports a mismatch as suspect. Its `clear` command can refresh specific links. **Proposed.** Confirm one pair per call and store a hash for each direction. [Doorstop validation guide](https://doorstop.readthedocs.io/en/latest/cli/validation.html#clear-suspect-links)
- StrictDoc uses source markers to link requirements to functions and other spans. **Proposed.** Give tags a language-specific scope and show unconfirmed pairs alongside coverage gaps. [StrictDoc user guide](https://strictdoc.readthedocs.io/en/stable/stable/docs/strictdoc_01_user_guide.sdoc.html#SECTION-TRACEABILITY-REQS-TO-SOURCE-CODE)

## Draft requirements

**Proposed.** Each row describes the knowledge base in `af` on Linux, macOS, and Windows.

| Requirement | What shows it |
| --- | --- |
| When asked for a requirement's trace, the knowledge base `shall` return its recorded origins, describing pages, and tests by check, with gaps marked. | A fixture traces in both directions and marks one uncovered platform. |
| When a requirement sentence, verification check, or tagged test changes within its hash inputs, the knowledge base `shall` report the pair as unconfirmed until confirmed. | Edit each input separately. Confirm one of two pairs and see only that pair become current. |
| If a new or changed test has an unconfirmed pair, the knowledge base `shall` fail the trace gate. | Edit a test and keep its old tag, then try again with a rename. Add a new test with a mismatching tag. All three fail. The confirmed edit, a requirement-only edit, and a removal pass. A single-tree check reports unconfirmed pairs and missing targets as advice. |
| When assembling a reviewer or fixer brief, the knowledge base `shall` list every pair whose requirement, test, or tag changed. | The brief includes a confirmed edit and a removal with source locations. Repeating the comparison yields identical rows. |
