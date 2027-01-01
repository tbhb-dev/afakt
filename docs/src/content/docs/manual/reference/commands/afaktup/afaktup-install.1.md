---
type: CLI Reference
title: afaktup-install(1)
sidebar:
  label: afaktup install
  order: 1.6
description: Install the newest release of afakt, or repair it.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-26"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T01:09:59Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-install(1)

## Name

afaktup-install - install the newest release of afakt, or repair it

## Synopsis

```text
afaktup install
```

## Description

Installs all programs of the newest release for the current user, and adds the commands `afakt` and `afaktup` to `~/.local/bin`. [`afaktup update`](afaktup-update.1.md) doesn't change these commands. `install` prints the version of the installed `afakt` on standard output, and everything else on standard error. If that folder isn't on your `PATH`, or another `afakt` comes first there, a warning says so.

`install` needs a network connection. It has ten minutes before it downloads the release, and ten more after that. A slow download doesn't count toward them, and goes on while data keeps coming, for up to six hours. [afaktup(1)](afaktup.1.md#time-limits) has the details.

It verifies the release's signature before it downloads the release. Then it starts each new program except `afaktup` once, with `--version`. `afakt` changes to the new version only if `afakt`, `afakt-server`, `afakt-worker`, and `afakt-workload` are there, and every program starts and reports the release's version. Cloud Hypervisor, in a release for Linux, has a version of its own. Otherwise the version that you had stays. Before `afaktup` changes to the new version, it runs `check --json` in an empty home folder with a copy of the state. That check has to find and verify a release. If one of the two fails its trial, the other can still change. If another `afaktup` is changing the installation, `install` waits for it.

On a first install, you can run `afakt` as soon as its trial passes. If the later `afaktup` trial fails, use your downloaded copy of `afaktup` to run `install` again.

Run `install` again at any time. It downloads the newest listed release if it's the current version of `afakt` or if either command would move to it. This restores programs that are missing or damaged, and adds a command that's missing. If an earlier run stopped partway, `install` finishes the work. Each command that's newer than the list stays on its version. Each version has a folder of its own, so programs that run keep working, and `install` removes old versions that no program runs from. On a Mac, the versions are in `~/Library/Application Support/dev.afaktup`. On Linux, they're in `$XDG_DATA_HOME/afaktup`, or `~/.local/share/afaktup` without that variable.

`install` doesn't turn on automatic updates.

## Files in the way

`install` never replaces a file that `afaktup` didn't put there. If `~/.local/bin` already has another `afakt` or `afaktup`, `install` names it and stops before it downloads anything. Move the file away and run `install` again:

```sh
mv ~/.local/bin/afakt ~/.local/bin/afakt.old
afaktup install
```

The same happens after your home folder moved, because the old links lead to the old folder. Delete them, and run `install` again.

## Exit status

`0`
: You have the newest release, or a version that's newer than the list.

`1`
: The installation failed, for example because a file is in the way or a time limit passed. The error is on standard error. An argument is an error too.

`2`
: An interrupt stopped the installation. Run `install` again to finish it. If you had an older version, that one or the new one works meanwhile.

## Examples

Install `afakt`, or repair it:

```console
$ afaktup install
downloading v0.1.0-dev.4156+7183bfb (82 MB)
v0.1.0-dev.4156+7183bfb
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-check(1)](afaktup-check.1.md)
