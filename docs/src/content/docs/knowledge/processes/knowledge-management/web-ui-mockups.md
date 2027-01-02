---
type: Procedure
title: Propose a screen with a mockup
description: When a change to the web UI needs an RFC, and how to make, review, and close its mockup.
x-afakt-id: 01mb5k78s3e4pvqmndnvv6xsr2
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T08:24:48Z"
x-afakt-relations:
  part-of: [index.md]
  derived-from: [../../rfcs/archived/0011-web-ui-mockups/index.md]
x-afakt-paths:
  - docs/src/components/Mockup.astro
  - docs/src/components/MockupHost.tsx
  - docs/src/pages/mockups/
sidebar:
  order: 1
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Propose a screen with a mockup

Pictures go stale, and they can't show what happens when a person opens a row. A proposal for a screen of the web UI comes with a mockup that runs, built from the same parts as the product. This procedure is part of [knowledge management](index.md).

## Changes that need an RFC

- A new screen needs an RFC.
- A change to the layout or the states of a screen needs one too.
- Fixing words or a fault doesn't.
- The first versions of three screens don't need one: server, workers, and LLM profiles.

## The proposal

- **A numbered folder** in `docs/src/content/docs/knowledge/rfcs/`, with the next free number. Its `index.md` has the type `Web UI RFC`. Each other page has the type `RFC Page`, and names the index under `part-of`.
- **A label** in `x-afakt-label`, which is `RFC-` and the number of the folder.
- **A status** in `x-afakt-web-ui-rfc-status`: `wip`, `draft`, `approved`, or `retired`.
- **The sections that `docs/cue/rfc.cue` requires**, which are `Summary`, `Problem`, `Proposal`, `Decisions to make`, and `Parts that the design system lacks`. You can add your own.
- **One decision within the page and word limits** of [RFC 0034](../../rfcs/0034-rfc-structure/index.md). Count every `.md` and `.mdx` page using its [counting rules](../../rfcs/0034-rfc-structure/review.md).
- **Drafts of the design**, in the same pull request: the [experience](../../product/experiences/index.md) page of the screen and its [catalog](/knowledge/product/objects/) records. They stay the record of each screen.

## How to make a mockup

1. Beside the pages of the RFC, add a file that ends in `.mockup.tsx`. Its default export is the screen.

2. Use only components and tokens of the [design system](../../design/index.mdx), with invented data. For rows that open, it has [`DisclosureList`](../../design/components/disclosure/disclosure-list/index.mdx). For a box about something that needs a person, it has [`ActionNeeded`](../../design/components/feedback/action-needed/index.mdx).

3. Don't send requests. Don't import from the web app, because the build of the docs site doesn't have its sources. The web app doesn't import a mockup either.

4. A style sheet of your own is for layout only. Colors and fonts come from the design system.

5. Show the mockup in a frame, on an `.mdx` page of the RFC. `name` is the folder of the RFC and the file's name without `.mockup.tsx`. A frame's `state` arrives in the mockup's address, as `?state=loading`:

   ```mdx
   import Mockup from "../../../../../components/Mockup.astro"

   <Mockup name="NNNN-name/screen" state="loading" title="No answer has arrived" />
   ```

**When the design system lacks a component,** a mockup may draw a plain stand-in with the mockup's own style sheet. Say in `Parts that the design system lacks` which part is missing. The design system gets it before the build.

## How to review it

- The RFC shows one frame for each state on the experience page, and one at the width of a phone, with `phone` on `Mockup`.
- The pull request gets a preview of the docs site, where you use the frames. A pull request from a fork gets none.
- Open a frame full size to see the screen in a whole window. There, the app shell behaves as it does in the product.

## How to close it

- Each mockup of an open RFC has to keep building, also after a change to a component.
- The pull request that closes the RFC sets the status to `retired`, gives an outcome in `x-afakt-rfc-outcome` (`completed`, `rejected`, or `withdrawn`), and moves the folder to `rfcs/archived/`.
- That pull request also keeps a picture of each mockup, and removes the mockups. Git keeps the code.
- The experience page and the catalog records stay the design. Whoever builds the screen starts from them.
