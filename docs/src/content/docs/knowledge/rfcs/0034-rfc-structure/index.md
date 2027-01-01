---
type: RFC
title: RFC structure
description: One decision per RFC, with a five-minute overview and limits on the rest of the proposal.
x-afakt-id: 01mb98xtgceyxajsnc7k4y7kg3
x-afakt-label: RFC-0034
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T18:41:43Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# RFC structure

## Problem

Long overviews slow review. When an RFC bundles independent changes, the operator must accept or reject the bundle.

A count of the Markdown on `main` found that nearly every approved RFC exceeds at least one proposed limit. RFC 0013, Server screen, is the only approved RFC there that fits. Earlier approvals stand. Under the proposal, new designs as large as those that exceed the limits need more than one RFC. RFC 0004 (Server on Kubernetes) and RFC 0021 (Fault and alarm definitions) are both drafts on `main` and need to get shorter or split before the operator decides.

## Proposal

**Decided.** An RFC has one topic and a hard page limit. Count only Markdown toward the word limits for the whole RFC, the overview, and each other page.

**Proposed.** Put the decision in one sentence. For each major part, the author and reviewer ask whether the operator could reasonably accept that part and decline the rest, even if the parts share a release or one must come first. If so, split them and state which proposal comes first. Split a proposal for new search behavior and a proposal for how to measure search quality. Keep a command's output and its exit status together when they specify the result of the same action.

**Proposed.** Apply the four limits below to both `RFC` and `Web UI RFC`. Count every `.md` and `.mdx` file in the RFC folder, including nested pages and pages hidden from the sidebar. The numerical caps use reading time as their only evidence. The estimates assume 200 words per minute and exclude time spent weighing the design. If authors split one decision to fit, revisit the limits.

**Proposed.** An RFC overview needs three level-two sections. **Problem** says what happens today and who it affects. **Proposal** explains the change, its consequences, and the basis for the recommendation. **Decisions to make** states the question and recommends an answer from the options. Include the trade-offs and uncertainties that could change the answer. The operator should be able to rule from this page alone. A Web UI RFC keeps its existing required sections and mockups and applies the same test to its overview.

**Proposed.** Keep decision-changing findings in the RFC. Put full research, trial reports, draft requirements, build steps, and file inventories in the [places listed on the review page](review.md#supporting-material). After approval, move lasting content into the pages and records for its subject and link those results back to the RFC.

**Proposed.** When an RFC needs another decision first, identify the prerequisite in the overview and explain what waits. Add `depends-on` once the prerequisite is on `main`. The operator decides the prerequisite first.

**Proposed.** Check the structure and limits automatically. Apply them to RFC 0034 and later in every status, including when the pull request that adds an RFC records its approval. For earlier RFCs, apply them while the RFC is `wip` or `draft`. The [review page](review.md) defines the count and the changeover.

## Decisions to make

**Proposed.** Adopt these choices together as one rule. Each makes the limits work in review. The operator can change any number without sending back the rest of the RFC.

| Choice | Recommendation | Strongest reason against |
| --- | --- | --- |
| Test for one topic | Split when the operator could accept a major part and decline the rest. | Separate approvals can obscure how related parts work together. |
| Whole RFC | Cap at 3,000 words so a full reading takes about 15 minutes. | Trade-offs that need worked examples may exceed the cap. |
| Overview | Cap at 1,000 words so the operator can understand the choice in about five minutes. | A compact overview may leave out context the operator needs. |
| Each other page | Cap at 1,500 words so a reader can cover one question in about seven and a half minutes. | Evidence for one question may have to span pages. |
| Pages | Cap at four so the reader has at most three places to look for detail. | Short pages with distinct subjects can be easier to scan than long pages. |
| Overview sections | Require **Problem**, **Proposal**, and **Decisions to make** so the operator can rule from the overview. | A small RFC may repeat itself to fill all three sections. |
| Changeover | Apply the rules to existing drafts and work in progress, and check RFC 0034 onward in every status. | Authors already in review must revise their drafts, and later edits to approved RFCs must still fit. |
