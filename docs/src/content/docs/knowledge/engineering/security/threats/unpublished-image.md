---
type: Threat
title: "Image that afakt's CI didn't publish (R4)"
sidebar:
  order: 4
description: "A workload boots an image that someone else put in afakt's registry."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsnef5v1196za3y5h7b
x-afakt-label: R4
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: medium
x-afakt-layers: [L4, L6]
x-afakt-asi: [T13]
x-afakt-relations:
  carried-out-by:
    - ../actors/image-publisher.md
---

# Image that afakt's CI didn't publish (R4)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Possible` | Medium | L4, L6 | T13 | [TA2](../actors/image-publisher.md) |

## Attack

Someone gets write access to afakt's image repositories, or to the account behind them, and moves the `latest` tag to an image of their own. Each `create` or `run` after that boots their kernel and system disk.

## Controls

`afakt` resolves `latest` to a digest. It then checks each part of what it downloads against that digest, and checks the cached copy again before each boot ([C10](../controls/image-digests.md)).

## Residual

The digest comes from the same registry as the image. It shows that the download is complete, and doesn't show who published it. CI signs the images, and `afakt` doesn't check the signature. The image controls the guest. To get from there to the Mac, the attacker still needs [R1](host-process-takeover.md), [R2](virtual-machine-process-takeover.md), or [R3](misleading-terminal-output.md). A shorter way is a bug in the code that reads the publisher's files with the user's rights. That includes `oras-go` and the Go packages for JSON and `tar` files. It also includes the code that makes a disk from the container image.
