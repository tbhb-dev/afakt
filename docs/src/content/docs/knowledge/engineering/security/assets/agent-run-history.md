---
type: Asset
title: "Prompts and results of agent runs (AF13)"
sidebar:
  order: 13
description: "What Temporal keeps of each agent run that a worker takes."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01maxjf8hjf3f9ttfvdgqnfybr
x-afakt-label: AF13
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses:
    - ../boundaries/server-and-workers-to-temporal.md
  protected-by: []
---

# Prompts and results of agent runs (AF13)

What Temporal keeps of each agent run that a worker takes. That's mainly the prompt and what the agent printed, but also the name of the LLM profile.

| Class | Crosses |
| --- | --- |
| Confidential | [TB12](../boundaries/server-and-workers-to-temporal.md) |

## Location

The workflow history of Temporal, in readable form. The built-in service keeps it only in memory. Another service keeps it wherever its operator decided.

## When it's destroyed

The history of the built-in service ends with the server at the latest. Another service has a time limit of its own.

## Controls

None. Anyone who can connect to the service can read the history, and the model trusts them ([A1](../assumptions/trusted-computers.md)).
