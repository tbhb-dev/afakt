---
type: RFC Page
title: The chart
description: The objects and values of the chart, its health checks and secrets, and the change that the server needs first.
x-afakt-id: 01mayprdp7ewqtjr524xcjfp1n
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
sidebar: {label: Chart, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The chart

## Objects

| Object | Notes |
| --- | --- |
| Deployment | One pod, with the strategy `Recreate`. There's no value for the number of pods |
| Service | A port for the API, and later one for the web UI. Webhooks need a port of their own, which the chart doesn't have yet |
| ConfigMap | The server's `config.toml` |
| ServiceAccount | Without any rights, and without a token in the pod |
| NetworkPolicy | On by default. It lets in only what the values name |
| `HTTPRoute` | Optional. It attaches to a Gateway that already exists, and passes on only `POST /webhooks/github`, to the port for webhooks |

- **No Ingress object.** A cluster with another way in points it at the Service.
- **No autoscaler and no disruption budget.** With one pod, a budget could only block the maintenance of a node.
- **No hooks,** because [the server updates the database](releases.md#an-update-step-by-step) itself.

### One pod

The server takes a lock in PostgreSQL, and [a second server on the same schema refuses to start](../../../../../requirements/server/one-server-per-database.yaml). An update that starts the new pod first would never finish.

`Recreate` orders [only updates](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#recreate-deployment). When someone deletes a pod, or a node drains, the replacement can start while the old pod still has the lock. It then ends with `server-already-running`, and Kubernetes starts it again after a growing pause. The lock still prevents two servers, and the cost is time. In [a rehearsal](steps.md#results-of-a-rehearsal), the server answered again after about four seconds.

An update can meet a lock that's left over, too. When the old server's connection doesn't close properly, PostgreSQL keeps its lock for up to 40 seconds. That happened twice in the rehearsal, and took 41 and 50 seconds. Today, a new server then ends at once. In step 1, it [waits up to 45 seconds for the lock](https://github.com/tbhb-dev/afakt/issues/2400), which avoids Kubernetes' pauses.

### The pod

- It runs as the user 65532 with `runAsNonRoot: true` and `allowPrivilegeEscalation: false`, without capabilities, and with the default seccomp profile. It can't write to the root file system. That meets the [restricted standard](https://kubernetes.io/docs/concepts/security/pod-security-standards/) for pods.
- `/tmp` and `/var/lib/afakt` are empty volumes that end with the pod. With PostgreSQL, the server keeps nothing on disk that it needs again.
- `enableServiceLinks` is off. Otherwise, a Service with the name `afakt-server` puts `AFAKT_SERVER_PORT=tcp://…` into the pod. The server reads its port from that variable, and refuses to start.
- It asks for 384 MiB of memory with a limit of 1 GiB (proposed). A trial with embedded services measured 265 MiB under load. There's no limit for the CPU.

## Values

A schema checks the values. If an address is missing, Helm and Argo CD refuse to render the chart.

| Value | Required | Meaning |
| --- | --- | --- |
| `postgres.url` | Yes | The address, without a password |
| `postgres.directUrl` | Behind a connection pooler | The address for the lock |
| `postgres.passwordSecret` | Yes | The name and key of an existing Secret |
| `temporal.address`, `temporal.namespace` | Yes | |
| `nats.url`, `nats.credentialsSecret` | Yes | |
| `webhooks.github.secret` | No | The name and key of an existing Secret. Without it, the server refuses webhooks. A secret alone doesn't turn reception on |
| `networkPolicy.from` | Yes, unless the policy is off | Who can reach the port |
| `route.parentRefs`, `route.hostnames` | No | Turns the `HTTPRoute` on |
| `config` | No | More settings for `config.toml`, as TOML text in a string. Helm reads each number in the values as a float, so a map would turn `8443` into `8443.0`, which the server refuses |
| `image.repository`, `image.digest` | No | For a mirror. The release sets both |
| `resources`, `nodeSelector`, `tolerations`, `podAnnotations` | No | As in Kubernetes |

**The chart requires the services on purpose.** Without an address, the server starts a service of its own that loses its data when the pod ends. That's right for a first try on a laptop, and wrong in a cluster.

## The server's address

In a cluster, the server has to listen on the pod's address, which nobody knows before the pod starts. Its rules for addresses don't allow that today:

- `api_address` comes only from the configuration file, and has to be one IP address.
- An address also needs an entry in `unauthenticated_binds`.
- `0.0.0.0` isn't allowed at all. That protects every other installation, and it doesn't change.

**Proposed: two environment variables,** `AFAKT_SERVER_API_ADDRESS` and `AFAKT_SERVER_UNAUTHENTICATED_BINDS`, which replace the two settings. The [configuration guide](../../engineering/guides/configuration.md) already plans both names. Kubernetes can [put the pod's address](https://kubernetes.io/docs/concepts/workloads/pods/downward-api/) into both. A public address still isn't allowed. If the pods of a cluster have public ones, the chart doesn't work there before the server has a sign-in.

The web UI's own address needs the same, and so does the address for webhooks, `server.webhook_address`. Until then, an init container can write the file with the pod's address.

`kubectl port-forward` doesn't work with this, because it connects to the loopback address in the pod.

## Who can reach it

The API's port has no sign-in, and answers health checks. Signed webhooks arrive on a second port. Because the server opens it only with a `server.webhook_address`, a webhook secret alone no longer turns reception on, and the chart still has to get both. The web UI comes later on a port of its own, and can only read until afakt has a sign-in. Routes that change something or handle secrets answer only on a Unix socket, and the chart turns no socket on.

- **The network policy** lets in only the sources from the values. The schema refuses an empty source, because that would let in every pod. The policy needs a network plugin that enforces it. It separates pods from each other, but another network program on the node can accept traffic before the policy sees it. The rehearsal showed that.
- **The route** passes on only GitHub's webhooks, because its Gateway can be public. It has to lead to the port for webhooks, since the API's port no longer has that route. The web UI later gets a route of its own. With a shared one, one wrong value could publish a web UI without a sign-in.
- **A person who can read the Secrets or run a program in the pod** has the server's access to its database. Give those rights only to people who can administer afakt.

## Health checks

| Check | Asks | Settings (proposed) |
| --- | --- | --- |
| Startup | `/healthz` | Up to 10 minutes, because the server updates the database before it listens |
| Liveness | `/healthz` | Restarts the pod after a minute without an answer |
| Readiness | `/readyz` | Takes the pod out of the Service while PostgreSQL, Temporal, or NATS doesn't answer |

Liveness never asks `/readyz`, because a restart doesn't repair Temporal or NATS. The server uses them again as soon as they answer. For NATS, that needs [a fix](https://github.com/tbhb-dev/afakt/issues/2454) first: today, the server gives up after about two minutes and needs a restart.

**An outage of PostgreSQL ends the server,** because it can't prove anymore that it has the lock. Kubernetes starts it again, with [pauses that grow to five minutes](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#restart-policy). The server can return five minutes after the database.

## Secrets

The chart mounts each Secret as a file and passes only the path. That way, passwords don't get into the values, the rendered chart, or an environment variable. `fsGroup` gives the files to the server's group, with the mode `0440`. Kubernetes' usual `0644` would let every user in the container read them.

A new value needs a restart, because the server reads the PostgreSQL password and the webhook key only when it starts. Argo CD renders the chart without looking into the cluster, and doesn't notice that a Secret has changed. The operator restarts the pod. Tools exist that do it automatically, and `podAnnotations` is there for them.

Where the Secrets come from is up to the operator.

## Logs and metrics

The server writes its logs as JSON to the standard error stream, where the cluster collects them. It doesn't export metrics yet, so the chart has no objects for them.
