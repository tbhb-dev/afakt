---
type: RFC Page
title: Search regression check
description: Specifies pinned cases, offline scores, failure limits, and ownership of the comparison rule.
x-afakt-id: 01mb9qg6m9fbg9v335rcxkzy4p
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:56:00Z"
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Search regression check

## Offline test

**Proposed.** Run a deterministic Go test in Bazel on each change to search. Exercise the production indexing, lookup, and ranking entry points using a public fixture and pinned queries. Run locally without network, a model, or live index data. If a search method calls an external service, replay its frozen inputs at the service boundary so the test still exercises how afakt uses them. Record the build, corpus, fixture, and settings for both versions. For an assembly case, leave all assembly inputs fixed except the search code under comparison and preserve reproducibility of each version's manifest.

**Proposed.** Keep separate groups for exact terms, field filters, questions in ordinary language, and replays of work where assembly missed pages. Include required results from fixed bugs and cases that should return nothing. Intake new candidates when a reviewer needs a page that the brief missed. For each case, pool the leading results of the methods under comparison and any known relevant pages. Deduplicate by permanent page ID and get blind judgments. A relevance grade of 1 or 2 counts as relevant.

**Proposed.** Score the first ten distinct results. Average query scores within each group. Give each query equal weight. The test reports these measures and uses the first three for the gate.

| Measure | What it checks | Allowed drop from the accepted score |
| --- | --- | --- |
| Recall at 10 | Fraction of judged relevant pages returned in the first ten. | 0.01 |
| Precision-weighted F-score at 10 | Uses precision and recall with beta equal to 0.5. Precision counts judged relevant hits per ten slots. | 0.01 |
| Condensed normalized discounted cumulative gain at 10 | Removes ungraded results before taking ten ranks. Rank discounts give earlier hits more weight, and relevance grades distinguish useful from governing pages. The ideal order uses all judged pages for the query. | 0.005 |
| Raw precision and ungraded share at 10 | Shows noise and how much of the returned list awaits a grade. | Report only |

**Proposed.** Count an ungraded hit against precision, including in the F-score. It goes into a queue for grading and stays out of condensed ranking. A group with more than 20% of its returned top-ten hits ungraded warns so the maintainer can grade those pages first. Where a query has no known relevant pages, use an explicit expectation that it returns nothing if the maintainer confirms the result should be empty. Cases with incomplete labels and no positive judgment wait for grading before they can set a recall or ranking limit.

**Proposed.** Fail if any group drops below its accepted score by more than the allowed drop, a required result leaves the top ten, or a confirmed empty case returns a result. Report the score, limit, and affected cases. Use a stable order for ties by permanent ID. Use Git blob text with line feed endings for indexing. Convert carriage return plus line feed to line feed when reading fixtures from a checkout, and convert native path separators to forward slashes in repository-relative paths. Expect the same results on Linux, macOS, and Windows.

## Cases and ownership

**Proposed.** Pin each replay to the last commit before the original change. Use an isolated checkout with the pre-change knowledge pages and the materials needed for the task, such as a patch under review. Keep later history, remotes, original review comments, answer keys, and grading data out of that workspace. Disable tools that could fetch the published answer and give the agent no access to public repository pages. Use private or rewritten cases when knowledge of the published fix could bias the result. Store page labels by `x-afakt-id`. Keep at least a third of agent cases held back from tuning, including both faulty and clean cases. The maintainer opens that set only for an evaluation after tuning.

**Proposed.** Give search authors access to the public test and the failures on tuning cases. They can also read summary reports. An independent evaluation maintainer sets the cases and rubric and approves changes to labels and limits. Update them in a separate reviewed change, with evidence for any new limits. A search change passes against the controls it started with. Graders work independently and see the task and evidence without setup labels, tool records that reveal the setup, or each other's judgments. Label grades from a model as model judgments.

**Proposed.** Store full agent outputs, grading evidence, private cases, and the held-back set in a private evaluation repository. Keep the public fixture, test, scoring method, and reviewed limits in afakt. Publish summaries with the versions compared, counts by task group, paired differences and uncertainty, and the smallest gap the comparison could detect. Keep private case IDs, content, and raw outputs out of public reports.

## Rule and rollout

**Proposed rule.** Before merging a change to how the knowledge base finds or shows results, compare it with the current version on the same cases. Apply the rule to indexing, filtering, ranking, assembly, and any presentation that changes what someone can learn from the results. Attach the base and candidate scores to the pull request and use the accepted limits for the merge check. For changes to presentation, check the results a user sees on the same inputs too. A small fix qualifies for exemption when the reviewer can establish that it preserves result selection, order, and meaning, such as a typo in help text. Record the reason in the pull request. Put the rule under engineering rules and the procedure in knowledge management after approval.

**Proposed rollout.** Keep each step within 400 added lines of code.

1. Prepare pinned fixtures and check page IDs and labels. Run the grading pilot on existing artifacts and settle the rubric before accepting judgments.
2. Score the fixture through existing lookup. Add the accepted limits, mandatory results, and CI failure report before using them to judge a search change.
3. Add isolated case replay and blind grading packets in separate steps. Run the repeat pilot, then use its results to inform a later proposal.

These are controls on how afakt changes. This RFC proposes an engineering rule and a process.
