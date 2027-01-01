---
type: RFC
title: Continuous npm releases
description: Proposes public npm releases of the afakt design system and Starlight packages.
x-afakt-id: 01mb9gtytqfeda0qmsaz3xgqp4
x-afakt-label: RFC-0038
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T20:58:56Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Continuous npm releases

Release the UI, tokens, and Starlight packages under `@afakt/`. GitHub Actions builds on Linux and publishes to the public npm registry. A consumer installs with npm or pnpm. The package names identify the release inputs, including after the proposed move of the Starlight packages.

## Decisions to make

| Question | Proposed recommendation |
| --- | --- |
| What does a consumer install? | Publish the two design packages and eight Starlight packages. The UI and tokens include compiled JavaScript, types, styles, and source closures. Astro builds the Starlight modules and components with their assets. [Package contents](packages.md) |
| What raises a version? | Start each package at `0.1.0`. Review an independent version bump with each package change and bump dependents when their exact internal dependencies change. [Versions and releases](releases.md) |
| When does a release run? | Reconcile on each push to `main` and allow waiting pushes to combine. Release dependencies first and resume interrupted uploads from the saved tarballs. [Versions and releases](releases.md) |
| Who can publish? | Use npm trusted publishing from GitHub-hosted Linux with signed provenance. For a missing package, approve a one-time signed first publish with a short-lived npm credential. [Publishing and setup](publishing.md) |
| How does afakt withdraw a bad version? | Deprecate it and restore the default tag to a known-good release where possible. Publish a higher fixed version. [Publishing and setup](publishing.md#withdraw-a-version) |

## Release scope

Add npm publication to the push-to-`main` release policy. Use a separate workflow. If npm fails, binary and image releases can still finish. Adopt the architecture's immutable versions, dependency blockers, per-destination state, retries using saved artifacts, and withdrawals. Use one channel and record attempts in GitHub Actions.

## Differences from the release architecture

The first npm publication needs approval. For later releases, the architecture derives versions from pull requests and lets newer releases supersede waiting publications. Review npm version bumps with the change. If a batch has already begun publishing, finish it before taking up the next one. [Release workflow](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/.github/workflows/release.yml), [release versions and approval](../../engineering/architecture/release-management/releases.md), [registry behavior](../../engineering/architecture/release-management/publishing.md)

## Repository rules

K1 applies. Remove superseded package names, paths, and interfaces from callers, tests, docs, and stand-ins in the same change. The docs site builds from the workspace sources as its current integration requires. [Changes](../../../../../rules/engineering/changes.yaml)

K2 applies to the release checks. Keep the UI and theme on generated semantic tokens. Test changed browser pages and flows against WCAG 2.2 AA and keep the applicable build and asset budgets. [Web](../../../../../rules/engineering/web.yaml)
