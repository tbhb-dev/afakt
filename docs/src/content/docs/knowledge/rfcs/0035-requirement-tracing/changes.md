---
type: RFC Page
title: Changes and briefs
description: Proposes how commands report and confirm test links, what the merge gate blocks, and what to build first.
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

## Commands and repair

| Interface | Behavior |
| --- | --- |
| `af kb trace <requirement ID>` or `af kb trace --path <file>` | Follow links in either direction. Show recorded origins, describing pages, requirement status, check names, test paths and names, current and unconfirmed pairs, and platform gaps. Say when a check has no tagged test. |
| `af kb confirm --path <file> --test <name> <requirement ID> <check name>` | After the caller reads both sides, write both hashes for one pair. Insert the first tag or refresh the existing one and say which happened. Refuse an ambiguous test, an ineligible target, or a write if either side changed during confirmation. Leave staging to the caller. |
| `af kb check` | Report malformed, misplaced, and duplicate tags, missing or retired requirements, missing checks, and hash mismatches. A single-tree check reports these as advice, including on `main` and in `//docs:kb_check_test`. With a base and head, also apply the trace gate below. Existing knowledge base checks still apply. |
| Requirement page | Use the trace index for the page's commit to show unconfirmed pairs alongside current ones. Give the affected test and the reason each pair is unconfirmed. |

The author of a requirement change must resolve each pair the edit leaves unconfirmed or hand it to the test's maintainer. Read both sides before confirming. Update the test if the check changed. If the author retires the requirement, check whether to remove the tag or link the test to a live check.

## Compare two trees

Read both trees and match pairs by requirement ID, check name, path, and test name. Follow unambiguous file renames. Include every pair affected by edits to the requirement, test, or tag, as well as additions, moves, and removals. Distinguish requirement edits that leave the hash inputs unchanged. Ignore line shifts from unrelated edits. Include both commits, available source locations, the change reason, and pair state. Sort by requirement ID, check name, path, and test name.

`af kb check --base <commit> --head <commit>` fails the trace gate only if a test in the head has an unconfirmed pair and its declaration differs from the base or is new. A renamed and edited test with its old tag fails, as does a new test with a mismatching tag. A requirement-only edit, untagged test, or removed pair by itself never blocks. The base tree identifies a removed pair even when the maker deletes the whole test. Print removals in the check and brief for independent review.

In the CI **Check docs and prose** job, use the commit CI tests for the pull request and its first parent. For a merge group, use its candidate head and the base SHA from the merge-group event. The workflow already supplies that base as `BASE_SHA`. The gate uses those fixed commits even if `main` moves.

### Merge order

One pull request edits the requirement. Another confirms an edited test against the old requirement. If the requirement changed on `main`, the test maker merges `main` before confirming so the queue accepts the pair.

| Queue order | Outcome |
| --- | --- |
| Requirement first | The test candidate edits the declaration and its tag has the old requirement hash. The gate fails. |
| Test first | The next group starts with the confirmed test in its base. Since the requirement change leaves the declaration intact, the gate reports the unconfirmed pair and passes. |
| Both in one group against the earlier base | The candidate edits the test and the hashes disagree. The gate fails. |

## Briefs and local hook

`af kb assemble` takes `--file`, `--id`, and `--at` today. Add paired `--base` and `--head` inputs that work without `--file` or `--id`. When building a reviewer or fixer brief, pass the commits from the trace gate. The output includes the reasons and citations for every affected pair, including confirmed and removed pairs. Repeating those inputs with the same assembler version yields identical rows.

The pre-push hook reports the comparison for pushed commits using local Git objects. On a branch's first push, use its merge base with local `main` as the base. Confirmation is the maker's job. If the comparison can't finish, allow the push and print the reason. That includes a missing `af`, a missing base, or a timeout. CI checks with the full inputs.

## Build order after approval

1. Add parsing, hashing, and confirmation for Go test authors, including first tags. Handle the new tag fields in the spelling check. Replace or remove all seven existing test comments that name requirements. Keep one tag format.
2. Requirement owners get `af kb trace` and the page's list of tests, including unconfirmed pairs and platform gaps.
3. Makers use the `af kb check` findings and two-tree report. Add the gate to the CI docs job and verify both merge orders. The gate step fetches the base commit after the job checks out only the head.
4. Pass both commits to `af kb assemble` for reviewer and fixer briefs. Verify identical rows on replay, including confirmed edits and removals.
5. Makers get the pre-push report. Time it with a cold cache before the Go pilot. Try another language after the pilot.
