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

**Decided.** Only Markdown files count toward the word limits.

**Proposed.** Strip the opening front matter from each `.md` or `.mdx` file in the RFC folder and count runs of Unicode letters and decimal digits, including their combining marks. Count the whole body as written, including headings, code, comments, links, and markup. Spaces and punctuation end a run, so `read-only` counts as two and `3000` as one.

**Proposed.** The reviewer judges whether the author moved an argument outside the word count into a diagram, a data file, or a mockup.

## Supporting material

**Proposed.**

- **Research.** Put lasting technical comparisons next to the subject in `docs/src/content/docs/knowledge/engineering/architecture/`. For design tool research, use `design/docs/research/`, which contains the comparison of table engines.
- **Trial results.** Keep public results with the subject, as [the workload trials page](../../engineering/architecture/workloads/instance-trials.md) does. Link a report in the repository. If it lives elsewhere, summarize the setup, result, and limits needed to judge the proposal. Say when the report is unavailable for review. If the missing evidence could change the decision, ask for a repository-safe report or a repeatable trial before asking for approval.
- **Draft requirements.** Review them in a follow-up draft change under `docs/src/requirements/` using the [requirements procedure](../../processes/requirements-management/manage-requirements.md). After approval, link the resulting records to the RFC with `derived-from`.
- **Build steps and file lists.** Put the steps and intended edits in the issue for the build. Keep any rollout constraint that affects approval in the RFC. For the changes made, use the build pull request's description and file diff.

Once approved, record lasting design in the subject's architecture, design, or process pages and its rules and requirements records. Use `derived-from` on the results. The operator can follow that relation to the decision and use the result's status to judge whether to rely on it.

## Order of decisions

**Proposed.** In **Decisions to make**, identify the prerequisite in text and say which decision must come first and why. If the prerequisite is still in an open pull request, validation fails until the target exists on `main`. After it merges, put its overview's relative path in the dependent overview's `depends-on` list under `x-afakt-relations`. Both RFC types support the relation. State the order in the review request too. Review can overlap. The operator waits until they approve each prerequisite or its status shows that it retired as completed. If the operator rejects a prerequisite or its author withdraws it, revise the proposal or identify a replacement. Break any circular dependency before requesting a decision. [Relations guide](../../engineering/guides/relations.md)

## The check and changeover

**Proposed.** Require the overview headings in the CUE outline in `docs/cue/rfc.cue`, where the knowledge base already checks the Web UI RFC headings. Extend the existing `//docs:rfcs_test` in `docs/rfcs.test.mjs` for all four counts. It already walks the pages and finds their RFC folders. Count each page once and add its words to the folder total.

Report affected paths and missing headings. For each exceeded limit, show the count, cap, and how much to cut.

Apply the new checks to RFC 0034 and later at every status. This includes RFCs that first appear on `main` as approved and later edits to approved RFCs. For earlier RFCs, read the status from the overview's field for its type and apply the new checks to `wip` and `draft`. The existing structural checks continue to cover every RFC. Run the checks on the draft before asking the operator to approve it. Record approval only after the operator rules on that version.

At the changeover, shorten, split, or withdraw drafts and works in progress on `main` that fail the new rules in the same change that turns on the checks. Replace the previous drafting instructions then. Authors with open pull requests update proposals covered by the new rules before asking for a decision and point reviewers to the revised version. Earlier approved RFCs keep their form.

Authors and reviewers judge whether the RFC covers one decision and the overview gives the operator enough to rule.

## What other projects do

**Proposed.** Use Python's advice to split proposals with more than one key idea as a test of scope. Follow the Kubernetes template by giving the problem and proposal their own sections, with detailed design further down. Reading time is the basis for the limits. [Python Enhancement Proposal 1](https://peps.python.org/pep-0001/#start-with-an-idea-for-python) and [Kubernetes enhancement proposal template](https://github.com/kubernetes/enhancements/blob/f14d7a29aef265cbe175e3fc7108366015163004/keps/NNNN-kep-template/README.md#motivation)
