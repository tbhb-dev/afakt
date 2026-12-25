---
type: Trust Zone
title: "GitHub's container registry (Z4)"
sidebar:
  order: 4
description: "The service that afakt fetches guest images from."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsqf12t2jhjrcvdardn
x-afakt-label: Z4
---

# GitHub's container registry (Z4)

The service that afakt fetches guest images from.

| Trust |
| --- |
| External |

The guest runs the content that it serves.

## Boundaries

- `afakt` to the registry ([TB5](../boundaries/command-to-registry.md))
- Server to the registry ([TB9](../boundaries/server-to-registry.md))
