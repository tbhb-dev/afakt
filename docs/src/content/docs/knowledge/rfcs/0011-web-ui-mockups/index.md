---
type: RFC
title: Mockups of the web UI in RFCs
description: Proposes that a change to a screen comes as an RFC, with a mockup built from the design system that runs on the docs site.
x-afakt-id: 01mb1vzb73e6crskwcw74b3s6g
x-afakt-label: RFC-0011
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:41:00Z"
tags: [web-ui, design-system]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Mockups of the web UI in RFCs

## Summary

Pictures go stale. They also can't show what happens when a person opens a row. This RFC proposes a mockup that runs, built from the same parts as the product.

1. **A new screen needs an RFC,** and a change to the layout or the states of a screen needs one too. Fixing words or a fault doesn't. The first version of the server, workers, and LLM profiles screens doesn't need an RFC. Work on those three starts now.
2. **The mockup is code beside the pages of the RFC**, in a file that ends in `.mockup.tsx`. It uses the components and tokens of the design system, with invented data.
3. **The docs site gives each mockup a page of its own**, and the RFC shows it in a [frame](mockups.mdx). With a whole window to itself, the app shell behaves as it does in the product.
4. **Readers see one frame for each state** on the experience page of the screen, and one at the width of a phone.
5. **A mockup doesn't send requests.** The web app doesn't import it either, and whoever builds the screen starts from the experience page and its records.

The experience page and the catalog records stay the record of each screen. The pull request of the RFC adds or changes them as drafts, beside the mockup. The pull request also gets a preview of the docs site, where a reviewer uses the frames. A pull request from a fork gets none.

## A part that the design system lacks

For a missing part, a mockup may draw a plain stand-in with its own style sheet. The text of the RFC then says which part is missing, and the design system gets it before the build. Such a style sheet is for layout only. Colors and fonts come from the design system.

## Closing

Every mockup of an open RFC has to keep building, also after a change to a component. The pull request that closes an RFC removes its mockups and keeps a picture of each one. Git keeps the code.

## Open

- **Where the line is.** This proposal covers new screens and every change to a layout or a state. A narrower line, new screens only, means less writing, but nobody sees a later change before it's built.
- The example has its own style sheet for rows and boxes. The design system may need a component for each.
