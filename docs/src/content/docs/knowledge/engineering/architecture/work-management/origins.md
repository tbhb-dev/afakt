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
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Where work comes from

An [intent](work-items.md#intent) can come from people, agents, incidents, a loop that looks for improvements, or any other automation. Its **origin** is what called for the work, such as a message, an incident, or a measurement. An item can have two or more. For example, users can report what a check has already found. That's not the same as the [source](index.md#parts-of-every-record) of a record, which only says where somebody wrote the item down.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Rights of each origin

Another agent approves every item before work on it starts. For some origins, that's enough. For the others, the item [also waits for the operator](../../../../../../requirements/server/work-service/work-needs-a-yes.yaml):

| Origin | Example | Needs a yes from the operator |
| --- | --- | --- |
| A person with access | Somebody asks for faster tests | No |
| An agent that works with that person | While they talk, it notices a second cause | No |
| A goal or an approved plan | The plan splits a goal into three items | No |
| An incident, a problem, or a failed check on a target branch | A release deletes files | No, if the work makes the product do again what it did before |
| A missed target | Half of all requests take longer than promised | No, unless the target itself should change |
| Work that got stuck | The same step has failed in five launches | No, unless an agent would get more rights |
| A new version of a dependency | A library has a security fix | Only for a major update |
| A loop that looks for improvements | A daily run finds the same code in three places | It depends on the [risk](#risk-of-an-improvement), and there are [limits](#limits-for-improvements) |
| A stranger | An issue in a public repository | A person with access [accepts it](../project-management/integrations.md#edits-from-outside) |

**afakt checks the origin that an item names.** An incident that's over doesn't count, and neither does one from another project. Otherwise, an agent could get around the yes with a link to any incident.

**A new kind of automation needs a yes for each item,** until the operator puts it into one of these rows.

## Risk of an improvement

Nobody asked for an improvement, so its risk decides who has to agree. As for [changes](../change-management/permission.md#who-decides), that follows from facts and not from what an agent thinks of it. The first row that fits is the one that counts:

| Fact | Risk | Who has to agree |
| --- | --- | --- |
| It alters who may do something, or how afakt judges work: reviews, checks, limits, or the loop itself | `high` | The operator, every time |
| Going back to the commit before doesn't undo it, for example because it converts stored data | `high` | The operator, every time |
| Users, agents, or other programs notice a difference | `medium` | The operator, until the loop has [the right to start it](#more-rights-for-a-loop) |
| None of these | `low` | Another agent |

- **If a fact is unknown, the stricter row counts.** An agent can raise the risk of an item. It can't lower it.
- **The files decide in the end.** The [knowledge base](../project-management/products.md#knowledge-bases) of a product says which files belong to which row. A file that isn't in the list is `high`, and so is the list. For each new [head](pulls.md#heads), afakt works out the risk again. If it's higher than what somebody agreed to, the merge waits.
- **A stricter control counts as `medium`** when a program can show that nothing else changes. That works for a lower limit, for example.

### More rights for a loop

Each improvement has a criterion with the measurement that should get better. A merge doesn't show that it did.

Once 20 improvements with `medium` risk are `done`, afakt asks the operator whether the loop may start such work alone. The [question](questions.md) says how often the measurement got better, and what went wrong. Only the operator can say yes.

**The loop loses this right by itself.** That happens when one of its changes causes an incident, or when somebody has to undo one. To get it back, it starts over with the next 20.

## Limits for improvements

Every improvement takes launches and attention away from other work, even one with a low risk. So a loop also has [limits](../../../../../../requirements/server/work-service/improvement-limits.yaml), whatever the risk is:

| Limit | First value | Reason |
| --- | --- | --- |
| Its share of the project's running launches | 30%, but at least one | Other work comes first |
| Its items that wait for the operator | 5 | Nobody reads a longer list |
| Its open items about the same [system](requirements.md#systems) | 1 | With two at once, nobody can tell which one made the difference |

All three numbers are first guesses, and the operator sets them for each project.

**At a limit, the loop writes no more work items.** It keeps a list of what it has found, and estimates the benefit and the cost of each. When there's room again, the best one comes next. During an incident, it starts nothing new for that product.

## Open questions

1. **Do other automations need limits too?** The proposal is no. An incident or a missed target doesn't happen more often because an agent looks for one.
2. **Does a loop need one limit for tokens or money instead of a share?** A share is easier to understand. But 30% of an idle project is almost nothing, although there would be room for more.
