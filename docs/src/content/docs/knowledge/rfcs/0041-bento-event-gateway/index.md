---
type: RFC
title: External event gateway
description: Replace afakt's in-server GitHub webhook receivers with a standalone custom `Bento` gateway that publishes compact CloudEvents to NATS JetStream.
x-afakt-id: 01mba1719tfhca0axbprxdz96g
x-afakt-label: RFC-0041
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon-high
  at: "2027-01-02T01:50:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# External event gateway

## Problem

On `main`, afakt has two handwritten Go GitHub webhook receivers inside its server binaries. `afakt-server` contains 505 non-test lines across `internal/adapter/inbound/webhook/`, `internal/adapter/inbound/httpapi/webhook.go`, and `internal/adapter/outbound/nats/external.go`. `afakt-server-next` adds 820 non-test lines under `internal/modules/github/`.

Running intake inside `afakt-server` places untrusted internet traffic beside model credentials, the secret store, the database, and workloads ([R19](../../engineering/security/threats/receiver-takeover.md)). Restarts of `afakt-server` drop deliveries, and every new event source needs custom Go code.

This RFC adopts `Bento` (`github.com/warpstreamlabs/bento`) as afakt's external event gateway, removing afakt's own GitHub receivers and translating GitHub webhooks into CloudEvents 1.0 first. It works out deployment, rule enforcement, secrets, and cutover.

## Proposal

![GitHub webhooks cross the Internet over HTTPS to a proxy or tunnel, which forwards POST webhooks to afakt-gateway over HTTP. A Go HTTP guard checks limits and HMAC before a pipeline translates events to CloudEvents and publishes them over NATS JetStream to AFAKT_EXTERNAL_EVENTS for afakt-server.](./data-flow.d2)

**Run a standalone custom `Bento` binary, `afakt-gateway` (proposed), on every platform.** One process model covers Linux (`systemd`), macOS (`launchd`), Windows (Windows service manager), and Kubernetes (its own Deployment). Isolating intake from `afakt-server` confines a compromise ([R19](../../engineering/security/threats/receiver-takeover.md)) to the webhook secret and a publish-only NATS credential on `afakt.external.>`. Intake also survives `afakt-server` restarts.

**Build `afakt-gateway` from `public/service` with `components/pure` and `components/nats`, fronted by a thin Go HTTP guard.** Live trials of `Bento` `v1.23.0` against loopback NATS JetStream on macOS arm64 ([trial results](../../engineering/architecture/github-webhooks/bento-trials.md)) established two constraints:

- **Stock `components/all` is too heavy.** It links 3,507 packages across 392 modules into a 229 MiB stripped binary (328 MiB with symbols). Linking only `components/pure` and `components/nats` shrinks the binary to 25 MiB stripped (36 MiB with symbols), 82 non-stdlib modules (37 net-new beyond `go.mod`), and 36.1 MiB idle resident memory.
- **Stock `http_server` breaks eight rules of [Receiving webhooks](../../engineering/architecture/github-webhooks/receiving.md).** It reads bodies with unbounded `io.ReadAll`, lacks header, body-time, connection, and ten-body limits, and parses `multipart/` before signature checks (returning `200` on malformed unsigned multipart). `Bloblang` `==` isn't constant time, rate limits run pre-signature or block until `408`, NATS outages return `408`, and refusal logs don't coalesce.

A 180-line Go HTTP guard enforces listener, size, concurrency, constant-time HMAC, post-signature `503` rate, and refusal-log rules before passing verified raw bytes to `StreamBuilder.AddProducerFunc`. The YAML pipeline handles routing, `Bloblang` validation and CloudEvents 1.0 translation, signed-body deduplication (`Nats-Msg-Id`), and JetStream publishing. Events stay under 8 KiB with identifiers, commit hashes, and timestamps only (`events-003`), so raw GitHub bodies never enter NATS. Hosted and Kubernetes modes connect over Transport Layer Security (TLS) with a publish-only credential, while embedded mode uses an opt-in authenticated loopback port on `afakt-server`.

**Delete both in-server receivers in one switchover (`changes-001`).** No server exposes webhooks today, and no reader consumes `AFAKT_EXTERNAL_EVENTS`.

See [deployment and dependencies](deployment-and-security.md), [rules and events](rules-and-events.md), and [migration and sources](migration-and-sources.md).

## Decisions to make

| Choice | Recommendation (proposed) | Strongest reason against |
| --- | --- | --- |
| Process model | Standalone `afakt-gateway` on Linux, macOS, Windows, and Kubernetes. | Adds a local service and an opt-in loopback NATS port in embedded mode. |
| Binary packaging | Custom binary with `public/service`, `components/pure`, and `components/nats`. | Builds a binary in afakt's release instead of pulling upstream `bento`. |
| HTTP intake | ~180-line Go HTTP guard feeding `AddProducerFunc`. | Keeps Go guard code, though stock `http_server` breaks eight rules. |
| Event payload | Compact translated CloudEvents (`events-003`), never raw bodies. | Readers call GitHub's API for titles, comments, and diffs. |
| Payload size cap | Standardize on 2 MiB (`afakt-server-next` and `test/perf/webhooks`). | Drops rare signed deliveries over 2 MiB to scheduled comparison. |
| Webhook secret home | File, `systemd-creds`, or Kubernetes Secret on `afakt-gateway`, outside afakt's main store. | Operators rotate webhook secrets outside `afakt secret`, though compromise can't reach model keys. |
| NATS timeout retry | Accept `nats_jetstream` background retry after a 4 s HTTP `503`. | A timed-out delivery can appear once NATS returns. A 40-line `nats.go/jetstream` output avoids that. |
