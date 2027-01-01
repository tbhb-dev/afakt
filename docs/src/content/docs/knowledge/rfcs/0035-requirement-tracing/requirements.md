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

The sample uses 200 merged pull requests from local Git history on `main`, starting at `3c5fca89d` and ending at `d4338b986`. Walk the first-parent log, selecting conventional merge subjects and squash subjects ending in a pull request number. Compare each entry with its first parent using Git's rename detection. Parse changed `_test.go` files with Go's parser. Match existing top-level `Test` functions by package and name in each file pair. Added or deleted functions, undetected moves, and edits to signatures or other files fall outside the body count.

Compare bytes from opening to closing brace, then compare Go scanner tokens without comments or whitespace. Preserve token spellings and semicolon positions in the sequence. For 97 of 200 pull requests, an existing body changed. The raw comparison counted 552 edits to existing bodies. The token comparison counted 551 across the same 97 pull requests.

| Bodies changed per pull request | Pull requests, raw | Pull requests, tokens |
| --- | --- | --- |
| 0 | 103 | 103 |
| 1 | 24 | 24 |
| 2 | 20 | 21 |
| 3 | 12 | 11 |
| 4 | 9 | 9 |
| 5 | 4 | 4 |
| 6 | 5 | 5 |
| 7 | 1 | 1 |
| 8 | 3 | 3 |
| 9 | 4 | 4 |
| 11 | 2 | 2 |
| 12 | 2 | 2 |
| 14 | 1 | 1 |
| 15 | 2 | 2 |
| 16 | 2 | 2 |
| 20 | 1 | 1 |
| 21 | 1 | 1 |
| 24 | 1 | 1 |
| 31 | 1 | 1 |
| 40 | 1 | 1 |
| 41 | 1 | 1 |

**Proposed.** Keep the Go declaration bytes with normalized line endings for the pilot. Dropping formatting and comments would have saved one body review in the sample, which leaves open whether edits with changed tokens were harmless. Editing a test with four tags can invalidate four pairs. Time how long people read before confirming. If reviewers frequently confirm edits that preserve what the test checks, try token hashing for Go and compare missed changes and review time before switching.

## Similar tools

- Doorstop stores a parent fingerprint on the child link and reports the link as suspect on a mismatch. Its `clear` command can refresh specific links. **Proposed.** Confirm one pair per call. Store a fingerprint for each end so either end can invalidate it. [Doorstop validation guide](https://doorstop.readthedocs.io/en/latest/cli/validation.html#clear-suspect-links)
- StrictDoc uses markers in source files to link functions and other language-specific spans. The guide covers a view of test coverage and omits what happens to a link when a test changes. **Proposed.** Use a source marker with a scope for each language. Show stale links and coverage gaps. [StrictDoc user guide](https://strictdoc.readthedocs.io/en/stable/stable/docs/strictdoc_01_user_guide.sdoc.html#SECTION-TRACEABILITY-REQS-TO-SOURCE-CODE)

## Draft requirements

**Proposed.** The subject is the knowledge base in `af`. These rows are text for review. Each check in the last column describes a product test. All three operating systems apply.

| Requirement | Comes from | What shows it |
| --- | --- | --- |
| When asked for a requirement's trace, the knowledge base `shall` return its recorded origins, describing pages, and tests by check, with gaps marked. | Agents have what they need | A fixture finds a test from its requirement and the requirement from the test file. It marks an uncovered platform. |
| When a requirement sentence, verification check, or tagged test changes, the knowledge base `shall` report the affected pair as invalid until confirmed. | Finished work is right | Edit each input separately. Confirm one of two pairs and observe that only that pair becomes current. |
| If a change edits a tagged test with invalid hashes or removes a pair without acknowledgment, the knowledge base `shall` refuse the change check for that pair. | Finished work is right | A requirement-only change reports an invalid pair. A stale test edit and an unacknowledged deletion each fail. A confirmed test edit and an acknowledged removal each pass. |
| When assembling a reviewer or fixer brief, the knowledge base `shall` list every pair whose requirement, test, or tag changed. | Agents have what they need | A comparison lists a confirmed edit and a deletion with source locations, and a second assembly gives identical rows. |
