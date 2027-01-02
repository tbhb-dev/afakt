---
type: RFC Page
title: Composition, standalone builds, and trade-offs
description: End-to-end build flow across products, non-agent sandbox use, bootstrap safety, infrastructure separation, and the flat-list alternative.
x-afakt-id: 01mba0yekqezwajwek5mhnj4m8
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-02T01:43:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Composition, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Composition, standalone builds, and trade-offs

## End-to-end build example

Consider a fictional build where **Foundry** delivers a query filter in the **Knowledge** product inside a shared repository (`example/factory`).

1. **Intake.** A work item in **Foundry** targets a Knowledge system and cites a requirement ID. Foundry calls **Knowledge** for the requirement text, architecture pages, and binding rules.
2. **Orchestration.** **Foundry** starts a delivery workflow in **Workflows**. A workflow worker advances durable state across planning, coding, verification, review, and merge without embedding Foundry policy in the engine.
3. **Agent coding.** The coding step asks **Agents** for a task. **Agents** records a launch with a model profile and Model Context Protocol (MCP) grant, then requests a workload from **Sandboxes**. A sandbox worker boots a microVM with the workspace. The harness edits code and runs `bazel test` with no ambient secrets, routing model calls through Agents' gateway.
4. **Verify and push.** Coding agents never hold push credentials. **Foundry** runs a **non-agent workload** in **Sandboxes** from the workspace snapshot, using a plain build image, a test command, narrow egress rules, and a brokered forge credential to push the verified commit.
5. **Review and merge.** **Foundry** starts an independent review through **Agents** in a fresh sandbox. Once CI passes and the verdict approves the head, Foundry merges the pull request.
6. **Health feedback.** **Operations** collects fault reports and tracks objectives across the build and service. If a service uses up its error budget after release, Operations signals **Foundry** to hold deployments while merges continue.

## Running a non-agent workload in Sandboxes

**Sandboxes** runs generic workloads with no agent concepts. A developer or CI job submits a workload specification with a pinned container image, workspace volume, command (`bazel test //knowledge/...`), egress allowlists, and an optional brokered registry credential.

A sandbox worker prepares the disk and boots the microVM, streaming logs and returning exit status with output files. No agent launch, model profile, workflow engine, or Foundry server takes part.

## Standalone builds and circular bootstrap

Because Foundry builds afakt itself, circular dependencies would deadlock a clean build from source. This layout prevents that cycle in two ways:

- **Acyclic product dependencies.** **Knowledge**, **Sandboxes**, **Workflows**, and **Operations** core depend on no other afakt product. **Agents** depends only on an execution provider interface (**Sandboxes** first). Only **Foundry** sits at the top.
- **Standard toolchain builds.** Every product (including Foundry) compiles and runs unit and contract tests directly under Bazel, using fakes for optional peers. Bootstrapping afakt from source never requires a running Foundry server, agent harness, or live factory.

## Integrated distribution and open infrastructure

The integrated afakt suite composes all six products with shared foundations (`identity`, `secrets`, `audit`, and `web`) in one installation. Shared clients (`af`, `afakt`, Go and TypeScript SDKs, the web shell, and native Apple apps) compose product commands, OpenAPI groups, and UI modules without requiring every server to enable every product.

Product dependencies remain separate from infrastructure choices. Embedded versus external Temporal, NATS JetStream sizing, SQLite versus PostgreSQL (shared or per-product databases), and local versus hosted identity remain open where unsettled. External event ingress remains outside this product list rather than adding an event gateway product.

## Alternative: a flat module list

The main alternative retains [RFC 0018](../0018-module-layout/index.md)'s flat list under `internal/modules/` without grouping modules into products.

| Criterion | Product grouping (recommended) | Flat module list |
| --- | --- | --- |
| Standalone use | Defines shippable units with minimal dependencies | Bundles standalone tools with the full factory |
| Bootstrap safety | Enforces acyclic product dependencies | Relies on per-module rules without product direction |
| Upfront cost | Requires follow-up RFCs for layout, APIs, clients, and packaging | Zero extra structure while RFC 0018 finishes |
| Boundary risk | Initial Foundry and Workflows lines may shift | Defers grouping until more factory code merges |

Retaining a flat list is simpler while RFC 0018 remains unfinished. Yet deferring product lines lets cross-product assumptions creep into APIs, clients, and docs before Foundry and Workflows solidify. Grouping into six products now preserves RFC 0018's module discipline while setting clear boundaries for every follow-up RFC.
