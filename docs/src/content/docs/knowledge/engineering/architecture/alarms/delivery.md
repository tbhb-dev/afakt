---
type: Architecture
title: Alarm delivery to the operator
description: The text messages and calls of an alarm, how someone answers them, and how shelving, quiet hours, and the away mode hold them back.
x-afakt-id: 01majq61pvfnw9qt5vfn4dsajq
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T00:28:28Z"
tags: [afakt, faults, architecture]
sidebar: {label: Delivery, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Alarm delivery to the operator

An agent gets an alarm inside afakt. The operator may be somewhere else, so theirs has to leave the computer. The maintainer has decided on text messages and calls, on shelving, and on quiet hours and an away mode that shelve every alarm. Everything else on this page is a proposal.

## Text first, then a call

| When | What happens |
| --- | --- |
| At once | A text message |
| After 5 minutes | The same message again |
| After 15 minutes | A phone call |
| After that | A call every hour, and at most three |

**Any answer stops this.** The operator can acknowledge or shelve the alarm, or look at it in the web UI.

This is for the level `now`. An alarm of the level `today` sends one text message when the agent hands over, and never calls.

## Message contents

The text goes through somebody else's service, so it stays short and harmless. It has the title from the [alarm's definition](definitions.md), the name of the computer, what an agent is doing, and a short number for the alarm. It never contains a log line, a folder, the text of an error, or anything that a workload wrote.

```text
afakt: a credential may be exposed (A-17). afakt has stopped using it. An agent is looking into it.
```

## Operator answers

| Where | What they can do |
| --- | --- |
| In the call, or by text, as far as the service allows it | Acknowledge, or shelve for an hour |
| In the web UI, or with a command | Everything |

**An answer by text or phone never approves an action.** Because anyone can fake the number of a sender, these answers only stop the notifications. For the same reason, a decision needs a sign-in.

## Shelving

Shelving puts an alarm aside for a while. Other tools call it snoozing. It has a time when it ends, and it holds back only the text messages and calls:

- The agent goes on, and so does the protection.
- The alarm keeps its level, and stays in every list, with the time when the shelving ends.
- An action that needs the operator's approval waits.

**The shelving ends ahead of time if the situation gets worse,** such as when the problem hits a second credential. Outside quiet hours and away mode, the operator then gets a new message.

**Only the operator can shelve.** An agent can't, because it could hide its own mistake that way. The history has each time, with who did it and until when.

## Quiet hours and away mode

Both shelve each alarm automatically, whatever its level.

| Setting | When | Example |
| --- | --- | --- |
| Quiet hours | They repeat | Every night, starting at 22:00 and ending at 8:00 |
| Away | Once, and always with an end | Until Monday at 9:00 |

- **At the end, there's one message** with the alarms that are still open. The most urgent one comes first. Anything solved in the meantime appears only in the summary.
- **Each setting also shelves the alarms that are open when it starts.**
- **The time zone is part of the setting,** because the server's computer may be in another one.

**This has a price.** If a credential of a model vendor leaks at night, afakt stops using it and stops the workload, but it [can't revoke it](../secrets/index.md) at the vendor. It remains valid until the operator does that in the morning, so whatever can't wait until the morning needs a protection that works without a person.

## Who sends

Alarms come from three programs, and each can send them without the others:

| Program | Sends |
| --- | --- |
| `afakt-server` | Everything that the fault manager raises |
| [`afakt-watchdog`](../fdir/watchdog.md) | That the server is down or can't work |
| [`afakt-observer`](../fdir/observer.md) | That the server's computer is down |

Each has its own access to the service, and a copy of the quiet hours and the away mode. The watchdog reads them from a file that the server writes. The observer gets them with each [heartbeat](../fdir/observer.md#how-it-works), so it still only listens. If the server goes down, they go on with the last copy.

**They share one small Go interface.** An adapter for each service satisfies it, and later the iOS app becomes another one.

```go
type Notifier interface {
	Notify(ctx context.Context, message Message) (Receipt, error)
	Answer(ctx context.Context, receipt Receipt) (Answer, error)
	Check(ctx context.Context) error
}
```

`Message` says whether it's a text or a call. `Check` is for the daily test of the access. Text messages have no threads, so an answer by text starts with the number of the alarm, such as `A-17 ok`.

To get an answer, the program queries the service. The service never calls afakt, because that would need an address that's open to the internet.

**If the service is down,** the sender tries again, and reports `alarm-not-delivered`. A second service would help here. It isn't part of the first version.

## Does it still work?

Nobody notices a broken alarm path until it's needed. Earlier detection comes from two checks:

- **Every day,** each program checks its access to the service, without sending a message.
- **Every month,** a test alarm goes the whole way to the operator's phone, but never in quiet hours. If nobody answers it, the alarm system may not work. That's the third of the [five cases](index.md#levels), so its level is `now`, and an agent looks into it at once.

## Requirements for the iOS app

The app also handles approvals, and has no design yet. For alarms, these are the proposed requirements:

- show a notification, also while the server is down,
- acknowledge and shelve from the notification,
- respect the phone's own settings for silence and sleep,
- confirm that a message arrived, so that a phone call can follow if it didn't.
