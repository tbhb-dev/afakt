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

An agent gets an alarm inside afakt. The operator may be somewhere else, so theirs has to leave the computer. The maintainer has decided on text messages and calls, on shelving, on quiet hours and an away mode that shelve every alarm, and on trying Grafana's hosted service first. Everything else on this page is a proposal.

## Text first, then a call

| When | What happens |
| --- | --- |
| At once | A text message |
| After 5 minutes | The same message again |
| After 15 minutes | A phone call |
| After that | A call every hour, and at most three |

**Any answer stops this.** The operator can acknowledge or shelve the alarm. In the web UI, that takes a sign-in, and only opening the page isn't an answer, because the server can't know who looked.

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

## Service

afakt starts with Grafana's hosted service for alarms, `Grafana Cloud IRM`. If its trial fails, a small program on Cloudflare takes its place, together with Twilio.

| | Grafana | Cloudflare and Twilio |
| --- | --- | --- |
| Text message, then a call | Built in | Twilio sends both, and the program on Cloudflare keeps the time |
| Answer | A key during the call, the app, or the web | A key during the call, or a text message |
| Notices that the server's computer doesn't send its signal | Yes, with the heartbeat of a webhook | Yes, with a timer in the same program |
| Code to write | An adapter | An adapter, and the program on Cloudflare |
| Registration | The operator confirms their phone number | Twilio registers the sender with the phone companies |
| Price | Nothing on the free plan | About $41 a year for Twilio, and about $20 more once. The program fits into Cloudflare's free plan |
| Unclear | What the free plan keeps after the trial, and whether its terms allow private use | Whether the registration accepts a private person |

### Grafana

- **A program sends an alarm** with a `POST` to the address of a [webhook](https://grafana.com/docs/grafana-cloud/observe-and-act/respond-to-incidents/integrations/custom-integrations/incoming-webhooks/oncall-webhooks/). `alert_uid` has the number of the alarm, and `state` says whether it's open or over. Each of the three programs gets a webhook of its own.
- **Grafana keeps the time.** Its [notification rules](https://grafana.com/docs/grafana-cloud/alerting-and-irm/irm/manage/notifications/notification-rules/) send the text message, wait, and call. That goes on even if the sender goes down in the meantime.
- **The operator answers with a key during the call.** [1 acknowledges the alarm, and 3 holds it back for half an hour](https://grafana.com/docs/grafana-cloud/observe-and-act/respond-to-incidents/notify-responders/phone-and-sms/). Grafana doesn't document an answer by text message. afakt reads the answer with a [`GET`](https://grafana.com/docs/grafana-cloud/alerting-and-irm/irm/reference/oncall-api/alertgroups/).
- **2 resolves the alarm at Grafana, but not in afakt.** There, it counts as an acknowledgment, because an alarm ends only when its condition is over.
- **Quiet hours and shelving stay in afakt.** Because Grafana would go on calling, afakt also holds back the open alarms there when either one starts.

The address of a webhook and the token for the answers are secrets.

### Cloudflare and Twilio

Cloudflare doesn't document text messages or calls of its own. It can do what Twilio leaves open:

- **It has the address for the answers.** Twilio sends the [key that someone presses](https://www.twilio.com/docs/voice/twiml/gather) to an address on the internet. Here, that's a Worker. It checks [Twilio's signature](https://www.twilio.com/docs/usage/webhooks/webhooks-security) and keeps the answer until afakt asks for it.
- **It keeps the time.** A [Durable Object alarm](https://developers.cloudflare.com/durable-objects/api/alarms/) starts the call after 15 minutes, even while all the operator's computers are off.
- **It can expect the heartbeat.** With only one computer, it does the job of the [observer](../fdir/observer.md#where-it-runs).
- **It can send an email** to the operator's own [confirmed address](https://developers.cloudflare.com/email-service/platform/pricing/), and Cloudflare charges nothing for that. It would also work as a second way next to Grafana.

In return, afakt has to protect, update, and watch a program on the internet.

### Answers through afakt's own webhooks

afakt is going to receive webhooks from GitHub and turn them into events. If the operator gives it a public address for that, an answer could come in the same way, and faster. The programs still have to query the service. A server at home often has no public address, and a server that's down can't pass on the answer to its own alarm.

### Trial

The trial succeeds if each of these works on Grafana's free plan, after the trial of the paid one has ended:

1. Within a minute of an alarm, a text message arrives. A call follows if nobody answers.
2. If the operator allows that number, the call gets through a phone in sleep mode.
3. afakt reads the pressed key within a minute.
4. Sending the same `alert_uid` again doesn't notify a second time, and `state: ok` ends the alarm.
5. Once afakt holds an alarm back, the planned call doesn't come.
6. Without a heartbeat, an alarm comes.
7. For all this, afakt needs only a token that can read alarms and hold them back.

## Does it still work?

Nobody notices a broken alarm path until it's needed. Earlier detection comes from two checks:

- **Every day,** each program checks its access to the service, without sending a message.
- **Every month,** a test alarm goes the whole way to the operator's phone, but never in quiet hours. If nobody answers it, the alarm system may not work. That's the third of the [five cases](index.md#levels), so its level is `now`, and an agent looks into it at once.

## Requirements for the iOS app

The [planned phone app](../../../rfcs/0032-apple-clients/index.md#supervision-away-from-the-mac) keeps text messages and calls in place until an outage trial shows that the phone receives a notice and whoever controls escalation receives the operator's answer. Opening a notice alone can't stop a call.

The proposed alarm requirements cover these tasks.

- show a notification, also while the server is down,
- acknowledge and shelve from the notification,
- respect the phone's own settings for silence and sleep,
- confirm that a message arrived, so that a phone call can follow if it didn't.
