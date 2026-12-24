---
type: CLI Reference
title: afaktup-version(1)
sidebar:
  label: afaktup version
  order: 9.1
description: Print the afaktup version.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-24"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-version(1)

## Name

afaktup-version - print the afaktup version

## Synopsis

```text
afaktup version
```

## Description

Prints the version of the `afaktup` program on standard output, followed by a newline. A build without a release version prints `dev`.

It works without settings and without a network connection.

## Examples

```console
$ afaktup version
dev
```

## See also

[afaktup(1)](afaktup.1.md)
