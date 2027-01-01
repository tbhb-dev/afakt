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

The Starlight theme and plugins build the documentation site. Putting them under `docs/packages/` lets the docs maintainer work on the site and its packages in one tree.

This RFC proposes a change to point 12 of the Starlight site decision. It changes the package paths from `design/packages/` while keeping the same `@afakt/` names and the private package links in the root pnpm workspace. A separate RFC covers npm releases.

## Decisions

| Question | Recommendation |
| --- | --- |
| What moves? | Move all eight Starlight packages. Keep tokens, UI components, and fixtures in the design workspace. See [Packages and ownership](packages.md). |
| Who maintains what? | The docs maintainer looks after the site packages. The design maintainer looks after shared tokens, UI, and fixtures. The site uses the shared packages through their exports. See [Packages and ownership](packages.md). |
| How should the move merge? | Move the packages and update their consumers in one pull request. Keep the raw-value check and verify the site on Linux and on the operator's Mac. See [Move and verification](move.md). |
