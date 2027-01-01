---
type: CLI Reference
title: af-next-workload-logs(1)
description: Show workload output.
sidebar:
  label: af-next workload logs
tags: [af, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T21:45:58Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/af/workload/logs/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-workload-logs(1)

## Name

af-next-workload-logs - show workload output

## Synopsis

```text
af-next [--socket PATH] workload logs [--follow] ID
```

## Description

Copies the first instance’s standard output and standard error to the corresponding local streams. Use `--follow` to wait until both streams end.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

If the sign-in expires while following output, the workload continues on the server.

## Exit status

The command exits with status 4 when it needs a valid sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.
