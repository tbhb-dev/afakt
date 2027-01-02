---
type: RFC Page
title: Migration and adding sources
description: Which code, docs, requirements, faults, and alarms change or go, what receives webhooks during cutover, and what a second source needs.
x-afakt-id: 01mba1727bekxvy5z4hen6y5dv
x-afakt-relations: {part-of: [index.md]}
generated:
  by: antigravity/gemini-4-neon-high
  at: "2027-01-02T01:50:00Z"
tags: [afakt, events, github, architecture]
sidebar: {label: Migration and sources, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Migration and adding sources

## What goes, changes, and comes

Following `changes-001`, the change that introduces `afakt-gateway` deletes both in-server webhook receivers with no fallback flags, aliases, or dual-receiver window.

| Area | Goes | Changes | Comes |
| --- | --- | --- | --- |
| Go code | `internal/adapter/inbound/webhook/`, `httpapi/webhook.go`, `nats/external.go`, `internal/modules/github/internal/adapters/webhook/`, `github/internal/webhook/`, and server webhook wiring (`server.go`, `github/config.go`, `github/afaktserver/`) | `afakt-server` keeps `AFAKT_EXTERNAL_EVENTS` stream setup (gateway needs publish rights only) and adds an opt-in authenticated loopback NATS port | `cmd/afakt-gateway` (Go HTTP guard, `public/service` wiring, GitHub `Bloblang` pipeline), `afaktup` units, and Kubernetes Deployment, Service, `NetworkPolicy`, and `HTTPRoute` |
| Tests | Deleted receiver unit, limit, and `test/perf/webhooks/` tests | Server tests drop webhook port checks | Unit, limit, outage, repeat-by-body, and memory tests on `cmd/afakt-gateway` |
| Requirements | None | Move `webhook-forged`, `webhook-stored-before-answer`, `webhook-limits`, `webhook-address`, `webhook-repeat-by-body`, and `event-without-content` to `gateway` with 2 MiB cap. Server event requirements (`event-for-each-change` to `service-comes-back`) don't change | Follow-up draft PR adds `systems/gateway.yaml` and a draft requirement for opt-in authenticated loopback NATS (`derived-from`) |
| Security | None | Update `C19`, `AF14`, `TB13`, threat model pages, and `R14` to `R19` for `afakt-gateway`, lowering residual risk on `R19` | Trust boundary page from `afakt-gateway` to NATS |
| Faults and alarms | None | Update `github-webhook-unreadable.md` and `event-stream-unavailable.md`. Keep planned missed-webhook alarm in the integration service | Draft fault for gateway-to-NATS unreachable or unauthorized |
| Docs and manuals | Drop proposed `github-webhook-secret` from main secret store plan (`secrets/types.md`, `integration-service/calls.md`) | Update `github-webhooks/`, `events/{index,delivery}.md`, `05-building-block-view.md`, `07-deployment-view.md`, RFC 0004 `chart.md`, `events/external-pull-changed.yaml` (`sent-by`), `afakt.toml(5)`, and `afakt-server-start(1)` | Manual page `afakt-gateway(1)` |

## Order and what receives webhooks during cutover

On `main`, [GitHub webhooks overview](../../engineering/architecture/github-webhooks/index.md#today) notes that neither server exposes `/webhooks/github` to the internet yet, and no reader consumes `AFAKT_EXTERNAL_EVENTS`. No server receives production webhooks during cutover.

1. **Swap code in one change (`changes-001`).** Add `cmd/afakt-gateway` and the opt-in loopback NATS port while deleting both in-server receivers and their webhook settings.
2. **Update docs and draft records.** Update architecture, security, fault, event catalog, and manual pages, then open the follow-up draft requirements PR under `docs/src/requirements/`.
3. **Wire deployment and open the route.** Include `afakt-gateway` in releases, `afaktup`, and the Helm chart, then point the Cloudflare tunnel or Kubernetes `HTTPRoute` at `afakt-gateway`.
4. **Add readers and alarm later.** The integration service and missed-webhook alarm read `AFAKT_EXTERNAL_EVENTS` unchanged. Scheduled comparison catches deliveries missed during future gateway restarts.

## Adding a second source

A second source (another forge, an issue tracker, or a non-HTTP feed) needs four additions without changing `afakt-server`'s intake boundary:

1. **Intake route or component.** For HTTP webhooks, add a route on `afakt-gateway`'s Go guard with that provider's signature check, secret file, and limits. For non-HTTP feeds (queues or polling sources), import only that `Bento` component package after reviewing it under `dependencies-009` to `dependencies-021`.
2. **Translation mapping.** Add a `Bloblang` mapping that validates extracted identifiers and drops free text (`events-003`), then sets a signed-body `Nats-Msg-Id` and emits `dev.afakt.external.<kind>.changed` on `afakt.external.<system>.<scope>.<kind>`.
3. **Catalog and NATS scope.** Add the record in `docs/src/events/` (`events-001`) with its schema in `api/events/v1/`, and grant publish rights for the new subject prefix if scoped per system.
4. **Server reader.** Add the matching reader adapter in `afakt-server`'s integration service to fetch the authoritative record upstream.
