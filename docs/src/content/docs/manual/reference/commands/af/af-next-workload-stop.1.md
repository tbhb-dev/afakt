---
type: CLI Reference
title: af-next-workload-stop(1)
description: Stop a workload.
sidebar:
  label: af-next workload stop
tags: [af, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T21:45:58Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/af/workload/stop/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-workload-stop(1)

## Name

af-next-workload-stop - stop a workload

## Synopsis

```text
af-next [--socket PATH] workload stop ID
```

## Description

Asks the server to stop a workload and prints its ID and state.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

## Exit status

The command exits with status 4 when it needs a valid sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.
