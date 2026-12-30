---
type: Threat Actor
title: "User of GitHub (TA7)"
sidebar:
  order: 7
description: "Anyone with an account at GitHub, who can write into public repositories and make GitHub send webhooks."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb2awaexfe2ta7cqm8h6wcza
x-afakt-label: TA7
x-afakt-threat-actor-priority: medium
---

# User of GitHub (TA7)

Anyone with an account at GitHub, who can write into public repositories and make GitHub send webhooks.

| Priority |
| --- |
| Medium |

## Starts with

- **In a public repository of the operator,** they can open a pull request, and they choose its title, text, and branch name. GitHub signs the webhook about it with the operator's secret.
- **In a repository of their own,** they can create a webhook with the address of the operator's server. GitHub then sends it from its own addresses, signed with a secret that the stranger chose. A list of GitHub's addresses at the proxy doesn't keep these requests out.

## Wants

An agent that follows their instructions, or a server that's too busy for others.

## Threats

- Flood of webhooks ([R16](../threats/webhook-flood.md))
- Stranger's text in a webhook ([R17](../threats/strangers-text-in-a-webhook.md))
