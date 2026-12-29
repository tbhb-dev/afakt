---
type: Index
title: Service levels
description: How often a product has to do its job well, and what afakt does when it doesn't. Joins the measurements with faults and alarms. For people and agents who build afakt.
status: draft
updated: "2026-12-28"
tags: [afakt, service-levels, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Service levels

A **service level objective** says how often something has to go well. In one example, 99 of 100 agents have to start within a minute, over four weeks. These pages call it an **objective**. How does afakt measure one, and what happens when too much goes wrong?

Nobody has built any of this yet. [Settled points](#settled-points) says what's decided.

## The model in one picture

![Each function gives results. An indicator says which of them are good, and an objective says what share has to be. The rest is the budget. A detector finds a fault, which explains bad results. A fault that afakt can't fix leads to an alarm. If the budget shrinks fast and no fault explains it, that leads to an alarm too. A used-up budget opens a problem and holds back deployments. The boxes of detectors, faults, alarms, incidents, problems, and holds have dashed lines, because other pages describe them.](./model.d2)

- **A function is something that a part of the product does for others,** as in [fault management](../fdir/index.md#names). Starting an agent is one.
- **An [indicator](objectives.md#indicators) says which results count, and which of them are good.**
- **An [objective](objectives.md) says what share has to be good,** and over which time.
- **The [budget](budgets.md) is the rest, which can be bad.** If 99 of 100 have to be good, the budget is one in a hundred.
- **A bad result is a failure, and never a fault.** The [fault](/knowledge/engineering/faults/) is what explains it.

## One model with fault management

System health management starts from what a system has to do. For each function, some results are acceptable, and everything else is a failure. The [goal-function trees](https://ntrs.nasa.gov/citations/20140002994) of the National Aeronautics and Space Administration (NASA) work like that. An objective also says what share of failures is still acceptable.

This gives afakt two ways to notice trouble, and each covers what the other can't:

| | Detector | Objective |
| --- | --- | --- |
| Looks for | One known condition, such as a full disk | Bad results, whatever the reason |
| Notices | The cause, often before anything fails | The effect on users, after some failures |
| Knows what to do | Yes, its fault page says that | No, somebody has to find out |
| Misses | What nobody has thought of | Rare failures |

**Together, they show what the fault catalog lacks.** afakt compares each failure with the [faults that were active](budgets.md#known-and-unknown-causes) then. A failure without one means that a detector or a fault page is missing.

## What has no objective

**Some failures must never happen, not even once in a thousand times:**

- a credential gets out
- a workload gets out of its virtual machine
- two agents own one workspace
- afakt loses a record or somebody's work

A budget would allow some of them. They stay [requirements](../work-management/requirements.md), with a detector and an alarm for the first case. OpenSLO doesn't allow a target of 100% either.

**How well an agent does its task has no objective here.** If it writes bad code, afakt did its part. [Reviews](../work-management/reviews.md) judge the code.

**A library or an app on somebody else's computer has none.** Nobody there reports to the factory.

## Requirement or objective

Both can come from the same [need](../../../../../../needs/keeps-running.yaml).

| | Requirement | Objective |
| --- | --- | --- |
| Question | Can the product do it? | Does it, day after day? |
| When | Before a release | In use |
| Shown by | Tests | All results of the last four weeks |
| Belongs to | The product | One product in one [environment](../change-management/environments.md) |

**afakt doesn't promise a service level to anybody.** It measures, and brings suggestions. How good a product has to be is up to the people who run it.

## An example

Suppose that a factory starts 400 agents a day, and 99 of 100 have to start within a minute. Then about 110 starts can fail in four weeks.

1. A new release goes out, and one in five agents now takes minutes to start. No detector looks for that, because every agent does start in the end.
2. After about two hours, 6 of the last 100 starts were too slow. That's six times what the target allows. No active fault explains it, so afakt raises an alarm with the level `today`.
3. The alarm has the number of slow starts and the time of the first one. At the rate of the last half hour, with one slow start in five, it says, the budget lasts for little more than a day. An agent answers it, and finds that the release is the only change since then.
4. Users notice, so it's an [incident](../incident-management/index.md). The agent has the earlier release put back.
5. Starts are fast again. After about 50 good ones in a row, the alarm ends, and the incident is `restored`. It cost 10 of the 110.
6. Why was the release slow? Nobody knows yet, and a [problem](../problem-management/index.md) opens. Its investigation finds that the release copies the image each time. A work item repairs that, and slow copies get a fault page and a detector.

The next time, the detector finds it within minutes, and the alarm already says what to do.

## Pages

- [Objectives](objectives.md) has the record and the indicators. It also says how to choose a target.
- [Budgets](budgets.md) says when a budget leads to an alarm or a problem, and when it holds back deployments.

## Settled points

Only these points are decided. Everything else on these pages is a proposal.

- afakt has a model of its own for objectives, and it says how they relate to the other parts.
- It starts from the OpenSLO specification.
- It forms one model with health, fault, and alarm management.
- Agents can tighten a target or loosen it.
- [A number alone never starts a recovery.](../observability/index.md#where-telemetry-and-fault-management-meet)

## Names

- **The usual names** are Service Level Indicator (SLI), Service Level Objective (SLO), and error budget.
- **A Service Level Agreement (SLA)** is a contract, with consequences for whoever breaks it. afakt has none.
- **Goal** means something else here. It's a kind of [work item](../work-management/work-items.md#types).

## Sources

- The [OpenSLO specification](https://github.com/OpenSLO/OpenSLO/blob/e0259752f252276485cfa2708dac2db00c2f3464/website/docs/specification.md), version 1
- Google's books on site reliability engineering, with chapters on [objectives](https://sre.google/sre-book/service-level-objectives/), [how to start with them](https://sre.google/workbook/implementing-slos/), [alerts](https://sre.google/workbook/alerting-on-slos/), and [a policy for budgets](https://sre.google/workbook/error-budget-policy/)
- *[Meaningful Availability](https://www.usenix.org/conference/nsdi20/presentation/hauer)*, 2020
- A paper on [why more nines aren't enough](https://research.google/pubs/nines-are-not-enough-meaningful-metrics-for-clouds/), 2019
- *[The Calculus of Service Availability](https://queue.acm.org/detail.cfm?id=3096459)*, 2017
- The draft *[Fault Management Handbook](https://www.nasa.gov/wp-content/uploads/2015/04/636372main_NASA-HDBK-1002_Draft.pdf)* of NASA, 2012
