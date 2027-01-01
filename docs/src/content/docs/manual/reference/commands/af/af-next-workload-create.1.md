---
type: CLI Reference
title: af-next-workload-create(1)
description: Create a workload.
sidebar:
  label: af-next workload create
tags: [af, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T21:45:58Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/af/workload/create/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-workload-create(1)

## Name

af-next-workload-create - create a workload

## Synopsis

```text
af-next [--socket PATH] workload create --image REF [--vcpus N] [--memory SIZE] [--llm-profile PROVIDER:NAME] [--github-token SECRET] [-- COMMAND [ARG...]]
```

## Description

Creates a workload and prints its ID. Use an image reference with an `@sha256:` digest. Put `--` before the command and its arguments. Leave them out to use the image command. The default resources are 4 virtual CPUs and 6 GiB of memory.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

## Exit status

The command exits with status 4 when it needs a valid sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.
