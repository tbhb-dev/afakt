---
type: Index
title: afakt architecture
sidebar:
  label: Overview
description: Explore the twelve arc42 sections and the Structurizr diagrams.
tags: [afakt, architecture]
status: draft
updated: "2026-12-26"
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T06:17:29Z"
---

# afakt architecture

The architecture of afakt's planned design follows arc42. Each page stays a draft until the code matches it. In the sidebar, a ring marks each design page that's in progress or a draft. The diagrams come from one Structurizr workspace, [workspace.dsl](workspace.dsl). Run `bazel run //docs/src/content/docs/knowledge/engineering/architecture:workspace` after changing it to refresh the exports.

- [Introduction and goals](01-introduction-and-goals.md): what afakt is for and its quality goals.
- [Constraints](02-constraints.md): the technical and organizational limits.
- [Context and scope](03-context-and-scope.md): the people and systems around afakt.
- [Solution strategy](04-solution-strategy.md): the main choices and the goals they serve.
- [Building block view](05-building-block-view.md): the containers, the components of the server, worker, supervisor, proxy, and guest, and the package layers.
- [Runtime view](06-runtime-view.md): sessions, agent launches, model requests, tool calls, workspace preparation, idle conversations, restarts, alarms, and upgrades.
- [Deployment view](07-deployment-view.md): embedded and hosted mode, worker hosts, environments, and releases.
- [Cross-cutting concepts](08-crosscutting-concepts.md): interfaces and adapters, sources of truth, events, fencing, identifiers, configuration, errors, alarms, and observability.
- [Architecture decisions](09-architecture-decisions.md): where to find the decision records and the decisions the design rests on.
- [Quality requirements](10-quality-requirements.md): scenarios with the targets the design states and the figures spikes measured.
- [Risks and technical debt](11-risks-and-technical-debt.md): design risks and the open work that answers each.
- [Terms](/knowledge/terms/): the terms used.
