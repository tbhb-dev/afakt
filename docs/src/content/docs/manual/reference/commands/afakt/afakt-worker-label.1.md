---
type: CLI Reference
title: afakt-worker-label(1)
sidebar:
  label: afakt worker label
  order: 5.3
description: Set or remove the labels of a worker.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T20:43:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker-label(1)

## Name

afakt-worker-label - set or remove the labels of a worker

## Synopsis

```text
afakt worker label NAME KEY=VALUE... KEY-...
```

## Description

Sets and removes the labels that people give a worker, such as `network=home` for the Mac in the study. The labels are on the [server](afakt-server-start.1.md#description) of this computer, so nobody has to sign in to the worker's computer. They stay when the worker or the server restarts, and [`afakt worker list`](afakt-worker-list.1.md) shows them. `NAME` is the worker's name or its ID. Run the command on the server's computer, as the server's user.

`KEY=VALUE` sets a label, also one that's there. `KEY-` removes one, and it's no error to remove a label that's absent. An empty value, as `KEY=` sets it, isn't the same as no label. One call changes all the labels that it names, or none of them.

A key starts with a lowercase letter and has 63 characters at most: lowercase letters, digits, `_`, `.`, and `-`. Values have 63 letters, digits, `_`, `.`, and `-` at most. The labels `os`, `architecture`, and `hypervisor` belong to the worker. For each worker, the server keeps up to 64 labels from people. The command refuses a wrong key or value, and a key that's there twice, before it asks the server.

The command looks up `NAME` once, and then changes that ID only, and never changes a new worker that has taken the name. If the worker changed meanwhile, the command reads the same ID again and tries once more. That keeps what others changed on other keys.

Sometimes one of your own keys has changed since the first read. If it now has what you asked for, that's fine. Otherwise, the command reports a conflict and doesn't change any label.

It prints the worker's name, its ID, and all the labels that people gave it. A removed worker that registers again is a new one, without these labels.

## Exit status

`0`
: Success. The labels on the worker are as you asked, even if this call had nothing to change. Help ends this way too.

`1`
: The command didn't change any label. `worker-not-found` means that no worker has this name or ID, or somebody else removed it meanwhile. With `label-conflict`, somebody else changed one of your keys. With `revision-mismatch`, the worker changed twice while the command ran, so run it again. A `workers-unavailable` error comes from a server that lacks [the direct connection to PostgreSQL](afakt-server-start.1.md#description).

`2`
: You interrupted the command. The server may have changed the labels already, so check with `afakt worker list`.

## Examples

Mark the Mac in the study, then drop the second label again:

```sh
afakt worker label studio network=home room=study
afakt worker label studio room-
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md), [afakt-worker-remove(1)](afakt-worker-remove.1.md)
