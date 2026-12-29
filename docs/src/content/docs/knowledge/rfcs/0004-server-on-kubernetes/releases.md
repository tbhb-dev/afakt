---
type: RFC Page
title: Releases and updates
description: How the chart becomes part of a release, what happens in an update, and when a rollback works.
x-afakt-id: 01maypreq4e3dbraqb02d8w9gc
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
sidebar: {label: Releases and updates, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Releases and updates

## The chart in a release

Each release publishes one more artifact, `ghcr.io/tbhb-dev/charts/afakt-server`.

- **Its version is the release's version,** without the `v`. A registry tag can't contain a `+`, so Helm writes `_` there. Labels in Kubernetes can't contain it either, and the chart does the same.
- **It refers to the server's image by digest,** from the same build. Chart and image can't differ.
- **Chart and image get a cosign signature** from the release workflow. Today the server's image has none, although [the deployment view](../../engineering/architecture/07-deployment-view.md#releases-and-updates) says that each artifact has one.
- **It says which schema the server needs,** in the annotation `afakt.tbhb.dev/schema-version` (proposed). The build takes the number from the newest migration, and nobody writes it by hand.

The release job publishes the chart after the image, and before the Git tag. A release with a tag is then complete.

## How long a release stays

**Images and charts stay for 30 days.** A [size limit](../../../../../rules/engineering/releases-and-versioning.yaml) can remove one earlier. The newest ten releases are a minimum that stays whatever their size. When the pod moves to another node, Kubernetes downloads the image again. A rollback needs the old one too. With a limit of ten releases, a busy day could delete an image within hours. An installation that stays on one release for longer copies it to a registry of its own and sets `image.repository`.

## Argo CD

An `Application` points at the chart by digest. This is an example:

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: afakt-server
  namespace: argocd
spec:
  project: default
  destination:
    server: https://kubernetes.default.svc
    namespace: afakt
  source:
    repoURL: oci://ghcr.io/tbhb-dev/charts/afakt-server
    path: .
    targetRevision: sha256:DIGEST  # 0.1.0-dev.120+abcdef0
    helm:
      valuesObject:
        postgres:
          url: postgres://afakt@postgres.database.svc/afakt
          passwordSecret: {name: afakt-postgres, key: password}
        temporal: {address: "temporal.temporal.svc:7233", namespace: afakt}
        nats:
          url: nats://nats.nats.svc:4222
          credentialsSecret: {name: afakt-nats, key: credentials}
        networkPolicy:
          from:
            - namespaceSelector:
                matchLabels: {kubernetes.io/metadata.name: gateway}
  syncPolicy:
    automated: {prune: true, selfHeal: true}
```

**Why a digest, and not a version?** Argo CD doesn't check cosign signatures. A version is only a tag, and whoever can write to the registry can move it to another chart. With a digest, that doesn't work.

Whenever a release comes out, a job checks the signatures of the chart and the image. It accepts only afakt's release workflow on `main` as the signer, and only GitHub as the issuer. Then it commits the digest, with the version as a comment. Git also shows what ran when.

**Argo CD has to get this object from Git too.** The example only follows the chart. A second `Application`, which the operator creates once, points at the folder with this file and [applies its changes](https://argo-cd.readthedocs.io/en/stable/operator-manual/cluster-bootstrapping/). Without it, a commit with a new digest does nothing.

With Argo CD's [core install](https://argo-cd.readthedocs.io/en/stable/operator-manual/core/), `project: default` fails, because only the web server creates that project. Use an `AppProject` of your own.

Argo CD [allows a digest](https://argo-cd.readthedocs.io/en/stable/user-guide/oci/) for a chart in an OCI registry. In the rehearsal, that worked with a public chart.

### From test to production

1. The job commits the new release for the test environment.
2. Argo CD applies it.
3. Checks run against the test environment.
4. If they pass, the job commits the same digest for production.

Both environments use the same chart with different values. The jobs and the checks belong to the operator.

## An update, step by step

1. Argo CD applies the new Deployment.
2. Kubernetes takes the old pod out of the Service and sends it `SIGTERM`. The server finishes the open requests and pending saves, and then releases the lock. It has 120 seconds for that. Kubernetes' usual 30 can end it in the middle of a save.
3. Kubernetes starts the new pod.
4. The new server takes the lock and updates the database. Then it listens.
5. `/readyz` answers, and Kubernetes sends requests to the new pod.

Between steps 2 and 5, nobody answers.

- Webhooks from GitHub fail in that time, and GitHub doesn't send them again by itself.
- Workflows wait in Temporal.
- Guests on the workers keep running.

**Why the server updates the database, and not a job before it:** a job from a Helm hook would run while the old server still works with the tables. The server already updates them under a lock, and undoes an update that fails.

**If the new server doesn't start,** the outage lasts until someone acts, because the old pod no longer exists. Argo CD shows the state `Degraded`. The test environment has to catch such a release before production gets it.

**`SIGHUP` isn't used at first.** With it, the server waits without a time limit for the first moment with no counted API or model request. Today, each request ends within seconds and `SIGTERM` is enough. Model requests through a network port change that. The server then needs a time limit for this, and the image can specify `SIGHUP` as its stop signal.

## Going back

| Both releases need | Going back |
| --- | --- |
| The same schema | Revert the commit |
| Different schemas | Restore the database from a backup first. The older server refuses the newer schema, and says which version it needs |

- **The backup comes before the commit.** The job that commits a digest compares the two annotations first. If the schema changes, it commits nothing until there's a backup, because Argo CD applies a commit by itself. The new server could change the database before anybody reads the message.
- A restored backup brings old sign-ins back. A person may have to sign in again.
- After a failed update of the schema, the old schema is still there. A revert then works.
- Argo CD's own rollback doesn't work while it applies changes automatically. A revert in Git does.
