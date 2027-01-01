---
type: Architecture
title: Where work comes from
description: The origins of an intent, from people to a loop that looks for improvements, and what each of them can start without the operator. Covers the risk and the limits of improvements.
x-afakt-id: 01maz5k52ne8mad421makgp5jv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T20:45:00Z"
tags: [afakt, work-management, architecture]
sidebar: {order: 1.5}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/work-service/work-needs-a-yes.yaml
    - ../../../../../../requirements/server/work-service/loops-share-of-launches.yaml
    - ../../../../../../requirements/server/work-service/loops-open-items.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Where work comes from

An [intent](work-items.md#intent) can come from people, agents, incidents, a loop that looks for improvements, or any other automation. Its **origin** is what called for the work, such as a message, an incident, or a measurement. An item can have two or more. For example, users can report what a check has already found. That's not the same as the [source](index.md#parts-of-every-record) of a record, which only says where somebody wrote the item down.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Rights of each origin

Another agent approves every item before work on it starts. Completing the item's text and reviewing it come before that, and don't need the operator. For some origins, the approval is enough. For the others, the item then [also waits for the operator](../../../../../../requirements/server/work-service/work-needs-a-yes.yaml), before its plan and its builds:

| Origin | Example | Needs a yes from the operator |
| --- | --- | --- |
| A person with access | Somebody asks for faster tests | No |
| An agent that works with that person | While they talk, it notices a second cause | No |
| A goal or an approved plan | The plan splits a goal into three items | No |
| An incident, a problem, or a failed check on a target branch | A release deletes files | Only if its [risk](#risk-of-an-improvement) is `High`, or if the work does more than make the product do again what it did before |
| A [late review](workflows/pull/index.md#moves), which comes after the merge | The reviewer finds a mistake in a pull that somebody has merged by hand | Only if its [risk](#risk-of-an-improvement) is `High`, or if the fix does more than repair what merged |
| A missed target | Half of all requests take longer than promised | No, unless the target itself should change |
| Work that got stuck | The same step has failed in five launches | No, unless an agent would get more rights |
| A new version of a dependency | A library has a security fix | Only for a major update |
| A loop that looks for improvements | A daily run finds the same code in three places | It depends on the [risk](#risk-of-an-improvement), and there are [limits](#limits-for-improvements) |
| A stranger | A [request](../request-management/index.md) from an issue in a public repository | A person with access [accepts the request](../request-management/handling.md#strangers) |

**afakt checks the origin that an item names.** An incident that's over when somebody writes the item doesn't count, and neither does one from another project. Otherwise, an agent could get around the yes with a link to any incident. If the incident closes later, the item keeps this origin.

**A new kind of automation needs a yes for each item,** until the operator puts it into one of these rows.

## Risk of an improvement

Nobody asked for an improvement, so its risk decides who has to agree. As for [changes](../change-management/permission.md#who-decides), that follows from facts and not from what an agent thinks of it. The first row that fits is the one that counts:

| Fact | Risk | Who has to agree |
| --- | --- | --- |
| It alters who may do something, or how afakt judges work: reviews, checks, limits, or the loop itself | `High` | The operator, every time |
| Going back to the commit before doesn't undo it, for example because it converts stored data | `High` | The operator, every time |
| Users, agents, or other programs notice a difference | `Medium` | The operator, unless the loop [may start it alone](#rights-of-a-loop) |
| None of these | `Low` | The operator, unless the loop may start it alone |

- **An item from a loop lists the files that it's going to change.** Otherwise, nobody could know its risk before the build. The [knowledge base](../project-management/products.md#knowledge-bases) of the product says which files belong to which row. If a file isn't in that list, the risk is `High`, and so is a change to the list.
- **The pull shows whether that was right.** For each new [head](pulls.md#heads), afakt works out the risk again from the files that it changes. A fix from an incident, a problem, a failed check, or a late review has no list, so its pull is the first to show the risk (proposed).
- **A yes counts for one risk.** If the risk goes up later, the merge waits for another yes.
- **An agent can raise the risk of an item,** and never lower it.
- **A stricter control counts as `Medium`** when a program can show that nothing else changes. That works for a lower limit, for example.

### Rights of a loop

For each loop, the operator sets what it may start alone: nothing, `Low`, or `Medium` too. It begins with nothing.

Each improvement has a criterion with the measurement that should get better, because a merge doesn't show that it did. After 20 improvements that are `Done`, afakt files a [request](../request-management/requests.md#kinds) to the operator about letting the loop start more alone. It says how often the measurement got better, and what went wrong.

**The loop loses this right by itself.** That happens when one of its changes causes an incident, or when somebody has to undo one. Then nothing new starts without a yes, and what's under way needs one before the merge.

### Attempts to get around it

Agents try whatever works. These rules keep the risk and the limits in force:

- **Whoever approves an item isn't part of the loop.** Another agent of the same loop can't do it either.
- **A part of an item has the same origin.** Suppose that an item from a loop gets children. They wait like the item itself, although a goal can otherwise start its children.
- **The loop can't add a second origin.** What one of its agents reports doesn't count as one. A message from a person does.

## Limits for improvements

Every improvement takes launches and attention away from other work, even one with a low risk. All loops of a project share these limits, whatever the risk is:

| Limit | First value | At the limit |
| --- | --- | --- |
| [Running launches](../../../../../../requirements/server/work-service/loops-share-of-launches.yaml) of the project | 30%, but at least one | The next launch for a loop waits |
| [Items](../../../../../../requirements/server/work-service/loops-open-items.yaml) that wait for the operator | 5 | A loop can't write another item |
| Open items about the same [system](requirements.md#systems) | 1, together with its children | A loop can't write another item about it |

Nobody reads a long list, and with two changes to one system, nobody can tell which one made the difference. The numbers are first guesses, and the operator sets them for each project.

**An item from a loop has to name its systems**, because the limit on open items counts by them.

A loop that can't write an item keeps a list of what it has found, and estimates the benefit and the cost of each. When there's room again, the best one comes next. During an incident, it starts nothing new for that product.

## Open questions

1. **Do other automations need limits too?** The proposal is no. An incident or a missed target doesn't happen more often because an agent looks for one.
2. **Does a loop need one limit for tokens or money instead of a share?** A share is easier to understand. But 30% of an idle project is almost nothing, although there would be room for more.
3. **Where does a loop begin?** The proposal is that it may start nothing alone, so that the operator sees its first items. It could also begin with `Low`.
