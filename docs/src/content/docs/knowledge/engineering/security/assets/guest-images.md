---
type: Asset
title: "Guest images (AF5)"
sidebar:
  order: 5
description: "The guest's kernel, system disk, and container image."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsxfm6t9errhah4ejzt
x-afakt-label: AF5
x-afakt-asset-class: internal
x-afakt-relations:
  crosses:
    - ../boundaries/command-to-registry.md
  protected-by:
    - ../controls/image-digests.md
---

# Guest images (AF5)

The guest's kernel, system disk, and container image.

| Class | Crosses |
| --- | --- |
| Internal | [TB5](../boundaries/command-to-registry.md) |

## Location

The registry, the image cache, and the workload's folder. The cache also contains a read-only disk for each container image, and the guest mounts it without another check. A changed image changes what the guest runs, so nobody else should be able to alter it.

## When it's destroyed

The workload's copy goes with it. The cache stays until `create` or `run` cleans it up.

## Controls

`afakt` checks digests before each boot ([C10](../controls/image-digests.md)).
