---
type: Web UI RFC
title: The server screen
description: The first screen of the web UI, with what a person notices on it, how old its answer may be, and what it says about the rest of the server.
x-afakt-id: 01mb25rg9bewsb3h711f1nncns
x-afakt-label: RFC-0013
x-afakt-web-ui-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:31:00Z"
tags: [web-ui, health]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The server screen

## Summary

The person who runs afakt opens this screen to see whether the server is fine. A fine server makes a quiet screen. When a check fails, a box says what stopped working and leads to the help. The [mockups](mockups.mdx) show each state.

## Problem

A fault of the server shows up as work that fails or waits, and the web UI doesn't say why. Only a program can make use of the health routes. A screen that only lists checks would still mislead. A window that somebody left open goes on saying that all is well, and a server with a worker that's away looks fine.

## Proposal

The [Server experience](../../product/experiences/server.md) is the record of the screen. This RFC adds four parts to it:

1. **[What to notice](../../product/experiences/server.md#what-to-notice).** For each sign on the screen, it says what that means, what comes next, and what the person does. It also lists a [draft alarm](../../../../../alarms/keychain-closed.yaml) that the screen can't show.
2. **A quiet normal.** Passed checks have no color and no mark. A fault gets an outline, a mark, and a word.
3. **A refresh on a timer.** A visible screen sends its requests again every 30 seconds. Without that, a window that nobody touches would go on saying that all is well.
4. **Lines about the rest of the server.** A server with a worker that's away isn't all well, even when its own checks pass. One line above the checks says so and leads to the workers. LLM profiles that need a sign-in get the same.

## Decisions to make

| Question | Proposal |
| --- | --- |
| How often does a visible screen ask again? | Every 30 seconds. An ordinary read doesn't add an audit record |
| Does this screen say when a worker or a profile needs a person? | Yes, with one line for each kind, and no line when nothing needs one |
| Where do the address and the version go? | On one quiet line at the top, where a small window still shows them |
| How does a failed check stand out? | As a box above the passed checks, with a strong outline, the Watch mark, the word Fails, and a link to the help. Red and amber stay with alarms |
| How does an old answer look? | The old results get a dashed outline. The word Unknown and their time come with them |

## Parts that the design system lacks

The mockup draws four plain stand-ins with its own style sheet. The design system gets them before the build:

- **A box for a fault.** The box for something that needs a person, `ActionNeeded`, always shows the cyan mark of a decision. A fault needs another mark and a stronger outline.
- **A group of old results.** A dashed outline shows that its values are no longer current.
- **`ContentSkeleton`.** It holds the place of content before the first answer, with a slow shimmer.
- **`Spinner`.** It turns while a refresh takes long. The [loading pattern](../../design/patterns/loading.mdx) has the rules for both.

## Not in the first version

- Restart when idle, which needs a sign-in.
- Alarms. afakt has drafts of them, and doesn't raise any yet.
