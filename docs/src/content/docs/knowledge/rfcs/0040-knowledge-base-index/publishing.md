---
type: RFC Page
title: Publishing and embeddings
description: Proposes how the daemon publishes central entries and how model outages and private edits are handled.
x-afakt-id: 01mb9qac8hf7kvq074vac47fqz
x-afakt-relations: {part-of: [index.md]}
generated: {by: codex/gpt-6.2-sol, at: "2027-01-01T22:52:00Z"}
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publishing and embeddings

## Deployment

**Decided.** `afakt-kb` in `internal/modules/knowledge` consumes pushes to `main` through NATS. It indexes them and serves the knowledge base's embedding requests for queries and local sections. Only afakt's server contacts the inference server.

**Decided.** Cap the embedding VM at 8 GB of RAM. GPU use has no limit.

**Proposed.** Hosted mode runs a separate Linux daemon with NATS JetStream and PostgreSQL. It calls the authenticated model API on `afakt-server`. Embedded mode runs the worker inside the server with built-in NATS and SQLite. It calls the same model API in process.

Both modes expose the same REST routes. The server applies model policy and rate limits before calling inference over gRPC.

![The server receives push webhooks and publishes to NATS. The worker consumes push events and writes the index. The server provides fragments to the command-line client. Only the server connects to inference.](./deployment.d2)

## Publication and repair

**Proposed.** Verify webhook deliveries at intake. On a push event or reconciliation, the worker parses changed blobs from the trusted Git source's current `main`. One transaction publishes the text fragments and the manifest. Duplicate events are safe. Serialize publication per repository so a delayed event can't replace a newer view with its old payload. Acknowledge the event after the transaction. Keep pending embedding work in the database with the published view. Text publication continues during a model outage. Workers send batches through the model API and back off on failure. When a vector returns, the worker stores it under its section and recipe.

Reconcile each tracked repository every ten minutes to cover lost deliveries and embedded servers without a webhook address. Serve the last complete text manifest while catching up. Keep current fragments and vectors plus those needed by active reads. A daily sweep removes old fragments and vectors with no current reference after 14 days without a reference or read.

## Uncommitted text

**Proposed.** Send changed sections and queries to afakt's server for embeddings. Check repository and model permissions first. Only the request handler and the configured local inference service process the input. The request has a 30-second deadline. Release input and vector buffers when it ends, including on cancellation. The daemon's persistent queue accepts sections from trusted `main` only.

Keep caller and repository IDs, timing, item counts, and outcome in restricted operational records for 14 days, accessible to server administrators. Exclude text, content hashes, and vectors from stored records, logs, and traces. Return the vector only to the caller and keep its local copy in that worktree's index. Repository readers can fetch vectors from published `main` sections. They have no lookup for another caller's uncommitted inputs or vectors.

## What still works

**Proposed.**

| Failure | Central index | Local index |
| --- | --- | --- |
| afakt's server is unreachable | The hosted daemon can publish text if NATS, Git, and the database remain reachable. In embedded mode the worker stops with the server. | Use local fragments and parse the current files for text and links. Compare with the last known `main` when available. Vector lookup needs a matching cached query vector and matching section vectors. |
| The model is unavailable | Publish text and links, and keep pending sections for retry. | Continue text and link lookups. Use matching cached vectors where present. |
| A push webhook fails to arrive | Reconciliation checks the authoritative Git head and publishes it on the next successful pass. | Index the worktree as usual. Central freshness information reflects the last published commit. |
| The local index is missing or corrupt | Central entries remain available. | Rebuild the local index. `af kb grep` can read the current files while it rebuilds. |
