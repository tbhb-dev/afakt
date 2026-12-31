---
type: Architecture
title: Comparison workflow
description: How afakt finds changes on a forge without an event, with the states and moves of the workflow.
x-afakt-id: 01mb0a2by5fpmbk8sdzjk35hmg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/integration-service/missed-events.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Comparison workflow

GitHub sends each webhook [only once](../../../../../../../../constraints/github-webhook-sent-once.yaml), and a server at home may never get any. Because of that, this workflow gets the forge's own lists every ten minutes and looks for differences. It doesn't change any of the records that it compares. What differs goes onto one of [the two lists](../index.md#the-whole-in-one-picture). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](../index.md#who-starts-what), for each integration |
| ID | `compare/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing. After new entries, the integration service wakes [Read](../read/index.md) and [Write](../write/index.md) |

These pages have the rest:

- [Requests](requests.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![The comparison starts in Waiting. After ten minutes, or when something is new, Listing asks the forge about one repository. Noting then writes down what differs. If there's another repository, Noting leads back to Listing, and otherwise to Waiting. Without an answer or without calls left, Listing goes back to Waiting. If the forge refuses the credentials, Listing leads to LockedOut, and so does Waiting when another workflow got that refusal. Once the port has removed the mark of the refusal, LockedOut leads to Listing.](./states.d2)

| State | What happens |
| --- | --- |
| `Waiting` | The last comparison is over, and the next one isn't due |
| `Listing` | The forge lists what's open in one repository, and what has changed since the cursor |
| `Noting` | afakt compares these lists with its records, and adds what differs to the list to read. After the last repository, it also looks for changes of its own that aren't outside yet |
| `LockedOut` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `Waiting` | Reads when the last comparison began |
| `Waiting` | The last comparison began 10 minutes ago, or a repository has come that no comparison has tried yet, or the forge answers again after an outage, or a person asks for it. The integration also needs [a repository](requests.md#afakts-side) | `Listing` | Begins with the repository that has waited longest |
| `Waiting` | Another workflow got a refusal of the credentials | `LockedOut` | Doesn't call the forge |
| `Listing` | The lists are complete | `Noting` | Compares them with afakt's records |
| `Listing` | Only this repository fails, or the forge no longer has it | `Noting` | Notes the failure, and leaves the old cursor |
| `Listing` | The forge doesn't answer, or allows no more calls | `Waiting` | Goes on at the time that the forge gave, or else asks every minute whether it may |
| `Listing` | The forge refuses the credentials | `LockedOut` | Nothing more, because the port [has marked](../../integration-service/calls.md#errors) the provider or the connection |
| `Noting` | There's another repository | `Listing` | Goes on with that one |
| `Noting` | That was the last one | `Waiting` | Looks at [afakt's side](requests.md#afakts-side), and writes when this comparison began and ended |
| `LockedOut` | The port has removed the mark, with or without new credentials, and the integration service has woken the workflow | `Listing` | Begins with the first repository |
| Any | Somebody removed the integration | The end | Leaves the old cursor |

**The ten minutes count from one beginning to the next.** afakt has to [bring in a missed change within 15 minutes](../../../../../../../../requirements/server/integration-service/missed-events.yaml). That leaves 5 minutes for the comparison and the reads after it. Only deleted comments [may take a day](requests.md#deleted-comments).

**A wake alone doesn't start a comparison,** because one arrives every five minutes. The workflow looks at the times and at the integration, and goes on waiting if nothing in the second row is true.

## Open questions

1. **Does afakt compare less often where webhooks work?** The proposal is no. One interval is easier to test, and the calls are there.
