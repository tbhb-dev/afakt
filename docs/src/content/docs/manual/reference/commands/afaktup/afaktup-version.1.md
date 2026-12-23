---
type: CLI Reference
title: afaktup-version(1)
sidebar:
  label: afaktup version
  order: 2
description: Print the afaktup version.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-23"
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

It doesn't read settings and doesn't make network requests.

## Examples

```console
$ afaktup version
dev
```

## See also

[afaktup(1)](afaktup.1.md)
