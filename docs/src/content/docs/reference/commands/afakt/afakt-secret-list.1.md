---
type: CLI Reference
title: afakt-secret-list(1)
sidebar:
  label: afakt secret list
  order: 7.2
description: List secrets with their type, state, and expiry.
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

# afakt-secret-list(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-list - list secrets with their type, state, and expiry

## Synopsis

```text
afakt secret list [--type TYPE] [--state STATE] [--limit N]
                  [--json | --plain | --format FORMAT]
```

## Description

Lists the secrets of the project by name. It reads only the server's database, so it works even when the keychain doesn't. It never shows a value.

The table has these columns:

`NAME`
: The name of the secret.

`TYPE`
: The provider that created it.

`STATE`
: `ready`, `unchecked`, `needs-rotation`, or `missing`. For the last two, run [`afakt secret rotate`](afakt-secret-rotate.1.md). [afakt-secret-view(1)](afakt-secret-view.1.md) explains each state.

`EXPIRES`
: The date when the value ends. A `~` before it means that the date is an estimate. Without a known date, the column shows `-`.

`LAST USED`
: The time since a part of the server last used the secret, or `never`.

When there are no secrets, a note on standard error says so. The same place has a warning for each secret that expires within 30 days.

## Options

`--type TYPE`
: Show only secrets of this type, such as `codex-login`.

`--state STATE`
: Show only secrets in this state.

`--limit N`
: Show at most `N` secrets. The default is 30. When there are more, a note on standard error gives the total.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write the table as plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these options, `AFAKT_OUTPUT` sets the format.

## JSON output

One object with `schema_version`, which is `v1`, and `secrets`, a list in the same order as the table. Each secret has the fields of [afakt-secret-view(1)](afakt-secret-view.1.md).

## Exit status

`0`
: The command wrote the list, even if it's empty.

`1`
: The command failed, or an option was wrong.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret list
NAME            TYPE                     STATE           EXPIRES      LAST USED
anthropic-ci    anthropic-api-key        ready           2027-06-30   3h
claude-primary  claude-code-oauth-token  ready           ~2027-01-14  2m
codex-primary   codex-login              needs-rotation  -            1d
warning: claude-primary expires in 22 days. Run: afakt secret rotate claude-primary
```

Print the names of the secrets that need a person:

```sh
afakt secret list --state needs-rotation --json | jq -r '.secrets[].name'
```

## Failures

`server-unreachable`
: Start the server with `afakt server start`, or check `AFAKT_SERVER`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md)
