---
type: Index
title: afakt architecture
sidebar:
  label: Overview
description: Explore the twelve arc42 sections and the Structurizr diagrams.
tags: [afakt, architecture]
status: draft
updated: "2026-12-20"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:18b0c27e4852f616
    at: "2026-12-18T00:53:45Z"
---

# afakt architecture

The architecture of afakt in the twelve sections of arc42. The diagrams come from one Structurizr workspace, [workspace.dsl](workspace.dsl). Run `bazel run //docs/src/content/docs/development/architecture:workspace` after changing it to refresh the exports.

- [Introduction and goals](01-introduction-and-goals.md): what afakt is for and its quality goals.
- [Constraints](02-constraints.md): the technical and organizational limits.
- [Context and scope](03-context-and-scope.md): the people and systems around afakt.
- [Solution strategy](04-solution-strategy.md): the main choices and the goals they serve.
- [Building block view](05-building-block-view.md): the containers and the package layers.
- [Runtime view](06-runtime-view.md): startup, agent launches and guest control.
- [Deployment view](07-deployment-view.md): where the processes run.
- [Cross-cutting concepts](08-crosscutting-concepts.md): ports, configuration, exposure, leases, records and observability.
- [Architecture decisions](09-architecture-decisions.md): where decisions are recorded.
- [Quality requirements](10-quality-requirements.md): scenarios and their checks.
- [Risks and technical debt](11-risks-and-technical-debt.md): design risks and how to handle them.
- [Glossary](12-glossary.md): the terms used.
