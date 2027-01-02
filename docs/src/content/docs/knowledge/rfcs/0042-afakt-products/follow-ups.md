---
type: RFC Page
title: Follow-up decisions
description: Map of separate follow-up RFCs that depend on the parent product layout, with one question, prerequisite, and observable proof each.
x-afakt-id: 01mba0yez8e7stbbtzed2h2gk8
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-02T01:43:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Follow-ups, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Follow-up decisions

This proposal sets product boundaries only. Each row lists one independently decidable follow-up with its question, prerequisite, and observable proof. Existing RFCs on `main` keep the topics they cover. New follow-ups receive RFC numbers when drafted.

## Code and operations internals

| Topic | Question | Prerequisite | Observable proof |
| --- | --- | --- | --- |
| Go product layout and RFC 0018 completion | Should Go code move to `internal/<product>/<module>` (root contracts, private internals, per-binary `cmd/` wiring, config, settings, adapters, and storage), and how do layer checks finish [RFC 0018](../0018-module-layout/index.md) without fallback code? | This RFC | Layer tests and `depguard` pass on product paths and legacy trees disappear |
| Fault declarations, watchdog, and Service Level Objectives (SLOs) | How do fault and alarm declarations wire into responses (covered by draft [RFC 0021](../0021-fault-and-alarm-definitions/index.md)), where does `watchdog` live, and how does Operations store and check SLOs? | This RFC and [RFC 0021](../0021-fault-and-alarm-definitions/index.md) | Generated fault pages build, response tests pass, and budget exhaustion signals a deployment hold without blocking merges |
| Platform and support visibility | Which packages remain in `internal/platform` versus product internals, and how does Bazel visibility enforce those limits? | Go product layout | Bazel visibility tests reject unapproved cross-product imports |

## APIs, kits, SDKs, and commands

| Topic | Question | Prerequisite | Observable proof |
| --- | --- | --- | --- |
| Product-owned APIs and OpenAPI bundles | How do modules manage REST and administrator schemas and handlers, share listeners, preserve private worker, workload, and guest protocols, and generate tracked per-product and combined OpenAPI bundles? | This RFC and Go product layout | Build checks verify tracked joined OpenAPI files with zero route conflicts |
| Product Development Kit (PDK) versus API SDK | How do internal PDK libraries (design system, Go, Swift, and TypeScript) remain apart from public API SDKs (`sdk/go`, `sdk/ts`) that don't import module internals? | Product-owned APIs | SDK targets build with zero `internal/` imports and two products reuse PDK libraries without cycles |
| Unified `af` command-line tool and external agent auth | How does `af` compose commands across standalone and combined servers (extending [RFC 0026](../0026-agent-commands/index.md) and [RFC 0027](../0027-af-sign-in-and-attribution/index.md)), and how do external agents authenticate across identity topologies (building on [RFC 0022](../0022-passkeys-and-oauth/index.md) and [RFC 0023](../0023-spiffe-identities/index.md))? | This RFC | `af` talks to a single-product server without linking absent products, and external-agent auth tests pass without importing `workloads` |

## Clients and notifications

| Topic | Question | Prerequisite | Observable proof |
| --- | --- | --- | --- |
| Standalone and combined web UI shell | How do product web modules (CSS Modules distinct from design-system packages) compose over a shared shell, extending [RFC 0018](../0018-module-layout/web.md)? Individual screens remain Web UI RFCs. | Product-owned APIs and PDK split | Build tests emit standalone and combined apps within bundle and boundary checks |
| Native Apple clients and notifications | How do one macOS app, one iOS app, and notifications across products adapt to enabled products? | Product-owned APIs and identity topology | Both apps run against standalone and combined servers and deliver notifications |

## Docs, CI, testing, and packaging

| Topic | Question | Prerequisite | Observable proof |
| --- | --- | --- | --- |
| Customer docs versus knowledge bases | How do customer product manuals remain apart from per-product knowledge bases and shared repository records? | This RFC | Docs builds check product knowledge folders separately from customer manuals |
| Dependency-aware CI and integration tests | How do CI job selection and cross-product integration tests follow the product dependency graph? | Go product layout and platform visibility | A change in Knowledge triggers only Knowledge and dependent CI jobs |
| Independent packaging and deployment | How do standalone product artifacts and combined releases build and deploy (extending draft [RFC 0004](../0004-server-on-kubernetes/index.md))? | Dependency-aware CI | CI packages and boots a standalone product and a Foundry installation with all five dependencies |
