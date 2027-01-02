---
type: RFC
title: Standard changes
description: Proposes that a common kind of change gets a procedure page and a workflow that writes its steps. After the operator's yes, those steps run without a review.
x-afakt-id: 01mb2nb61nffjtgx7dkyt9yvzx
x-afakt-label: RFC-0017
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:08:23Z"
tags: [change-management, workflows]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Standard changes

## Problem

Routine procedures specify when a change can skip review, but the design leaves three gaps for the agents who prepare changes and the operator who approves them:

- The procedure leaves the allowed inputs and the size of a change unspecified.
- An agent has to look up values that depend on the current targets, such as the version to go back to.
- The change records which procedure it follows and leaves out which version it used.

afakt has yet to build routine procedures or their proposed replacement.

## Proposal

Replace routine procedures with **standard changes**. Each pairs a procedure page in the knowledge base with a Temporal workflow in afakt's code. On the page, a block sets the inputs, target kinds, limits, and steps. Using the same name and revision as the page, the workflow checks the request against the current targets and writes one version of the steps.

The workflow only prepares. It can't permit a change or alter its targets. Approval, execution, and recording what happened stay with the change and attempt workflows. If preparation fails, an agent may write the steps for review. Plain procedures also need review.

![A request leads to a change. The workflow reads the procedure page and writes a version of the steps. That version goes through the rules for who decides before an attempt can alter the targets.](./standard-change.d2)

### Who decides

Apply the first matching row. Programs supply the facts about money, deletion, and controls.

| Fact | Who decides before the start |
| --- | --- |
| A step spends money | The operator |
| A step deletes something nobody can bring back | The operator |
| A step changes rights, reviews, checks, limits, or how a loop works | The operator |
| An agent without the right to request changes wrote the change | A reviewer |
| All targets are disposable environments | Nobody |
| The steps come from a pre-approved standard change | Nobody |
| Any other change | A reviewer who had no part in writing the steps |

Configuration and policy can qualify under the direction the operator approved. Changes to rights, reviews, checks, limits, or loops still need the operator every time. afakt treats a setting as a control on agents and their work unless its definition says otherwise. A change from a loop also needs the operator's yes unless the loop may start changes at that risk on its own. High risk always needs the operator. Whoever writes the change, the loop's rights and limits apply. Its request and change count as one item toward those limits.

### Pre-approval

Pre-approval requires every condition below:

1. Each step can go back with `Undo` or `Remake`.
2. If a check fails, a program starts the way back at once.
3. Access ends at the targets.
4. An attempt has succeeded and another has gone back using this block and revision. A drill in a disposable environment counts.
5. The steps leave data, credentials, networks, and firewall rules alone. DNS records count as part of the network.
6. The operator has said yes. Release deployments and returns to earlier releases already have that yes.

To introduce a standard change, another agent reviews its steps, access, limits, and workflow code in a pull request. afakt stores the operator's yes in a record. Editing or merging the page can't grant that approval. After a change to the block or revision, test both directions again. More access, more target kinds, more allowed inputs, or wider limits also need a new yes.

Pre-approval ends if the way back fails, the change causes an incident despite passing its checks, or the attempt alters something outside its steps. Each needs a correction and a new yes. If a check fails and the way back works, pre-approval stays in place.

After 90 days without a successful attempt or drill, pre-approval lapses. The operator approved a lapse for disuse. Treat 90 days as a guess. One successful attempt or drill would restore the existing approval for the same standard change.

## Decisions to make

| Choice | Recommendation | Strongest reason against |
| --- | --- | --- |
| Detect changed workflow output under the same revision | Compare steps from sample inputs in a test and require a new revision when the output changes. | Samples can miss changes for inputs or targets outside the test. |
| Require the operator for stricter controls | Require the operator every time. | Some loop improvements that only tighten controls qualify as medium risk. This adds an operator decision even for a loop allowed to start medium-risk work. |
| Make the lapse threshold a runtime setting | Start at 90 days and make the threshold a control that needs the operator to change it. | The setting adds a control to maintain before there's evidence for a different threshold. |
| Check each version independently of the workflow | Compare the steps with the page's block. Send versions outside the block and hand edits to review. | The checker needs to interpret the same constraints as the workflow. A disagreement can send valid steps to review. |
| Restore a lapsed approval after one success | Keep the original yes for the same standard change after one successful attempt or drill. | One success may miss problems that developed during disuse. |

See the [page and workflow](workflow.md) for version and recovery rules, and the [examples](examples.md) for two changes from loops.
