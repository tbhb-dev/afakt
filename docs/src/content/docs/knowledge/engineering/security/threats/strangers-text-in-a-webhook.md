---
type: Threat
title: "Stranger's text in a webhook (R17)"
sidebar:
  order: 17
description: "Text that a stranger wrote at GitHub reaches a record, a log, a terminal, or an agent."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1ewe9gsjvc23wwr9dxn
x-afakt-label: R17
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T6]
x-afakt-relations:
  carried-out-by:
    - ../actors/github-user.md
---

# Stranger's text in a webhook (R17)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Unlikely` | Low | L4 | T6 | [TA7](../actors/github-user.md) |

## Attack

Somebody opens a pull request in a repository that sends webhooks to the server. Its title, text, or branch name has instructions for an agent, or control characters for a terminal. GitHub signs the webhook like any other, and it passes the signature check.

## Controls

The receiver decodes only numbers, a commit's ID, and a time from the body, and checks their form ([C19](../controls/webhook-signature.md)). The rest of the body isn't stored. For a value in the wrong form, the log has the field's name and not the value.

## Residual

The delivery ID comes from a header that the signature doesn't cover. Somebody with a signed body can choose up to 64 letters, digits, and hyphens there, which go into the event's ID. The log of a failed publish has the same ID.

**The rating covers the webhook alone.** A later reader that fetches the pull request from GitHub gets the stranger's text, and has to treat it as untrusted. This threat needs a new rating once such a reader can start agents. An agent could then follow what the text says. Events for pushes aren't built. In the design, they [have a branch name](../../architecture/github-webhooks/translation.md#allowed-values).
