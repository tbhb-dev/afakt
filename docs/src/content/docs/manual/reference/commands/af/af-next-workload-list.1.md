---
type: CLI Reference
title: af-next-workload-list(1)
description: List workloads.
sidebar:
  label: af-next workload list
tags: [af, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T21:45:58Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/af/workload/list/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-workload-list(1)

## Name

af-next-workload-list - list workloads

## Synopsis

```text
af-next [--socket PATH] workload list [--limit N] [--after ID]
```

## Description

Lists workloads with their ID, phase, image, and age. Use `--limit N` to limit the page and `--after ID` to continue after a workload.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

## Exit status

The command exits with status 4 when it needs a valid sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.
