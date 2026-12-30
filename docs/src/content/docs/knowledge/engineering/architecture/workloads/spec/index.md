---
type: Architecture
title: The workload spec
description: The document that says what one workload runs. Has an example and a list of the pages about the fields, rules, volumes, and resources.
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

A spec describes one workload. afakt [stores the spec](../instances.md#the-template) as its caller wrote it, with the fixed defaults, and puts what it picks itself in the status. That way, a record always shows what ran.

[Workload model](../model.md) defines the terms.

## Pages

| Page | Covers |
| --- | --- |
| [Fields](fields.md) | Each field of a workload and of a container in the workload spec, with its meaning. |
| [Rules and limits](rules.md) | The rules that a workload spec has to follow, the limits of the document, and the order in which afakt checks them. |
| [Volumes](volumes.md) | The kinds of storage that the containers of a workload mount, how long each one lasts, and the files that a launcher can add. |
| [Resources](resources.md) | The size of a workload's virtual machine, the limits on its containers, and the sizes of its disks. |

## An example

A field that you leave out gets a default, as [The template](../instances.md#the-template) lists. This spec runs a test with a database beside it:

```yaml
resources: {vcpus: 4, memory: 8GiB}
lease: {ttl: 4h, idleTimeout: 30m}
activeDeadline: 1h
volumes:
  - {name: pgdata, scratch: {}}
  - {name: gomod, image: {ref: "ghcr.io/example/gomod:1", digest: "sha256:DIGEST"}}
initContainers:
  - name: db
    image: docker.io/library/postgres:18
    restartPolicy: Always
    ports: [5432]
    env: [POSTGRES_PASSWORD=test]
    startupProbe: {tcp: 5432}
    mounts: [{volume: pgdata, path: /var/lib/postgresql}]
  - name: migrate
    image: ghcr.io/example/tools:1
    command: [make, migrate]
    workingDir: /workspace
    mounts: [{volume: workspace, path: /workspace}]
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
    workingDir: /workspace
    env: [CI=1]
    mounts:
      - {volume: gomod, path: ~/go/pkg/mod}
```

The database `db` is a sidecar and starts first. When its port accepts connections, `migrate` runs. If that ends with exit code 0, `main` starts.

## Specs of agents

A workload spec has no fields for agents. Instead, a task or conversation has a [template](../instances.md#the-template) at `spec.workload.template`, as a Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/) contains the template of its pod. The server fills in the defaults and creates an ordinary workload.
