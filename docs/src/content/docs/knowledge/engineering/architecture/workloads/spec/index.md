---
type: Architecture
title: The workload spec
description: The document that says what one workload runs. Has an example and a list of the pages about the fields, rules, templates, volumes, and resources.
x-afakt-id: 01mb13ta9rfhksm8ecqanvp03g
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The workload spec

A spec describes one workload. afakt fills in the defaults and stores the result with the workload, so a record always shows what ran.

[Workload model](../model.md) defines the terms.

## Pages

| Page | Covers |
| --- | --- |
| [Fields](fields.md) | Each field of a workload and of a container in the workload spec, with its meaning. |
| [Rules and limits](rules.md) | The rules that a workload spec has to follow, the limits of the document, and the order in which afakt checks them. |
| [Templates](templates.md) | Named resources with versions that fill in part of a workload spec, and how their fields combine with those of the caller. |
| [Volumes](volumes.md) | The kinds of storage that the containers of a workload mount, how long each one lasts, and the files that a launcher can add. |
| [Resources](resources.md) | The size of a workload's virtual machine, the limits on its containers, and the sizes of its disks. |

## An example

The shortest spec is `type: empty`. This one runs a test with a database beside it:

```yaml
type: job
resources: {vcpus: 4, memory: 8GiB}
lease: {ttl: 4h, idle_timeout: 30m}
active_deadline: 1h
volumes:
  - {name: workspace, workspace: {}}
  - {name: pgdata, scratch: {}}
  - {name: gomod, image: {ref: "ghcr.io/example/gomod:1", digest: "sha256:DIGEST"}}
init_containers:
  - name: db
    image: docker.io/library/postgres:18
    restart_policy: always
    ports: [5432]
    env: [POSTGRES_PASSWORD=test]
    startup_probe: {tcp: 5432}
    mounts: [{volume: pgdata, path: /var/lib/postgresql}]
  - name: migrate
    image: ghcr.io/example/tools:1
    command: [make, migrate]
    working_dir: /workspace
    mounts: [{volume: workspace, path: /workspace}]
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
    working_dir: /workspace
    env: [CI=1]
    mounts:
      - {volume: workspace, path: /workspace}
      - {volume: gomod, path: ~/go/pkg/mod}
```

The database `db` is a sidecar and starts first. When its port accepts connections, `migrate` runs. If that ends with exit code 0, `main` starts.

## Specs of agents

A workload spec has no fields for agents. Instead, an [agent spec](../../agents/execution.md#the-agent-spec) can contain a workload spec, as a Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/) contains the template of its pod. The agents layer fills in the rest, such as the command and the security settings, and creates an ordinary workload.
