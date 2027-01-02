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

For a ranked case, specify a query or assembly request, a permanent page ID, and a rank limit. For an empty case, specify a query that should return no pages. Give each case one of two states.

- **Required.** The current version meets the expectation. For a ranked case, the check fails if the candidate misses the page or ranks it below the limit. For an empty case, any returned page fails the check.
- **Known gap.** The current version misses the expectation. List the gap while the candidate still misses it. If the candidate meets it, fail the check. The failure identifies the case and tells the author to make it required in the same pull request. The check uses the same fixture pages and queries for both versions, so only a search code change can trigger this failure.

RFC 0025's replay recovered 29 of 189 missed pages at its recommended limit of five search hits per change and 40 of 189 at a limit of ten. Known gaps let the suite record misses from that baseline.

Suppose two pages required in the first three move to ranks nine and ten when eight ungraded pages move ahead of them. Both cases fail even though recall at ten stays the same.

An assembly case meets its rank limit when the page appears within that limit through either the walk or search. For the walk, count from one within the returned Binding or Index list, whichever holds the page. Binding holds requirements, constraints, security controls, and rules found as starting pages or by following outgoing `describes` and `superseded-by` relations. Retired and deprecated pages go to Index, along with every other page found. Each page appears once. For search, count from one in the final list of search hits. RFC 0025 removes pages found by the walk from the search results and drops search hits first under a size limit. A longer walk can change which search hits appear and at what rank.

## Report

Show the base and candidate side by side. Report case ranks and outcomes, and score the first ten distinct results for each query and query group. For assembly, score each returned list on its own. Recall is the fraction of known relevant pages returned. Precision divides relevant hits by the number of results returned. Grades 1 and 2 count as relevant. For normalized discounted cumulative gain, use grades 0, 1 and 2 as gains, discount by the base-two logarithm of rank plus one, and give ungraded pages zero at their returned ranks. Normalize against the best order of the judged pages. Report the share of returned pages that lack grades. Leave a metric blank when its denominator is zero.

With a small initial suite, one page can move a score by more than any sensible limit. The pull request author explains why a score drop is acceptable. The reviewer judges the explanation.

Keep the order that the command returns. Use permanent page IDs to break ties when ranking text results. Index Git blob text with line feed endings. Convert carriage return plus line feed in checkout fixtures to line feed and write repository-relative paths with forward slashes. Expect the same results on Linux, macOS, and Windows.

## Rollout

Once the test reaches `main`, CI runs it on Linux for every pull request. Build local text search in parallel and make it the default in briefs once the check reaches `main`. For changes to search, including ranking or result count changes, compare the base and candidate in the check report using the same cases.

## Maintenance

When a reviewer adds a missing page to a brief or someone finds a retrieval fault, the agent session that looks after the knowledge base adds a case. A case for new behavior enters as a known gap before the change that fulfills it. Review changes to cases, labels, and limits in separate pull requests, including any move from required to known gap. When a candidate meets a known gap's expectation, the check fails until the author makes the case required in the same pull request. That change takes one line.

Keep the fixture and scoring method in afakt. After approval, document the process in `docs/src/content/docs/knowledge/processes/knowledge-management/evaluate-knowledge-base-search.md`.
