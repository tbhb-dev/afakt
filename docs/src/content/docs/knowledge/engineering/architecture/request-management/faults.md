---
type: Architecture
title: Faults and alarms of request management
description: The faults that the work service and the integration service have to handle for requests, and their scores. No request fault has an alarm.
x-afakt-id: 01mb287k13fhetb5qpwrs38nme
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:16:00Z"
tags: [afakt, request-management, faults, architecture]
sidebar: {label: Faults and alarms, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults and alarms of request management

This page lists what can go wrong with [requests](requests.md). afakt has no code for them yet, so each row is a guess about the future. The change that adds the code also adds a [fault page](/knowledge/engineering/faults/) for each row that it handles. Faults of the [work and integration services](../work-management/faults.md) apply to requests too, and this page doesn't repeat them.

Everything on this page is a proposal.

## What isn't a fault

- A request that somebody declines.
- A request past its limit. It's [late](../work-management/waiting.md#when-something-takes-too-long), and people hear about it.
- A stranger who edits an issue before acceptance.

## Faults

The scores use the scale from [How to write a fault page](../../../processes/fault-management/fault-pages.md#scores), as severity times probability. Nobody has measured how often they happen, so the second number is a guess.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| An agent gets a stranger's text before acceptance | The agent follows somebody else's orders | A test of every read by an agent | [Withhold it](../../../../../../requirements/server/work-service/text-from-strangers.yaml) in the service, and not in each screen or tool | 3 × 2 = 6, critical |
| A stranger changes the text between reading and acceptance | A person accepts a text that they haven't seen | The version of the acceptance | Refuse it, and show the newer text | 3 × 2 = 6, critical |
| Hundreds of strangers' issues at once | The operator overlooks their other work | The count of open requests from strangers | Show them as one entry, and hold back their reads beyond a share | 2 × 3 = 6, critical |
| A handler's launch ends without a result | Nobody works on the open request | A request past its limit without a handler at work | [Keep it open](../../../../../../requirements/server/work-service/request-stays-open.yaml) with the failure on it, and let the next launch start | 1 × 3 = 3 |
| A handler closes a request whose requester didn't get what they asked | The requester thinks that nobody listened | A requester opens it again | Let them, and keep both endings | 2 × 2 = 4 |
| The requester never gets the reply | They wait for an answer that exists | An open entry in the list of changes to send | Keep it there, and try again. A person with access sends a refused one again | 1 × 2 = 2 |
| Work and a request wait for each other | Neither can ever go on | A link that would close a circle | Refuse the link | 2 × 2 = 4 |

## Alarms

No request fault has an alarm. A waiting request isn't an emergency. People already hear about one that's [late](../work-management/waiting.md#when-something-takes-too-long). For a condition that needs somebody in time, there's an alarm instead of a request.
