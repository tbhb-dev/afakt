---
type: CLI Reference
title: afakt-secret-update(1)
sidebar:
  label: afakt secret update
  order: 7.4
description: Change the description or the expiry date of a secret.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T02:22:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-update(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-update - change the description or the expiry date of a secret

## Synopsis

```text
afakt secret update NAME [--description TEXT] [--expires DATE | never]
                    [--dry-run] [--json]
```

## Description

Changes what afakt says about a secret, and never the value. To replace the value, use [`afakt secret rotate`](afakt-secret-rotate.1.md).

Give at least one of `--description` and `--expires`. You can't change the name or the type. Create a second secret instead.

## Options

`--description TEXT`
: The new note for people. An empty text removes the old one. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`, or `never` to stop the warnings. This only changes the warnings. The value itself ends when the service says so.

`--dry-run`
: Show the change without making it.

`--json`
: Write the secret as JSON.

## Output

One line for each change. It shows the old text and the new one.

## JSON output

The same object as [afakt-secret-view(1)](afakt-secret-view.1.md), after the change.

## Exit status

`0`
: The secret has the new description or date.

`1`
: The command failed, or an option was wrong.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret update anthropic-ci --expires 2027-12-31
Updated anthropic-ci.
Expires: 2027-06-30 -> 2027-12-31
```

## Failures

`secret-not-found`
: No secret has this name. `afakt secret list` shows them all.

`usage`
: The command got neither `--description` nor `--expires`, or the date isn't a date.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
