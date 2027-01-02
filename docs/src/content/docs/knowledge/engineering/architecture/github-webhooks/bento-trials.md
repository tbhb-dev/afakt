---
type: Architecture
title: External event gateway trials
description: Live trial setup, reproducible inputs, and measured results for `Bento` v1.23.0 against a loopback NATS JetStream server.
x-afakt-id: 01mba172gmfyj8ke5abv2anhpz
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/0041-bento-event-gateway/index.md]
generated:
  by: antigravity/gemini-4-neon-high
  at: "2027-01-02T01:50:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Gateway trials, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# External event gateway trials

This page records the live trials backing [RFC 0041](../../../rfcs/0041-bento-event-gateway/index.md). Every test ran locally on macOS arm64 against loopback only, with a made-up 46-byte secret and made-up webhook bodies. The trials didn't contact GitHub. Linux and Windows were untried.

## Setup and how to repeat

1. Create a temporary directory outside the repository and initialize a Go module with Go 1.27.5, `GOPROXY=https://proxy.golang.org,direct`, and `GOSUMDB=sum.golang.org`.
2. Fetch `github.com/warpstreamlabs/bento@v1.23.0` (proxy-verified commit `9d736e455a13446d575cc32e575a9e78d0b03b6f`) and `github.com/nats-io/nats-server/v2@v2.15.3`.
3. Start an embedded `nats-server/v2` on `127.0.0.1` with JetStream enabled (`SyncAlways: true`) and create stream `AFAKT_EXTERNAL_EVENTS` (`afakt.external.>`, `MaxAge` 72 hours, `MaxBytes` 64 MiB, `MaxMsgSize` 9 KiB, `DiscardOld`, `Duplicates` 2 minutes, `FileStorage`).
4. Build three binaries from source:
   - `bento-full`: `service.RunCLI` importing `public/components/all`.
   - `bento-min` (Trial A): `service.RunCLI` importing `public/components/pure`, `public/components/io`, and `public/components/nats`.
   - `bento-afakt` (Trial B): `service.NewStreamBuilder` importing `public/components/pure` and `public/components/nats`, fronted by a ~180-line `net/http.Server` (`LimitListener(100)`, `MaxHeaderBytes` 12 KiB, 2 s header timeout, 3 s body deadline, 5 MiB `MaxBytesReader`, 10-buffer semaphore, constant-time `hmac.Equal`, post-signature `rate.Limiter(100, 100)`, one-per-minute refusal logger) calling `AddProducerFunc`.

### Key pipeline configuration used in the trials

Trial A ran `http_server` (`ws_path: ""`, `timeout: 4s`, `prefix_metadata_keys: true`) with `Bloblang` HMAC verification and `parse_json(use_number: true)`, feeding `output.fallback` over `nats_jetstream` with headers `Nats-Msg-Id: github:sha256:<body-sha256>` and `Nats-Expected-Stream: AFAKT_EXTERNAL_EVENTS`. Trial B ran the same `Bloblang` validation and CloudEvents mapping plus `output.switch` (`nats_jetstream` for valid `pull_request`, `reject` for ignored or invalid fields) behind `AddProducerFunc`.

## Build size, dependencies, and licenses

| Binary (macOS arm64, Go 1.27.5) | With symbols | Stripped (`-s -w`) | Modules | Packages | Idle resident memory | Burst resident memory |
| --- | --- | --- | --- | --- | --- | --- |
| `bento-full` (`components/all`) | 328 MiB | 229 MiB | 392 | 3,507 | Untried | Untried |
| `bento-min` (`pure` + `io` + `nats`) | 41 MiB | 28 MiB | 97 | 561 | 39.2 MiB | 73.4 MiB (200 concurrent) |
| `bento-afakt` (`pure` + `nats` + Go guard) | 36 MiB | 25 MiB | 82 non-stdlib (37 net-new vs `go.mod`) | 258 non-stdlib (660,577 non-test lines) | 36.1 MiB | 38.1 MiB (150 concurrent) |

All 82 non-stdlib modules in `bento-afakt` use licenses allowed by `dependencies-013` (39 `MIT`, 21 `Apache-2.0`, 20 `BSD`, and 2 unmodified `MPL-2.0`: `github.com/hashicorp/golang-lru/v2` and `github.com/hashicorp/golang-lru/arc/v2`). No copyleft or missing license files appeared.

## Live rule results

| Case | Input sent | Trial A (`bento-min` stock `http_server`) | Trial B (`bento-afakt` Go guard + `Bento`) |
| --- | --- | --- | --- |
| Valid signed `pull_request` with hostile title and body | Valid JSON + HMAC-SHA256 | `202` empty body in 8.7 ms, 1 CloudEvent stored on `afakt.external.github.1296269.pull`, no stranger text (failed `422` before adding `use_number: true` because `1296269` became `1.296269e+06`) | `202` empty body in 7.9 ms, 1 identical CloudEvent stored, no stranger text |
| Valid signed `ping` | Signed JSON, `X-GitHub-Event: ping` | `204` empty body, 0 new messages | `204` empty body, 0 new messages |
| Missing signature with 1 MiB body | No `X-Hub-Signature-256` | `401`, server read all 1,048,576 bytes | `401` unread with `Connection: close` |
| Empty secret | `WEBHOOK_SECRET=""` + signed request | `401` | `401` (verified in guard) |
| Wrong signature | Signed with different key | `401`, 0 new messages | `401`, 0 new messages |
| 6 MiB body (over 5 MiB cap) | Signed 6 MiB payload | `413` after buffering 6 MiB. Resident memory jumped from 39.2 MiB to 57.1 MiB | `413` unread. Resident memory stayed at 36.5 MiB |
| Malformed `multipart/form-data`, no signature | Invalid multipart body | `200` empty body (empty batch bypassed pipeline) | `401` empty body |
| Valid `multipart/form-data`, invalid signature | 2-part multipart body | `401` with multipart response body (split before signature check) | `401` empty body |
| Signed form body | `application/x-www-form-urlencoded` | `422`, logged `field=body` | `422`, logged `field=body` |
| Signed invalid `sha` or delivery ID | Bad SHA or bad `X-GitHub-Delivery` | `422`, logged field name only, 0 messages | `422`, logged field name only, 0 messages |
| Repeat signed body, new delivery ID | Same signed body, fresh ID | `202`, stream count stayed 1 (deduplicated via `Nats-Msg-Id`) | `202`, stream count stayed 1 |
| New signed body, borrowed delivery ID | Different body, reused ID | `202`, stream count rose from 1 to 2 | `202`, stream count rose from 1 to 2 |
| 20 KiB header (over 16 KiB limit) | Valid signed `ping` + 20 KiB header | `204` (accepted) | `431` (rejected) |
| Slow body (3.5 s, over 3 s limit) | Chunked over 3.5 s | `204` in 3.50 s (accepted) | `401` in 3.00 s (cut off) |
| Other routes (`/api/v1/projects`, `/ping`, `/post/ws`) | `GET` requests | `404` on all three when `ws_path: ""` and `http.enabled: false` | `404` on all three |
| Input rate limit (`count: 2`) | 2 unsigned then 1 signed | Unsigned got `401`. Signed got `429` with `Retry-After: 4` | Not used |
| Processor rate limit (`count: 1`, `timeout: 1s`) | 2 signed requests | First got `202` (0.8 ms). Second blocked and timed out `408` (1.00 s) | Post-signature guard burst (150 concurrent): 10 `202`, 140 fast `503` |
| NATS outage then restart | Stop NATS, send signed PR, restart NATS, send signed PR | `broker` gave `408` at 4.00 s then published both on return. Direct `fallback` gave `200` up, `503` when stream missing (503 ms), `408` when NATS down (4.00 s) | `503` empty body at 4.00 s. `202` in 15.2 ms on first request after NATS return (timed-out message also published on reconnect) |
| Refusal log coalescing | Repeated refusals within 15 s | 8 separate warning lines (1 per refusal) | 1 coalesced `refused webhooks` line plus 1 publish-error line |

## Untried items

- Running `afakt-gateway` on Linux (`amd64`) and Windows (`amd64`).
- `systemd-creds`, `launchd`, and Kubernetes `HTTPRoute` integration.
- Dual-secret rotation overlap and `SIGHUP` reload behavior.
- Exact `go_arch_lint` and Bazel `MODULE.bazel` build integration for the `Bento` transitive dependency graph.
