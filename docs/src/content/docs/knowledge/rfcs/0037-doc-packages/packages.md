---
type: RFC Page
title: Packages and ownership
description: Lists the packages, their owners, and workspace dependencies.
x-afakt-id: 01mb9gvyxne4qtaba9j01emfv2
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 1
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T20:57:01Z"
---

# Packages and ownership

The table uses directory names. Each package keeps its existing name under `@afakt/`.

| Package | Proposed home | Reason |
| --- | --- | --- |
| `starlight-as-markdown` | `docs/packages/` | Builds Markdown copies of site pages. |
| `starlight-breadcrumbs` | `docs/packages/` | Supplies breadcrumbs from Starlight route data. |
| `starlight-d2` | `docs/packages/` | Renders the site's D2 diagrams. |
| `starlight-frontmatter` | `docs/packages/` | Extends the site's frontmatter schema. |
| `starlight-lightbox` | `docs/packages/` | Adds the site's image viewer. |
| `starlight-links` | `docs/packages/` | Resolves source links and page routes for the site. |
| `starlight-sidebar` | `docs/packages/` | Builds the site's navigation. |
| `starlight-theme` | `docs/packages/` | Maps design tokens to Starlight and supplies site components. |
| `tokens` | `design/packages/` | Supplies shared styles and generated values. |
| `ui` | `design/packages/` | Supplies shared React components. |
| `fixtures` | `design/packages/` | Supplies private examples and test data for the design system. |

## Dependency direction

The site imports `@afakt/tokens` and `@afakt/ui`. From tokens, the theme imports CSS, fonts, generated values, and editor theme data. D2 also imports the generated values. Sidebar markup uses the site's semantic CSS properties.

Markdown copies and D2 both import the links package. The sidebar imports links and reads status metadata from the theme. After the move those imports stay within docs. Design's package graph has no edge to a Starlight package. A design test does read docs content when it checks the design reference pages.

The docs maintainer reviews the Starlight package code and tests as part of the site. Shared tokens, components, and fixtures remain the design maintainer's responsibility. When a change to the shared interface affects the site, include both maintainers in review. Main has no CODEOWNERS file. The [repository baseline](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/rules/repo/baseline/files/.github/CODEOWNERS) contains only a wildcard.

Inventory and imports checked against the [package tree](https://github.com/tbhb-dev/afakt/tree/5da1156c1d9b96ce92da527fcde0344978ea57d8/design/packages), the [site manifest](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/docs/package.json), and the [Astro configuration](https://github.com/tbhb-dev/afakt/blob/5da1156c1d9b96ce92da527fcde0344978ea57d8/docs/astro.config.mjs).
