---
type: RFC
title: Products of afakt
description: Proposes six provisional products inside afakt, what each handles, how they compose, and which follow-up decisions remain separate.
x-afakt-id: 01mba0yd9bfj3vw97ptd485f8a
x-afakt-label: RFC-0042
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-02T01:43:00Z"
tags: [architecture, products, layout]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Products of afakt

## Problem

On `main`, afakt places its new Go code in 15 flat modules from [RFC 0018](../0018-module-layout/index.md) beside older layered packages. That hides each module's internals behind Go's `internal/` boundary, yet it doesn't define standalone products or enforce a product-level dependency direction.

A team that wants only isolated microVM sandboxes, a repository knowledge base, or cross-service fault management can't build or run that slice without taking the full software factory. Because afakt builds itself, unclear boundaries between reusable primitives and delivery policy risk pulling factory assumptions into lower modules and creating circular bootstrap dependencies.

## Proposal

Group afakt inside the shared repository into six provisional products. **Foundry** is afakt's main product. It integrates **Knowledge**, **Operations**, **Agents**, **Sandboxes**, and **Workflows** to run the software factory. The other five each serve their own users. Teams can deploy any of them with its required dependencies. Each product manages its own data and decisions within an acyclic dependency graph.

This proposal follows afakt's existing meaning of a [product](../../engineering/architecture/project-management/products.md): each product serves its own users with internal systems and its own knowledge base. One product isn't a part of another. Explicit dependencies connect them instead.

The proposal retains [RFC 0018](../0018-module-layout/index.md)'s intra-module structure: private `internal/` layers, public root types, declarations, events, and explicit wiring. It proposes product ownership only. It doesn't move code, change APIs, or retire earlier RFCs. Any later change that adopts this layout removes old paths in the same change without backwards compatibility code.

| Product | Owns | Required dependency |
| --- | --- | --- |
| **Foundry** | Software delivery, forge sync, work items, reviews, releases, and building afakt | Knowledge, Operations, Agents, Sandboxes, and Workflows |
| **Knowledge** | Knowledge bases, schema checks, indexing, and search | None |
| **Operations** | Service health, fault correlation, alarms, recovery, and Service Level Objectives (SLOs) | None (core) |
| **Agents** | Agent tasks, conversations, sessions, model routing, and Model Context Protocol (MCP) mediation | Execution provider (Sandboxes first) |
| **Sandboxes** | Generic workloads, workspaces, microVMs, workers, and credential brokering | None |
| **Workflows** | Reusable durable orchestration and workflow workers independent of Foundry policy | None |

Shared foundations (`identity`, `secrets`, `audit`, and `internal/platform`) lie beneath the products rather than forming a seventh product. External event ingress isn't a product here either, with no new event gateway product.

Product dependencies remain independent of infrastructure choices. Temporal, NATS, SQL backends, and identity topology remain open where unsettled.

Companion pages supply the detail:

- [Product boundaries](products.md) gives the product matrix, `main` versus proposed evidence, and boundary examples.
- [Composition](composition.md) traces Foundry building Knowledge, non-agent sandboxes, bootstrap safety, and the flat-list alternative.
- [Follow-up decisions](follow-ups.md) maps separate RFCs for Go layout, APIs, clients, docs, CI, and packaging.

## Decisions to make

The operator decides whether afakt splits into these six provisional products with the proposed boundaries. Follow-up RFCs for package paths, APIs, clients, and packaging wait on this choice.

| Choice | Recommendation | Strongest reason against |
| --- | --- | --- |
| Product breakdown | Adopt the six products with shared foundations beneath them and no event gateway product | Boundaries for Foundry and Workflows may shift as code matures |
| Products versus flat list | Group modules into products while retaining RFC 0018's module boundaries | Finishing RFC 0018 as a flat list of modules avoids upfront design work |
| Product names | Treat all six names as provisional until customer docs and packaging settle | Later renames change command help, docs, and package paths |
