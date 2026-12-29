---
type: CLI Reference
title: afaktup-check(1)
sidebar:
  label: afaktup check
  order: 1.5
description: Compare the installed afakt with the newest release.
tags: [afakt, cli, afaktup]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-24T19:20:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afaktup-check(1)

## Name

afaktup-check - compare the installed afakt with the newest release

## Synopsis

```text
afaktup check [--json | --plain | --format FORMAT]
```

## Description

Reads the signed list of releases at `https://releases.tbhb.dev/afakt`, and compares the newest release with the versions that `afaktup` installed for the current user. It doesn't install or change a program. An `afakt` that you installed another way doesn't count.

The output has three lines:

`afakt`
: The version of the installed `afakt`, or `not installed`.

`afaktup`
: The version of the installed `afaktup`, or `not installed`. It can differ from the `afaktup` that runs the check, which [`afaktup version`](afaktup-version.1.md) prints.

`newest`
: The version of the newest release.

There's an update when `afakt` or `afaktup` is missing or older than the newest release. `check` then also downloads the release's signature and verifies it, but not the release itself. If the signature is wrong, `check` fails.

`check` needs a network connection, and ends after ten minutes. If a download fails, the error [has the server's host](afaktup.1.md#failed-downloads). It keeps what it learned about the list and its signers in the folder `state`, and refuses a list that's older than the one it saw before. On a Mac, that folder is in `~/Library/Application Support/dev.afaktup`. On Linux, it's `$XDG_DATA_HOME/afaktup/state`, or `~/.local/share/afaktup/state` without that variable.

## Options

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write the three lines, even for an agent.

`--format FORMAT`
: Write `human`, `plain`, or `json`. The first two are the same here. Without one of these three options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, and plain text elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, and these versions: `current` for the installed `afakt`, `updater` for the installed `afaktup`, and `newest`. A missing program has an empty string as its version. The last field, `update`, is `true` when there's an update.

`check` also reports a failure as JSON, on standard error. That includes a wrong option or argument. Only output options that contradict each other, such as `--json --plain`, give an error in plain text.

## Exit status

`0`
: `afakt` and `afaktup` are up to date.

`1`
: `check` couldn't read the list or the installed versions, the release's signature is wrong, or an option was wrong. The error is on standard error, and standard output is empty.

`2`
: An interrupt stopped the check.

`100`
: There's an update, or `afaktup` hasn't installed anything yet. This isn't an error, so `check` doesn't print one.

## Examples

Look for an update:

```console
$ afaktup check --plain
afakt    not installed
afaktup  not installed
newest   v0.1.0-dev.3685+d99436e
```

## See also

[afaktup(1)](afaktup.1.md), [afaktup-install(1)](afaktup-install.1.md), [afaktup-version(1)](afaktup-version.1.md)
