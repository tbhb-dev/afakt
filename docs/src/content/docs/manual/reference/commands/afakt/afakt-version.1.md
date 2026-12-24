---
type: CLI Reference
title: afakt-version(1)
sidebar:
  label: afakt version
  order: 7.8
description: Print the afakt version.
tags: [afakt, cli]
status: stable
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-version(1)

## Name

afakt-version - print the afakt version

## Synopsis

```text
afakt version
```

## Description

Prints the version of the `afakt` program on standard output, followed by a newline. A build without a release version prints `dev`.

It works without a server.

## Examples

```console
$ afakt version
dev
```

## See also

[afakt(1)](afakt.1.md)
