---
type: CLI Reference
title: afakt-vmimage-view(1)
sidebar:
  label: afakt vmimage view
  order: 7.2
description: Show one VM image.
tags: [afakt, cli, vm-images]
status: stable
updated: "2026-12-22"
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-sonnet-5-6
    surface: sdk-cli
    at: "2026-12-22T21:08:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-vmimage-view(1)

## Name

afakt-vmimage-view - show one VM image

## Synopsis

```text
afakt vmimage view DIGEST [--json]
```

## Description

Prints one JSON object on standard output. Its `schema_version` is `v1`, and `image` has the fields that [`afakt vmimage list`](afakt-vmimage-list.1.md) describes.

## Arguments

`DIGEST`
: The image's digest, or enough of its start to name one image, with or without `sha256:`.

## Options

`--json`
: Print JSON, which the command does without this option too.

## Exit status

`0`
: The image was printed.

`1`
: No image, or more than one, has a digest that starts with `DIGEST`.

## Examples

```sh
afakt vmimage view 0123456789ab
```

## See also

[afakt-vmimage(1)](afakt-vmimage.1.md), [afakt-vmimage-list(1)](afakt-vmimage-list.1.md)
