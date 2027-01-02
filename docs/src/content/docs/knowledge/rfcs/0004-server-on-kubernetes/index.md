---
type: RFC
title: The server on Kubernetes
description: Proposes a Helm chart for afakt's server, how Argo CD updates it, and the connection for workers outside the cluster.
x-afakt-id: 01mayprcn0eqbs4hep6hv4hxmb
x-afakt-label: RFC-0004
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:12:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T16:12:00Z"
tags: [deployment, server]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The server on Kubernetes

## Summary

1. **afakt gets a Helm chart for its server.** It works in anybody's cluster, and it's one more way to run the server. `--local` and a server without Kubernetes don't change.
2. **The chart runs one pod.** The server allows one instance for each database schema. During an update, the old pod stops before the new one starts. In a rehearsal, that took three to four seconds after a clean stop, and up to 50 seconds after others.
3. **PostgreSQL, Temporal, and NATS exist before the chart.** It takes their addresses and the names of existing Secrets. It installs none of them, and it never creates a Secret.
4. **The chart is part of each release.** It refers to the server's image by digest and says which database schema the server needs. The release signs it.
5. **Argo CD pins the chart by digest.** The job that commits a new digest checks the signatures first.
6. **Workers stay outside the cluster,** on their own hosts.

**What it can't do yet:** a server in a cluster can't run agents with models. On Linux it has no store for secrets, and it has no network port for workers. Any server on Linux has these two gaps today. [Workers outside the cluster](workers.md) describes what has to come first.

## The parts

![In a cluster, a route sends requests from people and GitHub to one pod with afakt-server. The server uses PostgreSQL, Temporal, and NATS, which can run inside or outside the cluster. In this design the server alone runs the Temporal workflows. From their own hosts, workers use the proposed link to report to the server and receive reservations and stops.](./cluster.d2)

| Part | Where it runs | Who installs it |
| --- | --- | --- |
| `afakt-server`, later with the web UI | One pod | The chart |
| PostgreSQL, Temporal, and NATS | In the cluster or outside it | The operator of the cluster |
| The way in from outside, such as a Gateway | In front of the pod | The operator. The chart can add a route to it |
| Argo CD and its settings | In the cluster | The operator |
| `afakt-worker`, `afakt-workload`, and the guests | On hosts outside the cluster | [`afaktup`](../../engineering/architecture/07-deployment-view.md#releases-and-updates) |

The chart contains no cluster, host, address, or account of an installation. Those belong in the operator's own repository, beside the settings for Argo CD.

## Pages

- [The chart](chart.md) describes the objects and values, the health checks, and the change that the server needs first.
- [Releases and updates](releases.md) follows a chart from the build to an update, and says when a rollback works.
- [Workers outside the cluster](workers.md) lists what workers need from the server, and what's missing.
- [Order of work and alternatives](steps.md) lists the pull requests with their tests. It also gives the options set aside.

## Questions

The operator agreed to all five recommendations.

| # | Question | Answer |
| --- | --- | --- |
| 1 | Is an outage for each update acceptable? After a clean stop it's about four seconds, otherwise about a minute. That's an estimate, and a large image or a change of the schema makes it longer | Yes, for now. [The rehearsal](steps.md#results-of-a-rehearsal) had an almost empty database, and step 1 makes the long outages shorter. The architecture assumes one server at first. More than one needs the work that [Workers outside the cluster](workers.md#more-than-one-server) lists |
| 2 | Where does a server in a cluster keep secrets? | Encrypted in PostgreSQL, with the key in a mounted file. [The comparison](workers.md#a-store-for-secrets) replaces the encrypted files that the secrets design proposes, because a volume can tie the pod to one node |
| 3 | How long does the registry keep an image and a chart? | 30 days, and [a size limit can remove one earlier](releases.md#how-long-a-release-stays) |
| 4 | Is the network policy on by default? | Yes. The server's port has no sign-in, and any pod in the cluster could connect to it without a policy |
| 5 | Can an older server continue the workflows that a newer one started? | Nobody has tested it. Until a test shows it, treat a rollback as safe only when both versions use the same schema and no agent is running |
