---
type: CLI Reference
title: af-next-workload-view(1)
description: Show one workload.
sidebar:
  label: af-next workload view
tags: [af, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T21:45:58Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/af/workload/view/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-workload-view(1)

## Name

af-next-workload-view - show one workload

## Synopsis

```text
af-next [--socket PATH] workload view ID
```

## Description

Shows a workload and its first instance. Use `--json` to read both records as JSON.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

## Exit status

The command exits with status 4 when it needs a valid sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.
