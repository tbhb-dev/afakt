---
type: CLI Reference
title: afaktup(1)
sidebar:
  label: afaktup
  order: 9
description: Install and update afakt for the current user.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup(1)

## Name

afaktup - install and update afakt for the current user

## Synopsis

```text
afaktup [--version]
afaktup COMMAND [ARGUMENT...] [OPTION...]
```

## Description

`afaktup` manages afakt installations for the current user. Use `install` to set up afakt or repair it. Use `check` to see whether a release is available and `update` to apply it.

Without a command, `afaktup` prints its help and exits with status 0.

## Commands

[`afaktup check`](afaktup-check.1.md)
: Compare the installed `afakt` and `afaktup` with the newest release.

[`afaktup install`](afaktup-install.1.md)
: Install the newest release of `afakt`, or repair it.

[`afaktup service`](afaktup-service.1.md)
: Turn unattended updates on or off.

[`afaktup update`](afaktup-update.1.md)
: Move an existing installation to the newest release.

[`afaktup version`](afaktup-version.1.md)
: Print the version.

## Options

`--version`
: Print the version and exit, like `afaktup version`.

`-h`, `--help`
: Print help and exit. Every command accepts it.

## Exit status

These statuses apply to every command, unless its own page says otherwise.

`0`
: The command succeeded.

`1`
: The command failed, or its arguments or options were wrong.

`2`
: An interrupt stopped the command.

A failed command prints one line on standard error, in the form `error: KIND: MESSAGE`. A wrong argument or option has the kind `usage`. Most other errors have the kind `failure`.

## Examples

Install `afakt`:

```sh
afaktup install
```

Look for an update:

```sh
afaktup check
```

Print the version:

```sh
afaktup version
```

## See also

[afaktup-check(1)](afaktup-check.1.md), [afaktup-install(1)](afaktup-install.1.md), [afaktup-service(1)](afaktup-service.1.md), [afaktup-update(1)](afaktup-update.1.md), [afaktup-version(1)](afaktup-version.1.md)
