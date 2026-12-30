---
description: Rules for writing a data flow diagram in D2.
status: stable
tags: [architecture, docs, security]
title: Data flow diagram writing
type: Writing Checklist
generated:
  - role: generated
    harness: antigravity
    model: gemini-helium
    effort: high
    surface: cli
    at: "2026-12-30T15:45:00Z"
---

# Data flow diagram writing

This guide follows the symbol and level conventions of [the Practical DevSecOps guide to threat modeling data flow diagrams](https://www.practical-devsecops.com/threat-modeling-data-flow-diagrams/). The rule that every arrow goes in one direction is afakt's own rule.

- Import the shared classes from `docs/src/content/docs/knowledge/engineering/data-flow.d2` with a partial D2 spread import (`classes: { ...@../../data-flow.classes }`, adjusted for relative depth) so the import takes only the classes and omits the legend nodes, and list `data-flow.d2` under `imports` of `d2_images` in `docs/BUILD.bazel`.
- Keep all colors in the docs site theme. The shared classes set only shapes and line styles, so diagrams render cleanly in both light and dark themes.
- Use these classes for elements:
  - `external-entity` draws a rectangle (`shape: rectangle`) for people, external services, and `Internet`.
  - `process` or `process-circle` draws a rounded rectangle or circle for a program or service that transforms data.
  - `data-store` draws a cylinder (`shape: cylinder`) for a database, file, cache, or queue at rest.
  - `trust-boundary` draws a dashed container border (`style.stroke-dash: 5`) where privilege or control changes.
- Label the internet `Internet`.
- Draw every arrow in one direction (`->`), never `<->` or `--`. Use two arrows when data moves both ways.
- Label each arrow for its direction only with what flows and the protocol (for example, `model requests, HTTP/2 over mTLS`).
- Choose the diagram level:
  - **Level 0 (context)** shows the system as one process with external entities.
  - **Level 1 (system)** shows the system's processes, data stores, and trust boundaries.
  - **Level 2 (decomposition)** is only for a process with high risk, such as one that reads hostile data.
- Name connections between components using `<dialer>-<receiver> connection` unless a more usual industry name exists.
- Check rendered light and dark SVGs and PNGs before review.
