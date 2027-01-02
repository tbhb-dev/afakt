---
type: RFC
title: Move the documentation site's packages
description: Proposes putting the Starlight theme and plugins under docs/packages.
x-afakt-id: 01mb9gvyvwfb8t348bctxpt1qn
x-afakt-label: RFC-0037
x-afakt-rfc-status: draft
sidebar: {label: Overview, order: 0}
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T20:57:01Z"
---

# Move the documentation site's packages

## Problem

The Starlight theme and plugins build the documentation site, but they live under `design/packages/` alongside shared design packages. Docs maintainers work across two trees to change the site and its packages. Design maintainers share their tree with packages used only by the site.

## Proposal

Amend point 12 of the Starlight site decision to put all eight Starlight packages under `docs/packages/` for the docs maintainer to own with the site. These packages build one site, some depend on one another, and design's package graph has no dependency on them. Shared tokens, UI components, and fixtures stay in the design workspace under the design maintainer. Through the shared packages' exports, the site continues to use tokens and UI components. Use the existing `@afakt/` names and private links in the root pnpm workspace. A separate RFC covers npm releases. [Packages and ownership](packages.md)

Land the move in the agreed order of three pull requests. First, copy the eight packages into `docs/packages/` with no other edits in the copies. Consumers stay on the originals until the second pull request switches them to the new paths. In the third pull request, delete the unused originals. The copy and switch pull requests need a temporary size exemption through `PR_SIZE_EXEMPT`. Only one location serves users at each step. Keep the raw-value checks and verify the site's build on Linux in CI and on the operator's Mac. [Move and verification](move.md)

## Decisions to make

| Question | Recommendation | Trade-off and what could change it |
| --- | --- | --- |
| Which packages should move? | Move all eight Starlight packages. Keep shared tokens, UI components, and fixtures in design. | Keeping some Starlight packages in design would reduce the number of paths to update, but docs maintainers would still work across both trees for site-only code. A design consumer of a Starlight package would warrant revisiting its placement. |
| Who should maintain the packages after the move? | Give the docs maintainer the site packages and keep the shared packages with the design maintainer. Include both maintainers when a change to the shared interface affects the site. | The design maintainer could continue to own the Starlight packages after the move. That would keep one owner for the theme and its token inputs, but site-only changes would still need design review. A shared use for a Starlight package would change where that boundary should lie. |
