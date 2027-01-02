---
type: RFC Page
title: Order of work and alternatives
description: The pull requests for the chart in order, what tests it, and the options set aside with the reason for each.
x-afakt-id: 01mayprfvte308hz43aqrmbjq7
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:12:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T16:12:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [deployment, server]
sidebar: {label: Order of work, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work and alternatives

## Steps

| Step | Contents | Needs |
| --- | --- | --- |
| 1. The server | [Variables for its address](https://github.com/tbhb-dev/afakt/issues/2448). In pull requests of their own, [the wait for the lock](https://github.com/tbhb-dev/afakt/issues/2400) and [the return to NATS after a long outage](https://github.com/tbhb-dev/afakt/issues/2454) | Nothing |
| 2. The image | The release [signs the server's image](https://github.com/tbhb-dev/afakt/issues/196), and [images stay for 30 days](https://github.com/tbhb-dev/afakt/issues/2387) | Nothing |
| 3. The chart | The chart in `deploy/helm/afakt-server`, with its tests | 1 |
| 4. The release | The release publishes and signs the chart | 2 and 3 |
| 5. The trial | An operator's test cluster moves from its own manifests to the chart | 4 |
| 6. [The store for secrets](https://github.com/tbhb-dev/afakt/issues/2386) | A design in the secrets architecture, and then the code | Nothing |
| 7. [The port for links](https://github.com/tbhb-dev/afakt/issues/2388) | A design with links and identity, and then the code | 6 |

After step 5, a server in a cluster does what a server on Linux does today. After step 7, it can run agents.

## Tests

The checks run with `bazel test`:

- **Helm's own check,** and the values' schema. A chart without an address for PostgreSQL, Temporal, or NATS has to fail.
- **The rendered objects.** The test uses a small and a full set of values. It compares the objects with files in the repository, and checks them against the schemas of Kubernetes.
- **The server accepts the chart's settings.** The test starts the server's configuration code with the rendered file and variables. A renamed setting then breaks the test, and not a cluster.
- **The image** in the chart comes from the same build.
- **The pod** meets the restricted standard, and the rendered objects contain no secret.

A test with a real cluster isn't part of the first version. The trial covers it.

## Results of a rehearsal

A small virtual machine ran Kubernetes 1.37, Argo CD 3.6, and the server's image from main, with manifests written by hand. Its database was almost empty.

| Tried | Result |
| --- | --- |
| Update with `Recreate`, three times | `/readyz` didn't answer for 3 to 4 seconds |
| Deleted pod, three times | `/readyz` answered again 3.2 to 4.2 seconds after the command |
| Old server's connection not closed properly, twice | The server was away for 41 and 50 seconds, because PostgreSQL still had its lock |
| PostgreSQL away for five minutes, once | The server restarted five times. `/readyz` answered 68 seconds after PostgreSQL did |
| Public chart by digest in Argo CD | It worked, with values from `valuesObject` |
| Secret with the mode `0440` and `fsGroup` | The server's user can read it, and can't write it |
| Network policy | Pods that it doesn't list can't connect |
| Init container that writes the pod's address | The server starts with it |

## Measurements in the trial

- The time without an answer from `/readyz`, in an update with a full database and after a drained node.
- The memory that the server uses when it's idle, and under load.
- What happens when PostgreSQL, Temporal, or NATS doesn't answer for five minutes, and how long the server takes to return.
- An update that changes the schema, and going back from it with a backup.
- The same checks as in the rehearsal, with this chart.

## The Helm program for step 3

The chart's tests run a pinned Helm 4.3.3, which `MODULE.bazel` downloads, and not `rules_helm`. `rules_helm` 0.39.0 knows Helm only up to 4.3.0, and 4.3.3 fixes seven security problems. The tests run on macOS and Linux, without a cluster.

## Alternatives

| Option | Why not |
| --- | --- |
| PostgreSQL, Temporal, and NATS as parts of the chart | Each has an operator or a chart of its own with backups and updates. A copy inside this one would make a removal of afakt a removal of its data |
| Plain manifests, or Kustomize | Every operator would copy them, and nothing checks the values. Argo CD can use a chart directly |
| An operator for Kubernetes with its own object types | It's a second program with wide rights, for one pod |
| A StatefulSet | It promises one pod at a time, also after someone deletes a pod. But when a node fails, its pod doesn't move until a person or another program confirms the failure. The lock already prevents two servers |
| Listening on all addresses in a pod | It would weaken a rule that protects every other installation |
| Workers in pods | They need to start virtual machines on macOS, Windows, and Linux hosts |
| A version, or a range of versions, in Argo CD | [A tag can move after the check](releases.md#argo-cd) |

## Records that follow

These records follow in the knowledge base.

| Kind | About |
| --- | --- |
| Requirement | The chart refuses to render without the addresses of PostgreSQL, Temporal, and NATS |
| Requirement | The server takes its address and the allowlist from the environment, with the same checks |
| Requirement | The chart says which database schema its server needs |
| Requirement | An image and a chart stay in the registry for 30 days, unless the size limit removes them earlier |
| Requirement | The release signs the server's image and the chart |
| Constraint | `Recreate` orders updates only, and not the replacement of a deleted pod |
| Constraint | Argo CD doesn't check cosign signatures |
| Constraint | Kubernetes puts a variable for each Service into a pod |
| Constraint | A network policy does nothing without a plugin that enforces it |
| Fault | The old pod still has the lock when the new one starts |
| Fault | The new version doesn't start, and the old pod no longer exists |
| Fault | The registry doesn't have the image anymore |
| Fault | A webhook arrives during an update, and GitHub doesn't send it again |
| Threat | Somebody moves a tag in the registry to another chart or image |
| Threat | A pod in the cluster connects to the port without a sign-in |
| Threat | Somebody reads the Secrets, or runs a program in the pod |

## Rulings

| Date | Who | Decision |
| --- | --- | --- |
| 2026-12-18 | The operator | The first version of afakt assumes one server |
| 2026-12-22 | The operator | Production follows the newest release that worked on the test server |
| 2026-12-28 | The operator | The server's components get a deployment with Helm and Argo CD. The worker is independent of it, outside Kubernetes |
| 2026-12-28 | The operator | Yes to the chart, with the answers to [the five questions](index.md#questions) |
