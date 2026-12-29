---
type: CLI Reference
title: afaktup-service(1)
sidebar:
  label: afaktup service
  order: 1.8
description: Manage unattended updates for afakt.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-service(1)

## Name

afaktup-service - manage unattended updates for afakt

## Synopsis

```text
afaktup service COMMAND [ARGUMENT...]
```

## Description

Turns unattended updates for the current user's afakt installation on or off. Without a subcommand, `afaktup service` prints its help and exits with status 0.

Today only macOS has an active service manager driver. On Linux and Windows, both commands fail, because `afaktup` can't run by itself there yet. `enable` checks the installation first. Without one, it reports on every system that `afakt` isn't installed.

## Commands

[`afaktup service disable`](afaktup-service-disable.1.md)
: Stop updating afakt automatically.

[`afaktup service enable`](afaktup-service-enable.1.md)
: Start updating afakt every five minutes.

## Examples

```sh
afaktup service enable updater
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-service-enable(1)](afaktup-service-enable.1.md), [afaktup-service-disable(1)](afaktup-service-disable.1.md), [afaktup-update(1)](afaktup-update.1.md)
