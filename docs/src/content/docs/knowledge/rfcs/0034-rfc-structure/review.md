---
type: RFC Page
title: Counting and reviewing RFCs
description: Word counting and review rules for RFCs, including drafts already in review.
x-afakt-id: 01mb98xtgcfn28vcjp51b3wtdh
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T18:41:43Z"
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Counting and reviewing RFCs

## What counts

**Proposed.** After stripping the opening front matter, count runs of Unicode letters and digits in the source. A run can continue through combining marks. Spaces and punctuation end a run. For example, `read-only` counts as two and `3000` as one. Count the whole body, including headings, tables, code blocks, comments, link text and destinations, image descriptions, and markup in `.mdx` files. Use front matter for metadata. Put any argument for the decision in the body.

Count locally authored text assets with the page that uses them. Include the source of a diagram, data example, or mockup, and any text assets it loads for this proposal. Count the source once per page and sum the page counts for the total. Count a diagram's source once, even if the page shows a generated image of it. For an image without source, transcribe its text in the body wherever the proposal uses it. The reviewer compares the text with the image. Keep shared design system components in their existing home and count the words authored for the mockup. Linking to supporting evidence leaves its words with that evidence. The RFC itself still has to state every claim and trade-off the operator needs.

## Supporting material

**Proposed.**

- **Research.** Put lasting technical comparisons next to the subject in `docs/src/content/docs/knowledge/engineering/architecture/`. For design tool research, use `design/docs/research/`, which contains the comparison of table engines.
- **Trial results.** Keep public results with the subject, as [the workload trials page](../../engineering/architecture/workloads/instance-trials.md) does. Link a report in the repository. If it lives elsewhere, summarize the setup, result, and limits needed to judge the proposal. Say when the report is unavailable for review. If the missing evidence could change the decision, ask for a repository-safe report or a repeatable trial before asking for approval.
- **Draft requirements.** Review them in a follow-up draft change under `docs/src/requirements/` using the [requirements procedure](../../processes/requirements-management/manage-requirements.md). After approval, link the resulting records to the RFC with `derived-from`.
- **Build steps.** Put them in the issue for the build and its [work item plan](../../engineering/architecture/work-management/workflows/work-item/plans.md). Keep any rollout constraint that affects approval in the RFC.
- **Lists of changes on main.** Put intended edits in that plan. For the changes made, use the build pull request's description and file diff.

Once approved, record lasting design in the subject's architecture, design, or process pages and its rules and requirements records. Use `derived-from` on the results. The operator can follow that relation to the decision and use the result's status to judge whether to rely on it.

## Order of decisions

**Proposed.** On the dependent overview, put the prerequisite overview's relative path in the `depends-on` list under `x-afakt-relations`. Both RFC types support the relation. Write the relation once. The labels are **Needs** on the dependent side and **Needed by** on the other. In **Decisions to make**, link the prerequisite and say which decision must come first and why. Put the order in the review request as well. Review can overlap. The operator waits until they approve each prerequisite or it reaches the retired status with a completed outcome. If the retired-target warning points to a rejected or withdrawn RFC, revise the proposal or link to its replacement. Break any circular dependency before requesting a decision. [Relations guide](../../engineering/guides/relations.md)

## The check and changeover

**Proposed.** Extend `docs/rfcs.test.mjs` (`//docs:rfcs_test`). It already walks the pages and finds their RFC folders. Count the `.md` and `.mdx` files under each folder, including nested pages. Resolve diagram, data, and mockup sources through the repository's local references and count them with the page. Require a page reference for each text asset in the RFC folder. Check the overview headings through the CUE outline in `docs/cue/rfc.cue`, as for Web UI RFCs. Use the test's JavaScript runner for counts across files.

On failure, show the RFC and affected path, with the count, cap, and excess. For an overview of 1,280 words, report the 1,000-word cap and ask the author to cut 280. Show all failures at once, including missing headings. Reviewers check the decision, the evidence summaries, and the text in images.

Read status from the overview's existing field for its RFC type. Apply the new checks to `wip` and `draft`. Skip the new checks for `approved` and `retired`, with the existing structural checks still in force. Status replaces a list of RFC numbers.

Run the checks on the draft before asking the operator to approve it. Record approval only after the operator rules on that version.

At the changeover, shorten or split every draft and work in progress that fails a new rule, or withdraw it. Bring drafts already on main into compliance in the same change that turns on the checks. Remove the previous drafting instructions then. Authors with open pull requests update their proposals before asking for a decision. If one is already in review without a decision, ask reviewers to use the revised version. Prior approvals stand, including those in open pull requests.

## What other projects do

**Proposed.** Use Python's advice to split proposals with more than one key idea as a test of scope. Follow the Kubernetes template by giving the problem and proposal their own sections, with detailed design further down. The limits in this RFC come from afakt's review budget. [Python Enhancement Proposal 1](https://peps.python.org/pep-0001/#start-with-an-idea-for-python) and [Kubernetes enhancement proposal template](https://github.com/kubernetes/enhancements/blob/f14d7a29aef265cbe175e3fc7108366015163004/keps/NNNN-kep-template/README.md#motivation)
