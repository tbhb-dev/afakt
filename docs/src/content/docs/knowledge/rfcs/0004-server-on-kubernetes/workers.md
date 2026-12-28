---
type: RFC Page
title: Workers outside the cluster
description: What workers on their own hosts need from a server in a cluster, what's missing today, and what more than one server would need.
x-afakt-id: 01mayprfayfsbbsdc4zy8xsc0y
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
sidebar: {label: Workers, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workers outside the cluster

Workers start virtual machines, and for that they run directly on their hosts. The chart leaves them out. `afaktup` installs and updates them.

## Connections of a worker

| A worker needs | Today | In a cluster |
| --- | --- | --- |
| Jobs | It polls Temporal | Temporal needs an address that the worker's host can reach. That's up to the operator |
| Model requests of its agents | Through a Unix socket of the server, forwarded over SSH | Doesn't work. A pod has no SSH, and the server has no network port for it |
| Sign-ins and keys for those requests | From the server's store | Doesn't work. On Linux, the server has no store |

In its first version, the chart runs a server that receives webhooks and runs workflows, and later serves the web UI. Agents need two more parts. The first is a store for secrets, and the second is a port for links.

## A store for secrets

A pod has no keychain. On Linux, where the server can't use one, the architecture proposes [encrypted files](../../engineering/architecture/secrets/stores.md#linux-server) with the key in a file that the platform mounts.

| Store | For | Against |
| --- | --- | --- |
| Encrypted files on a volume | Already proposed, also for a server without Kubernetes | A volume on a local disk ties the pod to one node |
| **Encrypted in the database (recommended)** | One adapter is enough for all servers without a keychain, also with SQLite. It works without a volume, and the pod can move to any node. More than one server could share the store | A backup of the database then contains encrypted values. After a restore, a sign-in can be older than the one that the provider last accepted, and a person signs in again |
| Secrets in Kubernetes | Nothing new to build for encryption | The server needs rights in the cluster, and works differently there than elsewhere |

In the first two, the operator creates the key as a Secret, and the chart only mounts it. Whoever has the key and the data has every secret, so the key doesn't belong in the same backup.

Before anyone builds a store, the secrets design has to decide this ([the issue](https://github.com/tbhb-dev/afakt/issues/2386)). The recommendation comes with these conditions:

- The cipher covers the item's key, and nobody can swap two rows.
- Each row says which key encrypted it. Otherwise, nobody can replace a leaked key.
- Each server has a key of its own. If somebody copies production's database to the test server, its values don't open there. Otherwise, both would renew the same sign-in.
- Only the server's database user can read the table.
- When a person deletes a secret, older backups still contain it. That person also revokes it at the provider.

## A port for links

The [deployment view](../../engineering/architecture/07-deployment-view.md#hosted-mode) already plans links from workers and workload supervisors to the server. For a cluster, that means:

- **A port of its own.** The port of the API ends each request after five seconds, but a link lasts for hours.
- **Transport Layer Security (TLS) ends at the server,** which checks the certificate of the worker. If a proxy did it, the server would have no proof of who's calling.
- **The way in passes bytes on,** without reading HTTP. The chart can offer a second Service and a `TLSRoute` with passthrough. A proxy for HTTP would also cut long streams.
- **After an update of the server, workers connect again.** Guests keep running meanwhile. A model request that was open fails, and the agent sends it again.

The port's design belongs to the links and to identity, not to the chart ([the issue](https://github.com/tbhb-dev/afakt/issues/2388)). The chart adds an object when the port exists.

## Versions

The server updates first, and workers follow. The architecture proposes that a server accepts workers of its own version and the one before. A test environment that takes every release can leave workers behind faster than that, so its workers have to take every release too.

## More than one server

With more than one server, an update would have no outage. The chart isn't what blocks it:

- One server holds the lock on the database.
- Links and sessions need an owner that another server can take over.
- An older and a newer server would use the database together during an update, so each change of the schema has to work with both.
- The servers need a shared store for secrets.

The first version of the chart has no setting for it. When the server allows it, a new release of the chart changes the strategy.
