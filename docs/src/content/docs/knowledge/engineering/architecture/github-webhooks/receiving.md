---
type: Architecture
title: Receiving webhooks
description: The receiver's answers to GitHub, its limits, the way to find lost webhooks, and the threats and faults that the design covers.
x-afakt-id: 01maykfpv4fkw812vh4ebdgxmz
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:10:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Receiving, order: 2}
x-afakt-relations:
  describes:
    - "../../../../../../requirements/server/webhook-forged.yaml"
    - "../../../../../../requirements/server/webhook-stored-before-answer.yaml"
    - "../../../../../../requirements/server/webhook-limits.yaml"
    - "../../../../../../requirements/server/webhook-address.yaml"
    - "../../../../../../requirements/server/webhook-repeat-by-body.yaml"
    - "../../../../../../constraints/github-webhook-ten-seconds.yaml"
    - "../../../../../../constraints/github-webhook-order.yaml"
    - "../../../../../../constraints/github-webhook-repeat-id.yaml"
    - "../../../../../../constraints/github-call-limit.yaml"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Receiving webhooks

This page is for people and agents who build or operate the receiver. Much of it's a proposal. Today the receiver has a port of its own, the [limits](#limits) on this page, the signature check, and the event for a pull request. The [overview](index.md#today) says what else is missing.

## Order of the checks

1. **Header:** if there's no secret or no signature there, the receiver refuses the request without reading the body.
2. **Declared size:** if the request says that its body is larger than the limit, the receiver doesn't read it.
3. **Place:** if ten other bodies are in memory, the refusal comes at once. Otherwise the request keeps a place until the receiver finishes with it.
4. **Signature:** up to the limit, the receiver reads the body. It checks HMAC-SHA256, from Go's standard library, over the raw bytes in constant time.
5. **Rate:** this limit comes after the signature, so that false requests can't use up GitHub's share.
6. **Content:** the receiver [translates](translation.md) it. Until this step, afakt treats the body as bytes, and doesn't parse anything that a stranger could have sent.
7. **Event:** the receiver publishes it, and waits until NATS confirms it.

## Answers to GitHub

GitHub [waits ten seconds](../../../../../../constraints/github-webhook-ten-seconds.yaml) for an answer.

| Situation | Answer |
| --- | --- |
| NATS has the event | 202 |
| afakt doesn't use this event | 204 |
| The signature is missing or wrong | 401 |
| The body is too large | 413 |
| The signature is right, but a value has the wrong form | 422 |
| The receiver already has ten bodies in memory | 503 |
| The rate is above the limit | 503 |
| NATS doesn't confirm within four seconds of the request's header | 503 |

**A success means that NATS has the event.** If the receiver answered first and the server then ended, nobody would know that something is missing. GitHub's list of deliveries would show a success.

**GitHub doesn't try again after an error.** The answer still matters, because the operator sees in that list what went wrong.

**Refused webhooks share one log line,** at most once a minute. It counts the answers 401, 413, 422, and the 503 of the two limits since the last such line, and names the latest value in the wrong form. It has nothing that a sender wrote. The first refusal makes a line at once. Later ones add up until the next refusal after a minute.

## Limits

| Limit | Value | Reason |
| --- | --- | --- |
| Size of a body | 5 MiB | GitHub sends up to 25 MB. If a larger one than 5 MiB comes, afakt still finds the change by comparing |
| Bodies in memory | 10 | Together they need at most 50 MiB of memory, also if somebody sends them without a valid signature |
| Webhooks with a valid signature | 100 each second, with a burst of 100 | In a trial without a limit, the memory for the built-in NATS grew by more than 200 MiB |
| Header | 16 KiB, within 2 seconds | Slow requests don't occupy a connection for long |
| Time for a body | 3 seconds | Together with the header and NATS, the answer comes within GitHub's ten seconds |
| Open connections | 100, on this port alone | Each one takes a file descriptor, and the rest of the server needs those too |

Nobody has measured these values yet, except for the memory in the trial.

## Calls to GitHub

afakt reads a record at GitHub after a webhook, and GitHub [limits the calls](../../../../../../constraints/github-call-limit.yaml) of an installation, often to 5,000 an hour. The receiver accepts far more webhooks than that. In a public repository, anybody can cause them with comments, and they have a valid signature.

For that reason, the integration service has rules for its reads (proposed):

- **It first drops events from repositories that no integration has.** That doesn't take a call. The repository alone decides, because an event from an organization's webhook doesn't include an installation.
- **It reads a record once** for all events about it that are waiting. If another one arrives during the read, it reads the record again afterward, so that it doesn't miss the last change.
- **Reads because of webhooks get a share of the calls,** such as half of them. The service spreads them over the hour, with at most 300 a minute, because GitHub has a limit for each minute too. After that, the next comparison finds the changes. These reads also stop when less than a quarter of the hour's calls remains. The [limiter](../project-management/integration-service/calls.md#the-limiter) keeps both.
- **Writes to GitHub, and the reads before a merge, go ahead** without waiting for that share. A stranger's comments then can't hold up a merge. If GitHub still refuses a call, the port doesn't call again before the time in GitHub's answer.

## Repeats and order

- **GitHub sends a webhook again only when somebody asks for it.** It then has [the same delivery ID](../../../../../../constraints/github-webhook-repeat-id.yaml). NATS drops the second one within two minutes. A later one goes to the integration service, which reads the record again and finds nothing new.
- **The delivery ID isn't signed,** so somebody with a captured webhook can send it under a new one. A [requirement](../../../../../../requirements/server/webhook-repeat-by-body.yaml) asks afakt to tell a repeat by its signed body instead. That isn't built yet.
- **Webhooks can arrive [in another order](../../../../../../constraints/github-webhook-order.yaml)** than the changes. That doesn't matter, because the integration service reads the present state each time.

## Lost webhooks

afakt misses a webhook while the server or its public address is down, and also after each answer with an error. It finds the change in another way: the integration service compares its records with GitHub's.

| Way to find lost changes | Finds | Disadvantage |
| --- | --- | --- |
| **Compare the records from time to time** | Everything, also without any webhook | Takes until the next comparison |
| Ask GitHub for failed deliveries, and have them sent again | Only what GitHub sent in the last three days | A second mechanism with its own faults. It doesn't replace the first one |

The proposal is to do only the first.

## Threats

| Threat | Protection |
| --- | --- |
| Somebody sends a false webhook | The signature. Even with a stolen secret, afakt only reads a record at GitHub and finds nothing new |
| Somebody sends a real webhook again and again | The signature covers only the body, and not the event's name and the delivery ID in the header. With new IDs, NATS doesn't recognize a repeat. An event is only a hint: whatever acts on it has to ask GitHub first. afakt then reads the record again, within the [share for webhooks](#calls-to-github) |
| A stranger installs the App | It's private, and its webhook is off. Events from repositories that no integration has also don't lead to a call |
| Somebody sends large or slow requests, or thousands of them | The limits protect the rest of the server, but not the receiver itself: four slow requests every second are enough to occupy all ten places. The proxy keeps such requests out, because it lets in only [GitHub's addresses](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks). Without that, the comparison still finds the changes |
| A stranger writes instructions for an agent into a comment | The event doesn't have the text. The integration service decides later who may give agents work |
| Strangers write thousands of comments in a public repository | The [share for webhooks](#calls-to-github), the limit, and the separate stream. Reviews and merges go on |
| The proxy passes on more than it should | The receiver's port has no other route |
| The proxy or tunnel service reads along | The operator chooses one that they trust with their code, and turns off its log of bodies |
| The secret or the content ends up in a log | The receiver never logs the content or the event's name, which the signature doesn't cover. It logs the number of refused webhooks, the name of a field in the wrong form, the delivery ID after it has checked its form, and why a publish failed |

## Faults

| Fault | Effect | What shows it | Response |
| --- | --- | --- | --- |
| NATS doesn't answer | Webhooks get an error | `/readyz` | Compare once it's back |
| The secret is wrong or missing on one side | The receiver refuses every webhook | The count of 401 in the log, and the alarm below | The operator sets the secret again |
| The public address doesn't work | Webhooks stop, and afakt itself doesn't see an error | The alarm below | The operator repairs the address |
| GitHub changes its format | Some webhooks get an error | More answers with 422 | Change the translation |
| The webhook sends a form, not JSON | Every webhook that afakt uses gets an error | Answers with 422 | The operator sets the media type to JSON |
| A body is too large, or doesn't arrive in full | afakt doesn't get that webhook | Answers with 413 or 401 in GitHub's list of deliveries | The comparison finds the change |

**In [safe mode](../fdir/responses.md), the receiver goes on.** afakt's records are then up to date, but no work starts because of a webhook.

**An alarm goes off when webhooks stop coming (proposed).** The receiver can't notice that by itself. The integration service can, because its comparison finds changes that came without a webhook. On a server without an address for webhooks, that's normal, and the alarm doesn't exist there.
