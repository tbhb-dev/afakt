---
type: Threat
title: "Image that afakt's CI didn't publish (R4)"
sidebar:
  order: 4
description: "A workload boots an image that someone else put in afakt's registry."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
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

Someone gets write access to afakt's image repositories, or to the account behind them, and moves the `latest` tag of a container image to one of their own. Each `create` or `run` after that starts their container.

The VM image is harder to replace. An installed `afakt` ignores its tag, so their kernel and system disk only get to a computer if a new version of `afakt` pins them.

## Controls

`afakt` has the VM image's digest built in, and resolves the container image's `latest` tag to one. It checks each part of a download against these digests, and the cached copy of the VM image again before each boot ([C10](../controls/image-digests.md)).

The private image needs a signature too. Before the server downloads any part of that image, it checks that the signature is there and that the image's publishing workflow made it ([C15](../controls/private-image-signature.md)).

Before a change to the VM image's pins merges, CI checks the signature of both pinned images with `cosign`. Each has to come from afakt's publishing workflow on `main`, at the commit that the pins name.

## Residual

For other images, `create` and `run` get the container image's digest from the same registry, which shows that the download is complete and doesn't show who published it. For the private image, `create` and `run` ask the server each time, and a named worker reads only its own cache without checking the signature. The attacker's image controls the container. To get from there to the computer, they still need [R1](host-process-takeover.md), [R2](virtual-machine-process-takeover.md), or [R3](misleading-terminal-output.md). A shorter way is a bug in the code that reads the publisher's files with the user's rights. That includes `oras-go` and the Go packages for JSON and `tar` files. It also includes the code that makes a disk from the container image.
