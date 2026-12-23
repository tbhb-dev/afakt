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
    at: "2026-12-23T04:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-update(1)

This page is a draft of a command that nobody has built. Its name and options can still change (proposed).

## Name

afakt-secret-update - change the description or the expiry date of a secret

## Synopsis

```text
afakt secret update NAME [--description TEXT] [--expires DATE | never]
                    [--dry-run] [--json]
```

## Description

Changes what afakt says about a secret, and prints the old text and the new one. To replace the value, use [`afakt secret rotate`](afakt-secret-rotate.1.md). You can't change the name or the type.

## Options

Give at least one of the first two.

`--description TEXT`
: The new note for people. An empty text removes the old one. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`, or `never` to stop the warnings. The value itself ends when the service says so.

`--dry-run`
: Show the change without making it.

`--json`
: Write the changed secret as JSON, in the form of [afakt-secret-view(1)](afakt-secret-view.1.md#json-output).

## Exit status

`0`
: The secret has the new description or date.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret update anthropic-ci --expires 2027-12-31
Updated anthropic-ci.
Expires: 2027-06-30 -> 2027-12-31
```

## Failures

`usage`
: The command got neither `--description` nor `--expires`, or the date isn't a date.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
