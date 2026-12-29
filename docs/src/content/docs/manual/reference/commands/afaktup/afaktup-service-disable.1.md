---
type: CLI Reference
title: afaktup-service-disable(1)
sidebar:
  label: afaktup service disable
  order: 1.82
description: Stop running afaktup update automatically.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-service-disable(1)

## Name

`afaktup-service-disable` - stop running afaktup update automatically

## Synopsis

```text
afaktup service disable updater
```

## Description

Stops the per-user `updater` scheduled job and removes its definition file.

On a Mac, `disable` unloads the LaunchAgent and removes `~/Library/LaunchAgents/dev.afakt.updater.plist`. If no definition exists, it succeeds only if `launchctl` answers (for example, saying the job is unknown or no user holds a screen session). If `launchctl print` refuses, the command fails. It refuses to delete a file that `afaktup` didn't write.

Linux and Windows aren't supported yet. There the command fails, also if no definition exists.

The command prints nothing on standard output or standard error on success.

## Exit status

`0`
: The updater schedule is off, or wasn't present.

`1`
: The argument isn't `updater`, the existing service definition isn't `afaktup`'s, the system has no active service driver yet, or the service manager couldn't stop the job.

`2`
: An interrupt stopped the command.

## Examples

```sh
afaktup service disable updater
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-service(1)](afaktup-service.1.md), [afaktup-service-enable(1)](afaktup-service-enable.1.md), [afaktup-update(1)](afaktup-update.1.md)
