---
type: CLI Reference
title: afaktup-service-enable(1)
sidebar:
  label: afaktup service enable
  order: 1.81
description: Run afaktup update automatically every five minutes.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-service-enable(1)

## Name

afaktup-service-enable - run afaktup update automatically every five minutes

## Synopsis

```text
afaktup service enable updater
```

## Description

Registers a per-user scheduled job named `updater` that runs [`afaktup update`](afaktup-update.1.md) at once and every five minutes afterwards. Run [`afaktup install`](afaktup-install.1.md) first.

It refuses if `afakt` isn't installed. It checks only that both links lead to a version's folder, not the programs inside. [`afaktup install`](afaktup-install.1.md) repairs damaged files.

Don't turn automatic updates on yet, because the job can't replace a new `afaktup` that passes its check and then fails at each `update`.

The job invokes the `afaktup` executable through the installation's stable `updater` link. The scheduled definition never changes across updates. There's no `--now` option: enabling always starts the job at once, where the user session allows it.

The command prints nothing on standard output. If the system's service manager returns a note (for example, when no user holds a screen session on a Mac), that note goes to standard error.

On a Mac, `enable` writes a LaunchAgent at `~/Library/LaunchAgents/dev.afakt.updater.plist` and loads it with `launchctl`. If no user holds a screen session, it writes the file and succeeds with a note that the updater starts at the next sign-in. On Linux and Windows, this command isn't supported yet and fails with an error.

`enable` refuses to replace a service definition file that `afaktup` didn't write, and refuses a command path containing a control character on a Mac.

## Exit status

`0`
: The updater schedule is active (possibly waiting for the next sign-in on a Mac).

`1`
: `afakt` isn't installed, the argument isn't `updater`, the existing service definition isn't `afaktup`'s, the system has no active service driver yet, or the service manager refused the job.

`2`
: An interrupt stopped the command.

## Examples

```sh
afaktup service enable updater
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-service(1)](afaktup-service.1.md), [afaktup-service-disable(1)](afaktup-service-disable.1.md), [afaktup-install(1)](afaktup-install.1.md), [afaktup-update(1)](afaktup-update.1.md)
