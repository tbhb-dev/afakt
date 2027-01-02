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

## Problem

The docs site builds from workspace packages with no declared versions. UI and token exports point to TypeScript that Node can't strip inside `node_modules`. Outside developers who want to use these packages in React or Astro projects have no npm releases to install. The release workflow publishes binaries and images. [Release workflow](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/.github/workflows/release.yml)

## Proposal

Publish the UI, tokens, and eight Starlight packages to the public npm registry under `@afakt/` so developers can install them with npm or pnpm. A package name identifies the same release input even if the proposed Starlight move changes its path.

Run the npm workflow separately on Linux. If it fails, the binary and image releases can finish. GitHub Actions records attempts and per-destination state as it publishes immutable versions from checked commits on `main` to the only channel, `latest`. Review version bumps with each package change and recover batches once uploads start. The first release needs approval. The release architecture derives versions from pull requests and allows newer releases to supersede waiting publications. [Release versions and approval](../../engineering/architecture/release-management/releases.md), [registry behavior](../../engineering/architecture/release-management/publishing.md)

Keep building the docs site and its scoped examples from workspace sources. Remove superseded names, paths, and interfaces from callers, tests, docs, and stand-ins in the same change. Keep generated semantic tokens and check changed browser pages and flows against WCAG 2.2 AA and applicable build and asset budgets. [Changes](../../../../../rules/engineering/changes.yaml), [Web](../../../../../rules/engineering/web.yaml)

## Decisions to make

### What does a consumer install?

Publish allowlisted tarballs. Include compiled JavaScript, declarations, styles, assets, and source closures for UI and tokens, plus the modules, components, and assets Astro needs for Starlight. Compiled entry points work in Node, while retaining source closures increases tarball size. Explicit component exports limit how much UI a consumer loads. Failed clean installs, unsupported Astro or Starlight versions, failures in D2 on Linux x64 or ARM64, or redistribution limits could change what afakt publishes. [Package contents](packages.md)

### What raises a version?

Start each package at `0.1.0` and review an independent semantic version bump and release note with each change. Deriving versions from pull requests saves a manifest edit. Reviewing the bump with the change exposes the intended version before publication. Exact internal runtime pins preserve tested combinations, but changes can force bumps through the dependency graph. [Versions and releases](releases.md)

### When does a release run?

Reconcile each checked push to `main` and let the newest waiting push carry earlier changes. Upload and verify dependencies first, so a partly public batch still has every dependency its published packages need. Completing a started batch can delay newer ones. Check npm after a lost response and retry from the saved tarball. Stop for operator action if the digest differs, provenance is missing, or npm refuses permission. If the release job loses the tarball or needs different bytes, close the attempt and bump affected versions and dependents. [Versions and releases](releases.md)

### Who can publish?

Use npm trusted publishing with signed provenance from GitHub-hosted Linux. Existing packages can use it directly. For an absent package, approve a one-time signed first publish with a short-lived npm credential. Staging would create a public placeholder, and trusted publisher setup requires an existing package. Bootstrapping gives the first usable version provenance but requires temporary write access in a protected job. Revoke the credential and remove the bootstrap job after verification. [Publishing and setup](publishing.md)

### How does afakt withdraw a bad version?

Pause publication and deprecate the bad version and versions that pin it. Restore `latest` to a known-good version if its dependencies are safe. Publish a higher fixed version. Deprecation warns users while leaving downloads available, including for existing lockfiles. Without a safe older version, the warning stays until afakt publishes a fix. Reserve version removal for operator-approved emergencies that meet npm's policy because it can break dependent installs. [Publishing and setup](publishing.md#withdraw-a-version)
