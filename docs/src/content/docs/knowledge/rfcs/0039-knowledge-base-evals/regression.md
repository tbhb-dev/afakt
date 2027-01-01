---
type: RFC Page
title: Search regression check
description: Specifies offline regression cases, their failure conditions, and how to report and maintain them.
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

**Proposed.** Use a deterministic Go test in Bazel with a public fixture and pinned queries. Exercise the query and assembly code in the released `af`. On `main` today, test field filters, exact IDs, empty results, and assembly's relation walk from known seeds. Queries in ordinary language, text ranking, and search within assembly wait for the search code from RFC 0025. Run without a network, model, or live index. Pin the fixture and settings. For assembly, keep inputs fixed across versions and require each version to reproduce its own manifest.

Each case names required pages by permanent ID and gives each a rank limit, such as the first three or first ten. The test fails when a required page falls outside its limit or a case marked empty returns a page. Turn every fixed retrieval fault and every page a reviewer had to add to a brief into a case with such an expectation.

For example, eight ungraded pages can move ahead of two relevant pages, leaving both at ranks nine and ten and recall at ten unchanged. If the case requires those pages in the first three, both miss their limit and the gate fails.

For search in assembly, score the ranked list of search hits on its own. RFC 0025 places those hits after the relation walk. The length of the walk has no effect on the search ranks.

## Report

For each case and query group, show the base and candidate scores over the first ten distinct results. Recall is the fraction of known relevant pages returned. Precision divides relevant hits by the number of results returned. Grades 1 and 2 count as relevant. For normalized discounted cumulative gain, use grade values 0, 1 and 2 as gains, discount them by the base-two logarithm of rank plus one, and treat ungraded pages as zero at their returned ranks. Normalize against the best order from the judged pages for that case. Report the share of returned pages that lack grades. Leave a metric blank when its denominator is zero.

With a small initial suite, one page can move a score by more than any sensible limit. The pull request author explains why a score drop is acceptable. The reviewer judges the explanation.

Keep the order that the command returns. Use permanent page IDs to break ties when ranking text results. Index Git blob text with line feed endings. Convert carriage return plus line feed in checkout fixtures to line feed and write repository-relative paths with forward slashes. Expect the same results on Linux, macOS, and Windows.

## Rollout

Once the test is on `main`, CI runs it on every pull request, including small fixes. Changes that preserve the results pass. Attach the base and candidate reports to each search change using the same cases, and add cases for new search behavior as it becomes available.

## Maintenance

Keep cases, labels, and limits under review in their own pull requests. The run that built the search change can report a missing case. Other agents write and review the case change through the usual pull request process, without involving the operator. Keep the fixture and scoring method in afakt. A later, broader program can hold back private cases once it has separate access for the agents that use them. Today agents sharing an account could read the cases.
