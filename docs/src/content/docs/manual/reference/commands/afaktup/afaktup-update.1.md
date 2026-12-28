---
type: CLI Reference
title: afaktup-update(1)
sidebar:
  label: afaktup update
  order: 1.7
description: Move an afakt installation to the newest release.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-update(1)

## Name

afaktup-update - move an afakt installation to the newest release

## Synopsis

```text
afaktup update
```

## Description

Updates `afakt` and `afaktup` for the current user. Run [`afaktup install`](afaktup-install.1.md) first. The command needs a network connection. It has ten minutes before it downloads a release, and ten more after that. A slow download doesn't count toward them, and goes on while data keeps coming, for up to six hours. [afaktup(1)](afaktup.1.md#time-limits) has the details.

Each of the two moves to a newer release only after its own trial succeeds. If one trial fails, the other can still move. Running programs keep using the version they started with.

`update` doesn't change the commands `afakt` and `afaktup` in `~/.local/bin`. Only [`afaktup install`](afaktup-install.1.md) adds them. If you removed a command, `update` doesn't add it again, and it doesn't replace a file of your own. If a first install stopped halfway, run `afaktup install`.

On success, `update` prints the version of `afakt` on standard output, including when the installation is already up to date. Progress and errors go to standard error.

## Retries

After a release fails, the next attempt for that release waits 10 minutes. Later waits are 20, 40, and then 60 minutes. The second attempt downloads the release again to restore damaged files, but only if `afakt` or `afaktup` still has to move to it. A newer release can start at once. Run `afaktup install` to skip the wait.

During the wait, `update` reports the minutes left, rounded up, and the local retry time with its time zone.

## Exit status

`0`
: The installed `afakt` and `afaktup` are each on the newest release, or on a version that's newer than the list.

`1`
: The update failed, a time limit passed, or the release is waiting for another attempt.

`2`
: An interrupt stopped the update.

## Examples

```console
$ afaktup update
v0.1.0-dev.4156+7183bfb
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-install(1)](afaktup-install.1.md)
