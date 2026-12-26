---
type: Threat Actor
title: "Author of a repository (TA5)"
sidebar:
  order: 5
description: "Someone who can put files or settings into a repository that the user gives to afakt."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mapsahjde5z91pvh8t1c21v5
x-afakt-label: TA5
x-afakt-threat-actor-priority: medium
---

# Author of a repository (TA5)

Someone who can put files or settings into a repository that the user gives to `afakt`.

| Priority |
| --- |
| Medium |

## Starts with

A commit that the user has checked out. With a folder from somebody else, such as an unpacked archive, the author also controls the settings in `.git`.

## Wants

To run code on the computer, or in the workload. An author whose code runs in the workload becomes [TA1](hostile-guest-code.md).

## Threats

- Code from a repository run on the computer ([R12](../threats/repository-code-on-the-host.md))
