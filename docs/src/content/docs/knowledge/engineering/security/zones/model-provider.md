---
type: Trust Zone
title: "Model provider (Z5)"
sidebar:
  order: 5
description: "The service of Anthropic, OpenAI, or Google that gets the model requests."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcmdfmrsx6g4f66mjkdv
x-afakt-label: Z5
---

# Model provider (Z5)

Model requests go to Anthropic with a Claude Code profile, and to OpenAI's ChatGPT with a Codex profile. With an `agy` profile, they go to Google.

| Trust |
| --- |
| External |

It gets the user's credential and everything in a model request.

## Boundaries

- Server to the model provider ([TB7](../boundaries/server-to-model-provider.md))
