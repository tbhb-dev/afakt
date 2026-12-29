---
type: Architecture
title: Budgets
description: What afakt does when a budget shrinks or is used up. Covers known and unknown causes, the rules for alarms, incidents, problems, and holds on deployments.
x-afakt-id: 01mayvmqb0fx29x43dtt3fehc1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T17:35:45Z"
tags: [afakt, service-levels, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Budgets

The budget of an [objective](objectives.md) is the number of failures that it allows in 28 days. With a target of 99% and 11,000 results, that's 110. As the 28 days move on, old failures drop out, and the budget comes back.

This page is a proposal.

## When afakt acts

A **burn rate** says how fast the budget shrinks. At a rate of 1, it lasts for the whole 28 days. At 6, it's gone in less than five.

| What happens | Rule | What afakt does |
| --- | --- | --- |
| The budget shrinks within hours | A rate of 14.4 over the last hour, and also over the last 5 minutes | An alarm, unless a [known fault](#known-and-unknown-causes) already has one |
| It shrinks within days | A rate of 6 over the last 6 hours, and also over the last 30 minutes | The same |
| It shrinks within a week or two | A rate of 3 over the last day, and also over the last 2 hours | A [problem](../problem-management/index.md) gets it as a case, or a new one opens |
| It's used up | More failures than the target allows | The same, and a [hold on deployments](#hold-on-deployments) |
| It shrinks at the normal rate | Below these | Nothing. The target allows it |

- **The longer period needs at least five failures.** At night, one failed start out of three would look like a disaster otherwise.
- **The short period shows that it's still going on.** It has at least the last 10 results, even if they took longer.
- **The rules are the same for every objective.** Nobody adjusts them for one, because then nobody knows what an alarm means.

The first two rates come from [Google's workbook](https://sre.google/workbook/alerting-on-slos/), and the third from [Sloth](https://github.com/slok/sloth). The workbook also has a rule for a rate of 1 over three days. afakt leaves it out, because it would go off about half the time for a function that meets its target and does no better.

**The workbook warns that such rules are unreliable without enough results.** afakt sets a lowest number for both periods. A simulation with a target of 99% shows how the rules do:

| | 400 results a day | 60 results a day |
| --- | --- | --- |
| False alarms, if the function meets its target and no more | About one in six months | None in 200 simulated months |
| Time until the alarm, if everything fails | 20 minutes | 2 hours |
| If one in five fails | 1.5 hours | Half a day |
| If one in ten fails | 3 hours | Often not within two days |

For a target of 90%, the first rule can never apply, because even a complete outage only has a rate of 10.

**Detectors are faster,** and they come first. If the server is down, the [watchdog](../fdir/watchdog.md) doesn't wait for five failures.

## Known and unknown causes

One cause should lead to one alarm. When a rule applies, afakt first looks at the failures behind it.

**A failure has a known cause if both of these are true:**

- A [fault](../fdir/reports.md) was active then for the same launch or workload, or for something that they need.
- The page of that fault says that it leads to this kind of failure.

Any other fault that was active then is only a suspect. The alarm lists it. Otherwise, one old fault on a computer would hide everything new that goes wrong there.

| Failures | What afakt does |
| --- | --- |
| With a known fault that has an alarm | They join that alarm. It then has the cost to the budget, and says how long the rest lasts |
| With a known fault that has no alarm | afakt raises one for the objective, with a link to the fault. The [record of the fault's alarm](../alarms/definitions.md) needs a correction |
| Without one | If the rule still applies to these alone, afakt raises an alarm that says so. The agent looks for the cause |

**An unexplained failure is a finding about fault management.** The summary of each month has their number. If somebody finds the cause, it gets a fault page, and a detector if one can see it.

## The alarm

There's one [alarm record](../alarms/definitions.md) for all objectives. It isn't for a fault, and it says why.

- **Its level is `today`.** Whatever is [always `now`](../alarms/index.md#levels) doesn't depend on a budget.
- **It says how long the budget lasts** at the rate of the shorter period that set it off. An agent needs less time than that, or the operator hears about it at once. In fault management, that's the [time to criticality](https://www.nasa.gov/wp-content/uploads/2015/04/636372main_NASA-HDBK-1002_Draft.pdf): how long until a failure does its worst harm.
- **It starts an investigation, and never a recovery.** The number says that something is wrong, and not what. If the agent finds a fault, that fault's recovery actions apply.
- **It ends after enough good results in a row, for each kind that failed.** Only results of the same [kind](objectives.md#indicators) count, so that quick starts with one provider don't end the alarm of a slow one. For each kind, afakt counts its results from its fifth-last failure, or its first if it has fewer, to its last one. Twice that number has to be good, and never fewer than 10. If one in five failed, that's about 50. A kind without any result for seven days no longer counts. The budget can still be low then.
- **The next alarm counts only what came after this one.** Otherwise, one failure after the repair could raise it again.

A lower number isn't enough. In the simulation, a first version ended the alarm as soon as the last half hour looked fine. With one failure in five, the same trouble then raised about 25 alarms in two days. With this rule, there are one or two, and they end about two hours after the repair.

**A new objective doesn't raise an alarm** during its first four weeks. The history shows when it would have.

## Incidents

An alarm of an objective means that users notice something. By the [usual rule](../incident-management/incidents.md#signals), it opens an incident or joins one.

- **The incident says how much budget it cost,** for each objective. That makes incidents easy to compare. Nobody has to judge how bad each one was.
- **It ends when users have what they need again,** and not when the budget is back. That can take four weeks.

## Hold on deployments

A used-up budget means that the product has been worse than somebody wanted for weeks. Every deployment is a risk, and it can wait until somebody has looked at the cause.

**A [hold](../change-management/environments.md#holds) then keeps new deployments of that product away from the environment, for at most 24 hours.**

- **Changes for an incident or a problem can go through.** Every other change waits. Whether something makes the product more reliable is a matter of opinion, but a program can check that link.
- **Merges and releases go on.** Only this environment has the trouble. Other operators can still take the release.
- **It ends before that** when the budget is back, when every problem that has these failures as a case is `solved` or `accepted`, or when the operator ends it. Only they can extend it.
- **It doesn't start again for the same failures.** For a new one, at least a tenth of the budget has to come back first.

**Google's [example policy](https://sre.google/workbook/error-budget-policy/) has no limit of time.** It stops changes until the service meets its objective again. Here, one bad day could stop deployments for four weeks, because its failures count that long. The next release would then contain a month of changes, which is a greater risk than going on.

**A hold always tells the operator,** in the summary of the day. An objective without a hold is possible too. Its definition says so.

## Dependencies

An agent only starts if the database, the worker, and the provider work. Their failures use up the same budget. Google's rule is that whatever a service [can't do without](https://queue.acm.org/detail.cfm?id=3096459) has to fail ten times less often than the service itself. afakt can't choose that for a provider. This leaves three ways:

1. Need it less, such as with a second account.
2. Choose a lower target.
3. Accept the problem, and say so in its record.

**Faults and parts don't get budgets of their own.** The history says how much each fault has cost. The database can be slow without anybody noticing. As long as agents start in time, that's fine. Its detectors watch it anyway.

## Faults of the measurement itself

| Fault | What happens | How somebody notices |
| --- | --- | --- |
| An indicator fails, or its records are missing | The time is `unknown`. Alarms from detectors still work | `objective-not-measured` goes to an agent after an hour |
| The observer is silent | Nobody knows whether the server was up | It has [its own report](../fdir/observer.md#who-watches-the-observer) |
| A target allows fewer than five failures | afakt refuses it, and the earlier one still counts | The check of the pull request |
| The server is down | It can't raise alarms for objectives. Afterward, it calculates the budget from the records | The watchdog and the observer |

## Later

- **A forecast** of the day when a budget runs out, from the trend of the last weeks.
- **A faster rule for functions with thousands of results an hour,** such as model requests.

## Open questions

1. **Should a used-up budget hold back deployments at all?** The recommendation is yes, for a day at most. Without a hold, a used-up budget would only open a problem.
2. **Do the rates of 14.4, 6, and 3 fit the factory?** They come from services with a team on call. Four weeks of measurements can show it.
