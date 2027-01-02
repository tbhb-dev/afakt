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

**Decided.** Cap the embedding VM at 8 GB of RAM. GPU use has no limit.

**Proposed.** Hosted mode runs a separate Linux daemon with NATS JetStream and PostgreSQL. The daemon calls the authenticated model API on `afakt-server` in the recommended design. Embedded mode runs the worker inside the server with built-in NATS and SQLite, so it calls the API in process.

Both modes expose the same REST routes. Only afakt's server contacts inference over gRPC. It applies model policy and rate limits first.

For Git reads over HTTPS, the hosted worker uses a short-lived installation token scoped to the repository with read-only `Contents` permission. Who issues the token is open. On `main`, afakt accepts GitHub App secrets but has yet to request an installation token for a repository. In embedded mode the server reads the local Git repository it has configured.

![GitHub sends push webhooks to the server. The worker consumes events from NATS and reads GitHub over HTTPS in hosted mode. The worker writes the index, and the server returns fragments and vectors to the client. The client fetches the comparison commit from its Git remote. The server requests embeddings from inference over gRPC.](./deployment.d2)

## Publication and repair

**Proposed.** Add push webhook handling. The receiver on `main` processes only pull request events today. Verify push deliveries at intake and queue a refresh for the repository.

On a push or reconciliation, take the repository's publication lock before reading `main` from the trusted Git source. Hold the lock through the transaction that publishes the text fragments, manifest, and pending embedding work. Each delivery reads the current ref under the lock, so duplicate or delayed events are safe. Acknowledge delivery after commit. On startup and reconciliation, rebuild from Git when the format or recipe changes, even if `main` stays at the same commit. Publish text during model outages. Retry embedding batches with backoff and store results for the active recipe under their section IDs.

Reconcile each tracked repository every ten minutes to cover lost deliveries and embedded servers without a webhook address. Serve the last complete text manifest while catching up. Keep current fragments and vectors plus those needed by active reads. A daily sweep removes old fragments and vectors with no current reference after 14 days without a reference or read.

## Uncommitted text

**Proposed.** afakt's server checks repository and model permissions before sending worktree sections or queries for embedding. Only the request handler and local inference service process these inputs, with a request deadline of 30 seconds. Sections from trusted `main` alone enter the daemon's persistent queue.

`af` sends fragment requests only for blob IDs in the indexed manifest or the Git history of `main`. It parses untracked files and files with staged or unstaged changes locally. The Git blob IDs of those files stay on the computer, even when `af` sends sections for embedding.

Return vectors to the caller alone. The caller can keep a copy in its worktree index. At completion or cancellation, discard text, content hashes, and vectors throughout the service, down to any cached state that inference derived from the request. Bypass the model API cache. Keep an audit record with the caller, repository, model, request time, section count, and outcome. Exclude request text, its hashes, and vectors from the audit record, logs, traces, and metrics. Repository readers can fetch published vectors derived from trusted `main`.

## What still works

**Proposed.**

| Failure | Central index | Local index |
| --- | --- | --- |
| afakt's server is unreachable | The hosted daemon can publish text if NATS, Git, and the database remain reachable. In embedded mode the worker stops with the server. | Use local fragments and parse the current files for text and links. Compare with the last known `main` when available. Vector lookup needs a matching cached query vector and matching section vectors. |
| The model is unavailable | Publish text and links, and keep pending sections for retry. | Continue text and link lookups. Use matching cached vectors where present. |
| A push webhook fails to arrive | Reconciliation checks the authoritative Git head and publishes it on the next successful pass. | Index the worktree as usual. Central freshness information reflects the last published commit. |
| The local index is missing or corrupt | Central entries remain available. | Rebuild the local index. `af kb grep` can read the current files while it rebuilds. |
