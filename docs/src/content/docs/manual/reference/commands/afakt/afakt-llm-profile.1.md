---
type: CLI Reference
title: afakt-llm-profile(1)
sidebar:
  label: afakt llm profile
  order: 1.5
description: Manage LLM profiles, which are names for saved secrets.
tags: [afakt, cli, secrets]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T00:22:11Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-llm-profile(1)

## Name

afakt-llm-profile - manage LLM profiles

## Synopsis

```text
afakt llm profile create LLM-PROVIDER NAME [--secret SECRET]
```

## Description

An LLM profile is a name for one secret of an LLM provider, such as `claude-code:primary`. The provider comes before the colon, and a name that you choose comes after it. With two profiles, you can use two subscriptions of the same provider, such as `claude-code:work` and `claude-code:home`.

The server keeps profiles in its database, and the secrets in your keychain or, with [`AFAKT_SECRET_KEY_FILE`](afakt-server-start.1.md#environment), encrypted in the database too. Both are still there after a restart of the server, and you don't sign in again. A profile never contains the secret itself.

To use one, start a workload [with `--llm-profile`](afakt-workload-create.1.md#options).

## Commands

[`afakt llm profile create`](afakt-llm-profile-create.1.md)
: Create an LLM profile from a saved secret or a new Claude sign-in.

No command lists, changes, or deletes a profile yet.

## See also

[afakt-llm(1)](afakt-llm.1.md), [afakt-server-start(1)](afakt-server-start.1.md)
