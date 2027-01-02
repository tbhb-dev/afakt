---
type: RFC Page
title: Webhook rules and event shape
description: How every rule in receiving.md behaves in real `Bento` v1.23.0 trials, what enforcing each rule takes, and why events stay translated.
x-afakt-id: 01mba171xcendaeyykx5ds074g
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-4-neon-high
  at: "2027-01-02T01:50:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Rules and events, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Webhook rules and event shape

## Rules of `receiving.md`

Each rule ran against a real `Bento` `v1.23.0` binary built from Go's checksum-verified module and a loopback NATS JetStream server (`nats-server/v2` `v2.15.3`) on macOS arm64. Linux and Windows were untried. Full setup, config, and raw results live in [External event gateway trials](../../engineering/architecture/github-webhooks/bento-trials.md).

| Rule ([receiving.md](../../engineering/architecture/github-webhooks/receiving.md)) | Stock `http_server` (Trial A) | Proposed `afakt-gateway` (Trial B) |
| --- | --- | --- |
| Missing signature or secret (`401` unread) | **Fails unread.** Returns `401` after `io.ReadAll` reads 1 MiB. | **Passes.** `401` with `Connection: close` unread. |
| Oversize body (`413`) | **Fails memory cap.** Buffers 6 MiB (+17.9 MiB) before `413`. | **Passes.** Unread `413` plus `MaxBytesReader` (memory flat at 36.5 MiB). |
| In-memory body cap of 10 (`503` unread) | **Missing.** `http_server` doesn't cap concurrent body reads. | **Passes.** 10-buffer channel refuses excess with `503` unread. |
| Raw-byte constant-time HMAC before parsing | **Fails.** Parses `multipart/*` first (malformed unsigned returns `200`). `Bloblang` `==` isn't constant time (`arithmetic.go`). | **Passes.** `crypto/hmac.Equal` on raw bytes before any parser runs. |
| 100 signed/sec rate limit after signature (`503`) | **Fails.** `http_server.rate_limit` runs pre-signature with `429`. `rate_limit` processor blocks until `408`. | **Passes.** Post-signature `rate.Limiter` returns `503` at once. Unsigned traffic doesn't consume quota. |
| 100 connections, 16 KiB header (2 s), 3 s body | **Fails.** No limits set. Accepted 20 KiB header and 3.5 s body. | **Passes.** `LimitListener(100)`, `MaxHeaderBytes` (`431`), 2 s header and 3 s body deadlines (`401` at 3.0 s). |
| Single route, closed by default | **Passes with config.** `ws_path: ""` and `http.enabled: false` gave `404` on `/ping` and `/post/ws`. | **Passes.** `http.ServeMux` mounts only `POST /webhooks/github`. |
| `pull_request` `202`, other signed `204`, bad field `422` | **Passes with `use_number: true`.** Plain `parse_json()` turned 7-digit IDs into `1.296269e+06`. | **Passes.** `Bloblang` validates with `parse_json(use_number: true)` and returns field names only. |
| `202` after NATS confirm, `503` in 4 s on outage, reconnect | **Fails status.** `broker` timed out `408`. Direct `fallback` gave `200` up and `408` down (`output_jetstream.go` omits `nats.Context(ctx)`). Reconnect passed. | **Passes.** `202` after JetStream confirm, `503` empty body at 4.0 s on outage, `202` on first call after return. |
| Repeat deduplication by signed body | **Passes.** `Nats-Msg-Id: github:sha256:<hash>` deduplicated replays and kept new bodies with borrowed IDs. | **Passes.** Same `Nats-Msg-Id` header on `nats_jetstream`. |
| One refusal log line per minute | **Fails.** Logs every refusal (or none when turned off). | **Passes.** Coalesces `401`, `413`, `422`, and `503` counts into one warning per minute with latest `422` field. |
| Caller can't pick `traceparent` | **Fails by default.** `http_server` extracts inbound headers into spans. | **Passes.** Go guard strips inbound `traceparent`. |

**Effort to keep every rule.** Keeping all twelve controls takes about 180 lines of Go HTTP intake code in `cmd/afakt-gateway` calling `StreamBuilder.AddProducerFunc`. Without that guard, afakt loses eight controls and relies on an upstream proxy against body floods, slow-body attacks, multipart bypasses, timing leaks, and log floods.

**Body cap and timeout retry.** `main` disagrees on body cap: `internal/adapter/inbound/webhook/github.go` and `receiving.md` use 5 MiB, while `internal/modules/github/internal/adapters/webhook/receiver.go` uses 2 MiB to bound heap growth under ten concurrent bodies. This RFC proposes 2 MiB. Also, `nats_jetstream` doesn't cancel `PublishMsg` when `AddProducerFunc`'s 4-second context expires, so a delivery that got `503` during a brief NATS outage can still publish once NATS returns. External events are idempotent hints, so that's harmless. If operators want strict cancel-on-timeout later, a 40-line `nats.go/jetstream` custom output replaces `nats_jetstream`.

## Event payload: translated CloudEvents, not raw bodies

`afakt-gateway` keeps afakt's compact CloudEvent 1.0 format ([Event format](../../engineering/architecture/events/envelope.md), `api/events/v1/external-pull-changed.json`) and never publishes raw GitHub bodies:

- **Security (`events-003`, [R17](../../engineering/security/threats/strangers-text-in-a-webhook.md)).** Titles and comments come from untrusted GitHub users and can contain prompt injection. Translating in `afakt-gateway` drops free text before NATS, leaving validated numbers, commit hashes, UTC timestamps, and branch names for pushes.
- **Stream capacity and order.** `AFAKT_EXTERNAL_EVENTS` caps storage at 64 MiB and message size at 9 KiB, storing tens of thousands of hints. Raw GitHub bodies reach 25 MB and would evict days of events while tempting readers to trust out-of-order state.
- **Signed-body deduplication.** Hashing raw signed bytes inside `afakt-gateway` for `Nats-Msg-Id` satisfies `webhook-repeat-by-body` without storing raw payloads.
