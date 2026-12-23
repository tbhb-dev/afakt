---
type: CLI Reference
title: afakt-vmimage-list(1)
sidebar:
  label: afakt vmimage list
  order: 7.1
description: List the VM images on this machine.
tags: [afakt, cli, vm-images]
status: stable
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-sonnet-5-6
    surface: sdk-cli
    at: "2026-12-22T21:08:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-vmimage-list(1)

## Name

afakt-vmimage-list - list the VM images on this machine

## Synopsis

```text
afakt vmimage list [--json]
```

## Description

Prints one JSON object on standard output. Its `schema_version` is `v1`, and `images` lists the images, the newest first. Each image has these fields:

`version`
: The image's version. It's empty, because nothing records a version yet.

`digest`, `short_digest`
: The digest of the image in the registry, in full and as its first 12 characters.

`architecture`
: The processor that the image is for, such as `arm64`.

`size_bytes`
: The size of the image's file.

`added_at`
: When the file was last written, in UTC.

`workloads`
: How many workloads use the image, counting lost workloads whose folders remain. It's `null` when the count can't be known, which is so for every image while any workload folder has no readable record of its image. A workload created by an earlier version of `afakt` has none, and neither does one that's still downloading its image.

A warning on standard error names each file or folder that couldn't be read, and the rest is listed. An image file that's empty, or isn't a regular file, isn't listed.

A failure to list the images is reported as JSON, on standard error.

## Options

`--json`
: Print JSON, which the command does without this option too.

## Exit status

`0`
: The list was printed, even if it's empty or there were warnings.

`1`
: The folder for images couldn't be read, or a [configuration file](afakt.toml.5.md) is invalid.

## Examples

```sh
afakt vmimage list
```

## See also

[afakt-vmimage(1)](afakt-vmimage.1.md)
