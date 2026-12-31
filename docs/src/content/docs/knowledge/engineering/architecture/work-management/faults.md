---
type: Architecture
title: Faults and alarms of work management
description: The faults that the work service and the integration service have to handle, with their scores and alarms.
x-afakt-id: 01mayhyvbce4e9hjnmmv76kq4z
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:00:00Z"
tags: [afakt, work-management, faults, architecture]
sidebar: {label: Faults and alarms, order: 8}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/integration-service/refused-credentials.yaml
    - ../../../../../../requirements/server/integration-service/outside-system-down.yaml
    - ../../../../../../requirements/server/integration-service/missed-events.yaml
    - ../../../../../../requirements/server/work-service/launches-of-a-record.yaml
    - ../../../../../../requirements/server/work-service/keep-revisions.yaml
    - ../../../../../../requirements/server/work-service/history-text-limit.yaml
    - ../../../../../../requirements/server/work-service/merged-anyway.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults and alarms of work management

This page lists what can go wrong in the two services behind the [work model](index.md), and which of it leads to an [alarm](../alarms/index.md). afakt has no code for them yet, so each row is a guess about the future. The change that adds the code also adds a [fault page](/knowledge/engineering/faults/) for each row that it handles.

Everything on this page is a proposal.

## What isn't a fault

Work often takes a detour, and the model has a place for each one:

- a failed check, a failed [merge](pulls.md#merges), or the verdict `ChangesRequested`,
- a [question](questions.md) without an answer,
- a change to the same record on both sides, where [one side has the last word](../project-management/integrations.md#what-afakt-syncs),
- a pull that somebody merges on the forge without the verdicts that it needs.

The database, the workers, and the agents have [fault pages](/knowledge/engineering/faults/) already. This page doesn't repeat them.

## Faults

The scores use the scale from [How to write a fault page](../../../processes/fault-management/fault-pages.md#scores), as severity times probability. Nobody has measured how often they happen, so the second number is a guess.

### Integration service

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| An outside system refuses the credentials | Syncing stops, and no merge starts until a call with them works again | The refusal of a call | Stop the calls, apart from a try every ten minutes, and [tell the operator](../../../../../../requirements/server/integration-service/refused-credentials.yaml) | 2 × 3 = 6 |
| An outside system doesn't answer | Merges have to wait, and other work goes on | Failed calls | [Keep the changes](../../../../../../requirements/server/integration-service/outside-system-down.yaml), and try again | 1 × 3 = 3 |
| The forge refuses more calls for now | Changes arrive there later | A refusal, often with a time in it | Wait until that time. Without one, wait a minute, and longer after each refusal | 1 × 3 = 3 |
| An event never arrives | A record is out of date, and work waits for something that has happened | The regular comparison | [Bring in the change](../../../../../../requirements/server/integration-service/missed-events.yaml) | 1 × 4 = 4 |
| The regular comparison fails again and again | Records get out of date, and nobody notices | No finished comparison for an hour | Raise an alarm | 2 × 2 = 4 |
| The server ends after a change outside, and before it has stored the link | The same issue or comment would appear there twice | An open entry in the list of changes to send | Look outside for afakt's ID first, and send the change only if it isn't there | 1 × 2 = 2 |

### Work service

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A launch ends without a result | The subject still needs the work | The end of the launch | [Show the failure](../../../../../../requirements/server/work-service/launches-of-a-record.yaml), and let the next launch start | 1 × 3 = 3 |
| Every launch for a subject fails in the same way | The work stops, and each try costs something | Failures in a row | Stop at a [limit](#open-questions), and ask the operator | 2 × 3 = 6 |
| afakt stops taking the next step | All work stands still, and no wait ever gets late | A [detector](../fdir/detectors.md) outside the work service. The last look at all waits is more than 10 minutes old | Start that part again, and then raise an alarm | 3 × 2 = 6 |
| A change to a record doesn't get a revision | An old state of the record is wrong, and nothing says so | The revisions don't add up to the record | [Store both together](../../../../../../requirements/server/work-service/keep-revisions.yaml), and compare them in tests | 3 × 1 = 3 |
| Somebody edits a long text again and again | Its old texts fill the disk | The size of the old texts of a record | [Remove the oldest ones](../../../../../../requirements/server/work-service/history-text-limit.yaml) | 2 × 2 = 4 |

## Alarms

An alarm is for a problem that afakt couldn't fix, and that [somebody has to solve in time](../alarms/index.md#definition-of-an-alarm). That's true for these conditions:

| Alarm | Level | Goes off for | Ends when | If nobody acts |
| --- | --- | --- | --- | --- |
| An outside system refuses afakt's credentials | Today. The agent passes it on at once, because only the operator can sign in | Refused credentials | A call for that provider or connection succeeds | Changes from that system stop, and merges there have to wait |
| afakt can't compare a project with its forge | Today, for an agent first | A comparison that fails again and again, although the forge answers | A comparison finishes | Pulls in afakt get more and more out of date, and work waits for something that has happened |
| Work doesn't go on | Today, for an agent first | A last look at the waits that's more than 10 minutes old, even after a restart of that part | A look at all waits finishes | All work stands still, and no screen says why |

The server raises them. None has a procedure yet.

**These don't get an alarm:**

- **An outage of an outside system.** Nobody at afakt can end it. The integration shows it, and so does each pull that waits.
- **A merge without its verdicts.** It's over, so no check could end the alarm. The operator [gets a message](../../../../../../requirements/server/work-service/merged-anyway.yaml) instead.
- **Launches that all fail.** The work needs a decision, so that's a [question](questions.md).

## Open questions

1. **After which failed launch does afakt stop?** The proposal is the third in a row with the same subject and kind of work.
2. **How long can an outage last before the operator hears about it?** The proposal is an hour. Then they get a message, but no alarm.
