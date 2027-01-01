---
type: RFC Page
title: Changes and briefs
description: Proposes how commands report and confirm test links, how the merge gate finds removals, and what to build first.
x-afakt-id: 01mb99svrkev2836bydftg4ph0
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:52:39Z"
tags: [knowledge-base, requirements, testing]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Changes and briefs

**Proposed** throughout this page.

## Commands

| Command | Behavior |
| --- | --- |
| `af kb trace <requirement ID>` or `af kb trace --path <file>` | Follow recorded links in either direction. Show requirement status, checks, current and invalid pairs, paths and test names, and platform gaps. A requirement page on the site uses the same index for its commit. Say when a check has no tagged test. |
| `af kb confirm --path <file> --test <name> <requirement ID> <check name>` | After the caller reads both sides, update both hashes in that one existing tag. Refuse ambiguous or missing pairs and writes against a file or requirement that changed during confirmation. Leave staging to the caller. |
| `af kb check` | Add findings to the knowledge base linter for malformed, misplaced, or duplicate tags. Also report absent or retired targets and hash mismatches. Given a base and head, fail for an invalid pair when its test span or tag changed, or for a removal without acknowledgment. Report findings from requirement-only changes and let the changes proceed. |
| `af kb assemble` | Add a complete affected-pairs section to reviewer and fixer briefs from the same comparison as the check, including pairs whose hashes now match. |

Add `trace` and `confirm` to the allowed verbs in the [command standard's vocabulary](../../../../../rules/engineering/go/cli.yaml). Use structured reads and short write acknowledgments. Report an input that moved during confirmation with the shared exit class for concurrent changes. [Agent output rules](../../../../../rules/design/ux-cli-agent.yaml)

## Compare two trees

Read the tags from both sides of the diff. Match by requirement ID, check name, repository-relative path, and test name. Follow an unambiguous Git file rename.

Include all edits to requirement records. Mark which edits affect hash inputs. For tests and tags, include edits as well as moves, additions, and removals. Ignore shifts in line numbers due to unrelated edits. Include both commits and source locations with the reason for each row and its current validity. Sort the complete list by requirement ID, check, path, and test name. The same inputs and assembler version produce identical rows and citations.

A test's tag disappears with the test. Only the base tree shows the old link. Require a `Trace-Remove` Git trailer with the old path, test name, requirement ID, and check as a JSON array. Use it also when removing a tag from a surviving test. CI matches trailers in submitted commits to removals. An unmatched rename becomes a removal and an addition. The brief lists each removal with its acknowledgment, if any.

For a pull request, use its merge base with `main` and its submitted head. In the queue, compare current `main` with the candidate tree and read acknowledgments from the queued commits.

Suppose one pull request edits the sentence and another confirms an edited test against the old sentence. When the queue merges the requirement first, the test change fails with a requirement hash mismatch. In the other order the requirement-only candidate reports the invalid pair and can proceed. If the queue combines the changes, the test change rule applies.

## Local hook

Use pre-push. It sees the commits the maker sends, including deletions and confirmations after the first commit. Compare the pushed commits with the available local base. Run installed `af` with a deadline under five seconds. The hook reads only files and local Git objects. It prints pairs without confirming them. Bazel and network calls stay outside the hook. If `af` or the base is missing, print the reason and allow the push. Do the same at the deadline. CI checks with the full inputs. Time the hook with a cold cache before enabling it.

## Build order after approval

Each step adds at most 400 lines of code, including tests. Split a step before it exceeds that limit.

1. Parse Go tags and hash both sides. Cover two pairs for one check, either side changing, and CRLF.
2. List pairs and gaps in the read command. Include a fixture with one current pair, one invalid pair, and a platform gap.
3. Confirm one pair per call. The command edits one tag and refuses a concurrent change.
4. Compare Git trees and print affected pairs. Fixtures cover removals and a pair whose hashes the maker already updated.
5. Exercise both merge orders as part of adding the gate. Build the brief section in its own step and verify replay.
6. Integrate and time the pre-push report. Build the site's reverse list in a separate step.

Pilot on existing Go tests when someone already has a reason to read them. A bulk pass would create claims faster than reviewers could check them. After the pilot, add other languages one at a time with fixtures for their boundaries. When the server stores results, keep the commit, test identity, platform, outcome, and hashes with each result.
