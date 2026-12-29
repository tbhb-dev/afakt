---
type: Architecture
title: Objectives
description: The record of an objective, which follows the OpenSLO specification, and how to choose an indicator and a target.
x-afakt-id: 01mayvmqb0ewpaamwzkqtwp2j1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T17:34:45Z"
tags: [afakt, service-levels, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Objectives

An objective says what share of a function's results has to be good. It belongs to one product in one [environment](../change-management/environments.md).

This page is a proposal, except for the choice of OpenSLO.

## The record

The repository that describes the environment has a record for each objective. A pull request changes it, like any other record. Inside is a complete OpenSLO document:

```yaml
type: Objective
x-afakt-id: 01mayvmqb0emk9vrx8ytrsak8z
title: Agents start soon
description: Agents start within a minute.
x-afakt-objective-status: draft
x-afakt-openslo:
  apiVersion: openslo/v1
  kind: SLO
  metadata:
    name: agent-start
  spec:
    service: afakt
    budgetingMethod: Occurrences
    timeWindow:
      - duration: 28d
        isRolling: true
    indicator:
      metadata:
        name: agent-starts
      spec:
        ratioMetric:
          counter: false
          good:
            metricSource:
              type: afakt
              spec: {results: agent-starts, within: 1m}
          total:
            metricSource:
              type: afakt
              spec: {results: agent-starts}
    objectives:
      - displayName: Within a minute
        target: 0.99
```

**The document stays as OpenSLO defines it.** afakt's own fields are outside, because OpenSLO's Go library refuses every field that it doesn't know. Any other tool for OpenSLO gets the inner part unchanged.

## What afakt takes from OpenSLO

| Part of OpenSLO | In afakt |
| --- | --- |
| `SLO` and `SLI` | Yes. The indicator is inside the objective |
| `Occurrences` | Yes. Each result counts once |
| `Timeslices` | Yes, for [whether a service is up](#is-the-service-up) |
| `RatioTimeslices` | No. It gives a quiet hour as much weight as a busy one |
| `service` | The name of the product |
| `timeWindow` | Always the last 28 days, which have the same number of weekends each time |
| Objectives made of others | No, because one number then hides which function fails |
| `DataSource` | No. Addresses and credentials don't belong in a record |
| `AlertPolicy` and the two kinds that go with it | No, see below |

**Alarms stay afakt's own.** An alarm condition in OpenSLO has only [one period](../../../../../../constraints/openslo-one-lookback.yaml) to look back over, and a good rule needs a long and a short one. afakt also already has [alarm records](../alarms/definitions.md), with a level, a procedure, and somebody who answers. All objectives share the [same rules](budgets.md#when-afakt-acts), so a definition doesn't need any.

**This is version 1.** There's a draft of a second version, which can still change.

## Indicators

An indicator is code in the server with a name, such as `agent-starts`. For each result, it returns the time, the subject, its kind, and either good or bad. Results of one **kind** share what could make them fail alike, such as the provider and the computer of a launch. A definition can only choose an indicator and its limit. There's no query in it. That way, each indicator has tests like other code.

**The numbers come from afakt's records first.** The database has every launch with its times, and it [doesn't lose any](../observability/index.md#kinds-of-records). Telemetry has gaps when the collector fails. An indicator uses it only for what no record has.

### What counts

| Result | Counts as |
| --- | --- |
| The agent started within the limit | Good |
| It started too late, or not at all | Bad |
| It couldn't start because of an outage at the provider | Bad. The user has no agent, whoever caused it |
| Somebody canceled it before the limit | Nothing |
| The request was wrong, such as an unknown workspace | Nothing |
| It waited for a free place, or for the account's usage limit | The clock starts when it no longer has to wait. If a place was free, waiting counts |

- **A result is bad as soon as its limit passes,** and not only when it ends. Otherwise, afakt would miss a complete stop, because the starts that hang never end.
- **Each failure says what caused it,** as soon as somebody knows. That can be the product or something outside. It helps later, but the count stays the same.
- **Nobody takes a failure out afterward.** If the definition is wrong, a pull request corrects it, and afakt counts all 28 days again.
- **A repeated try counts as one result.** If afakt tries a start again and it works in time, the user got a good result. The history still has the faults of the failed tries.

### Is the service up

A server that's down doesn't record any bad results. Counting results would show a perfect day. The [observer](../fdir/observer.md) on another computer gets a heartbeat every minute, with the state of the server. It keeps a list of them, and the server gets that list back with the answers.

Each period of five minutes is good if every heartbeat in it came and said that the server works. At 99.5%, about three hours and 20 minutes can be bad in four weeks. A [planned stop](../fdir/observer.md#planned-stops) counts as nothing.

### Missing data

**No data is never good.** If the measurement fails for a time, that time is `unknown`. When more than a tenth of the 28 days is unknown, the whole objective is.

## How to choose

1. **Start with what somebody notices.** The factory could take the start of agents and the answers of the server first. Merges of finished pulls and deployments come next.
2. **Take at most five for a product.** Everything else stays a normal number in the web UI.
3. **One objective has one use.** A second one that warns before users notice needs another limit.
4. **Measure for four weeks first.** During this time, the objective has the status `draft`. It leads to nothing, and shows what's normal.
5. **Then choose the target, and rather a loose one.** Today's number is only a start. The question is at which point somebody would want it repaired before anything new gets built.
6. **Don't ask for more than the function can get.** An agent can't start more reliably than its provider answers.

**An objective needs enough results.** Its budget has to allow at least five failures in 28 days, or ordinary bad luck uses it up:

| Target | Results needed in 28 days |
| --- | --- |
| 95% | 100 |
| 99% | 500 |
| 99.5% | 1,000 |
| 99.9% | 5,000 |

A factory with 400 launches a day has about 11,000, which is enough for each of these. One product may not have enough deployments. They get a lower target, or share an objective with other products.

### Change a target

**An agent can tighten a target or loosen it.** Both have a cost. If a target is too loose, nobody acts when users have trouble. If it's too tight, agents run after failures that nobody minds, while deployments wait for no reason, and all targets would end up there if they could only get tighter.

| What the last weeks show | Change |
| --- | --- |
| People had trouble, and the objective was fine | Tighten it, or correct the indicator |
| The budget ran out, and nobody minded | Loosen it |
| The budget ran out, and people had trouble | None. The product needs the repair |
| Almost everything was good, and nobody needs it that good | None. The budget is there for risks |

- **The pull request shows the numbers,** and what the new target would have done in the last four weeks.
- **Somebody else reviews it,** like every change.
- **The operator sees it** in the summary of the day.
- **It never ends trouble that's already there.** An alarm or a hold that's active goes on with the earlier definition, even if a pull request removes the objective or changes its indicator. Without this, whoever has trouble with an objective could define it away.

The idea comes from the [decision table in Google's workbook](https://sre.google/workbook/implementing-slos/).

## States

| State | Meaning |
| --- | --- |
| `within-budget` | Enough results were good |
| `at-risk` | The budget shrinks [too fast](budgets.md#when-afakt-acts) |
| `used-up` | More results were bad than the target allows |
| `unknown` | Too much data is missing |

A program works out the state. Nobody can set it.

## In the web UI

- the state, the rest of the budget, and the time that it lasts at this rate
- the failures behind it, by cause, with a link to each launch
- **the worst hour, day, and week.** 99% can mean one bad afternoon or a failure every hour, and [the number alone hides which](https://www.usenix.org/conference/nsdi20/presentation/hauer)
- the releases and changes in the same picture

## Later

- **Objectives for products that the factory builds.** Their numbers come from metrics in the operator's own system, such as Prometheus. OpenSLO already has a place for such a query.
- **Export to other tools.** [Sloth](https://github.com/slok/sloth) and Grafana can show objectives, but afakt never depends on them.

## Open questions

1. **Which four or five objectives does the factory start with?** The list under [How to choose](#how-to-choose) is a proposal, without targets so far.
2. **Should the Go library of OpenSLO read the documents?** It's young, and its version is still below 1. A schema in afakt's own checks may be enough.
