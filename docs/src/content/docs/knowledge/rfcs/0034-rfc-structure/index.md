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

Long overviews slow review. When an RFC bundles independent changes, the operator must accept or reject the bundle. On `main`, the workload trust boundary RFC exceeds the proposed total and page limits. The open draft on deployments fits the proposed total on one page, but that page comes close to tripling the proposed overview limit. Both need a different cut.

## Proposal

**Decided.** An RFC has one topic. Cap the page count. Cap words for the RFC as a whole, with separate caps for the overview and for any other page.

**Proposed.** Put the decision in one sentence. For each major part, the author and reviewer ask whether the operator could reasonably accept that part and decline the rest, even if the parts share a release or one must come first. If so, split them and state which proposal comes first. Split a proposal for new search behavior and a proposal for how to measure search quality. Keep a command's output and its exit status together when they specify the result of the same action.

**Proposed.** Use these limits for both `RFC` and `Web UI RFC`. The reading times assume 200 words per minute and leave out time spent weighing the design.

- **3,000 words in total.** About 15 minutes for a full reading. This prevents short pages from adding up to a long review.
- **1,000 words in the overview.** About five minutes to understand the choice and why the author recommends it.
- **1,500 words on each other page.** About seven and a half minutes for a focused question that needs more detail.
- **Four pages.** With the overview taking one page, the reader has at most three places to look for detail. Count every `.md` and `.mdx` file in the folder, even if the sidebar hides it.

**Proposed.** An RFC overview needs three level-two sections. **Problem** says what happens today and who it affects. **Proposal** explains the change, its consequences, and the basis for the recommendation. **Decisions to make** states the question and recommends an answer from the options. Include the trade-offs and uncertainties that could change the answer. The operator should be able to rule from this page alone. A Web UI RFC keeps its existing required sections and mockups and applies the same test to its overview.

**Proposed.** Keep decision-changing findings in the RFC. Put full research, trial reports, draft requirements, build steps, and file inventories in the [places listed on the review page](review.md#supporting-material). After approval, move lasting content into the pages and records for its subject and link those results back to the RFC.

**Proposed.** When an RFC needs another decision first, link to the prerequisite with `depends-on` and explain in the overview what waits. The operator reviews the prerequisite first. Its status shows whether the dependent proposal can go ahead.

**Proposed.** Check the structure and limits automatically. Authors and reviewers judge whether the RFC makes one decision and puts enough of it in the overview. Use the new rules for all unapproved RFCs, including those in review. Preserve the approved and retired RFCs. The limits apply without exceptions to RFCs awaiting approval. The [review page](review.md) defines the count and the changeover.

## Decisions to make

**Proposed.** Approve the structure, limits, and changeover as one rule for RFCs, or send the proposal back with the part that needs revision. Approve. A five-minute overview leaves room to explain a choice, and a 15-minute budget for the whole RFC leaves room for the details that could change it. The changeover asks authors of open drafts to do the work before the operator decides.
