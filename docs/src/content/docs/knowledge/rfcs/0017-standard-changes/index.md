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

## Summary

A **standard change** is one kind of change that afakt has prepared in advance. It has a procedure page in the knowledge base, and a Temporal workflow that writes the [steps](../../engineering/architecture/change-management/changes.md#steps) from that page. Once the operator has said yes to it, it's **pre-approved**, and its steps run without a review.

Standard changes take the place of [routine procedures](../../engineering/architecture/change-management/permission.md#routine-procedures). afakt hasn't built either of them. The term comes from IT service management, where the approval goes to the procedure once, and each use of it skips that step.

This page has the rules. See also [the page and the workflow](workflow.md) and [two examples](examples.md). Values such as `Undo` are in CamelCase here, while the change-management pages still write them in lowercase.

## Why

A routine procedure already skips the review, but it leaves gaps:

- It doesn't say which values somebody may give, or how large a change can get.
- A value often depends on what's there now, such as the version to go back to. Somebody has to find it.
- A change records which procedure it follows, and not which version of it.

## Page and workflow

| Part | Location | Job |
| --- | --- | --- |
| [Procedure page](workflow.md#the-page) | The knowledge base of a product | Its text is about the purpose of the change, and its block has the inputs, target kinds, limits, and steps |
| [Workflow](workflow.md#the-workflow) | afakt's code | Checks the inputs against the targets as they're now, and writes one version of the steps |

Both name the same standard change and the same revision.

**The workflow only prepares.** It can't permit a change or alter a target. The change and attempt workflows keep the rest of the job, from who decides to the record of what happened.

![A request leads to a change. The workflow of the standard change reads the block on the procedure page, and writes one version of the steps for the change. That version then goes through the rules for who decides. After that, an attempt carries out the steps and alters the targets. The request has a dashed line, because another design describes it.](./standard-change.d2)

**A plain procedure works as before.** Its steps get a review like any others.

**If the workflow can't prepare the steps,** for example because a target isn't what it expects, an agent can still write them as work of the kind `Prepare`. Those steps need a review.

## Who decides

The [table of who decides](../../engineering/architecture/change-management/permission.md#who-decides) changes in two rows: the third one and the sixth one. As before, the first row that fits is the one that counts:

| Fact | Who decides before the start |
| --- | --- |
| A step spends money | The operator |
| A step deletes something that nobody can bring back | The operator |
| A step alters what somebody may do or decide, **or how afakt judges work: reviews, checks, limits, or a loop** | The operator |
| An agent without the right to request changes wrote the change | A reviewer |
| Every target is a disposable environment | Nobody |
| **The steps come from a pre-approved standard change** | Nobody |
| None of these | A reviewer who had no part in writing the steps |

- **Pre-approval never gets around the operator.** The first three rows come before it, and their facts come from a program and not from the page.
- **The third row now matches the [risk of an improvement](../../engineering/architecture/work-management/origins.md#risk-of-an-improvement).** A limit here is a control on agents and their work, and not each number in a setting. The definition of a setting says whether it's a control, and afakt treats a setting without that fact as one.
- **A change from a loop needs more.** See [changes from a loop](#changes-from-a-loop).

## Pre-approval

A standard change is pre-approved when these conditions hold. They're the conditions of a routine procedure today, with the fourth one tied to the current page and workflow:

1. Each step has the way back `Undo` or `Remake`.
2. If a check fails, a program starts the way back at once.
3. Its access ends at its targets.
4. Both directions have worked with this block and this revision. One attempt succeeded, and another one went back. A drill in a disposable environment is enough.
5. It doesn't alter or delete data, credentials, networks, or firewall rules. DNS records belong to the network.
6. The operator has said yes to it. For the deployment of a release, and for going back to an earlier one, the operator has already said yes.

**The yes is a record in afakt, and not text on the page,** which means that an edit to the page can't give it. A new standard change starts as a pull. There, another agent judges its steps with their ways back and access, its limits, and the workflow's code, but a merge alone doesn't pre-approve it.

### What ends it

| Reason | What it takes to get it back |
| --- | --- |
| A way back didn't work | A correction, and a new yes |
| The checks passed, and the change still turned out to be the cause of an incident | A correction, and a new yes |
| It altered something that isn't in its steps | A correction, and a new yes |
| No attempt or drill has succeeded for 90 days | One successful attempt or drill. The operator's yes still counts, because the standard change is the same |

The first three are what ends a routine procedure today. The fourth one is new, because a way that nobody has used for months may have broken. The 90 days are a guess. A failed check alone isn't a reason, if the way back worked.

## Where configuration lives

A change to configuration or policy goes a different way for each of three places:

| What changes | Record | Can it be a standard change? |
| --- | --- | --- |
| A runtime setting in afakt's database, the place for most configuration | A change | Yes |
| A file that a program applies | A change, and one of its steps opens a pull | Yes |
| A page that only people and agents read | A pull alone | No |

**A runtime setting** changes how afakt behaves. For that reason, an agent alters one only through a change. That narrows the [exception for edits to afakt's own records](../../engineering/architecture/change-management/index.md#what-isnt-a-change). What happens to edits by hand, and to stops, pauses, and holds, is up to the design of runtime settings, which comes later.

**A file that a program applies** works like a [new release](../../engineering/architecture/change-management/environments.md#configuration-files):

- The change comes first. One of its steps opens a pull with a commit that a program wrote.
- The version of the steps has the exact diff. One yes of the operator then covers the change and the pull.
- If the head of the pull differs from that diff, the step fails.
- The target is the environment where afakt runs. The check is that the server reports the merged revision as loaded, and that its health check passes.
- The pull still gets its verdict. A standard change doesn't mean less review here. It adds steps that a program prepares, and a tested way back.

**A page that only people and agents read,** such as a runbook, doesn't need a program to apply it, or a check afterward. The pull and its verdict are enough.

## Changes from a loop

A loop that looks for improvements files a request of the kind `Configuration`, and requests have a separate design that these pages don't include yet. An agent that isn't part of the loop handles the request. If it agrees, the request leads to a change, and the origin of that change is the loop.

- **The loop's rights and limits apply to the change, whoever writes it.** A change that an agent of the loop writes directly has the loop as its origin too.
- **Pre-approval says that the steps are a safe way to do something.** It doesn't say that it should happen. For that reason, the operator's yes for the loop comes on top of the table. The change waits for it, unless the loop [may start its risk alone](../../engineering/architecture/work-management/origins.md#rights-of-a-loop).
- **A change with the risk `High` waits for the operator every time.** No loop can start it alone.
- **A request and its change count as one item** for the [limits for improvements](../../engineering/architecture/work-management/origins.md#limits-for-improvements).

## Pages that change on approval

These pages change only after the operator's approval of this RFC.

| Page or list | What changes |
| --- | --- |
| [Permission and access](../../engineering/architecture/change-management/permission.md) | The table of who decides, both sections about routine procedures, and the containment row about a routine change |
| [Changes](../../engineering/architecture/change-management/changes.md) | A version records the page's commit, the digest of its block, and the revision |
| [Change management](../../engineering/architecture/change-management/index.md) | The wording about routine changes, and the exception for edits to afakt's own records |
| [Environments, deployments, and targets](../../engineering/architecture/change-management/environments.md) | The wording about routine deployments |
| [Permission to start in the change workflow](../../engineering/architecture/change-management/workflows/change/permission.md) | The row for a routine procedure, and how long a permission counts |
| [Change workflow](../../engineering/architecture/change-management/workflows/change/index.md) and its [activities](../../engineering/architecture/change-management/workflows/change/activities.md) | The workflow of the standard change takes the place of `FillProcedure` |
| [Response to an incident](../../engineering/architecture/incident-management/response.md) and the [gaps of its workflows](../../engineering/architecture/incident-management/workflows/gaps.md) | The wording about routine changes and procedures |
| The list of files by risk in the knowledge base | The pages of standard changes and the code of their workflows count as `High` |

## Out of scope

These can come later with designs of their own:

- A catalog in the web UI
- Changes on a schedule
- Statistics about success
- Standard changes that belong to other products
- Variants for emergencies

## Open questions

1. **How does anybody notice a workflow that writes other steps without a new revision?** The proposal is a test that runs each workflow with sample inputs and compares the output. A difference without a new revision fails it.
2. **Does a change that only makes a control stricter need the operator?** The third row says yes, while an item from a loop [may count as `Medium`](../../engineering/architecture/work-management/origins.md#risk-of-an-improvement). The proposal is that the row counts for changes.
3. **Should the 90 days be a runtime setting?** The proposal is yes. It's a control, so a change to it goes to the operator.
