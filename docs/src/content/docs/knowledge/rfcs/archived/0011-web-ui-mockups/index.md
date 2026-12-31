---
type: RFC
title: Mockups of the web UI in RFCs
description: Proposed that a change to a screen comes as an RFC, with a mockup built from the design system that runs on the docs site.
x-afakt-id: 01mb1vzb73e6crskwcw74b3s6g
x-afakt-label: RFC-0011
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:41:00Z"
tags: [web-ui, design-system]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Mockups of the web UI in RFCs

This proposed that a new screen of the web UI, or a change to the layout or the states of one, comes as an RFC with a mockup that runs on the docs site. The mockup uses the components and tokens of the design system. The operator approved this proposal, and only these pages get updates:

| Part of the proposal | Page |
| --- | --- |
| Which changes need an RFC, and the first screens that don't | [Changes that need an RFC](../../../processes/knowledge-management/web-ui-mockups.md#changes-that-need-an-rfc) |
| The proposal's type, sections, and drafts in the same pull request | [The proposal](../../../processes/knowledge-management/web-ui-mockups.md#the-proposal) |
| The mockup's code and frames, and a part that the design system lacks | [How to make a mockup](../../../processes/knowledge-management/web-ui-mockups.md#how-to-make-a-mockup) |
| The frames for a reader, and the preview | [How to review it](../../../processes/knowledge-management/web-ui-mockups.md#how-to-review-it) |
| What happens to mockups when an RFC closes | [How to close it](../../../processes/knowledge-management/web-ui-mockups.md#how-to-close-it) |
| The open question of components for rows and boxes | The design system has [`DisclosureList`](../../../design/components/disclosure/disclosure-list/index.mdx) and [`ActionNeeded`](../../../design/components/feedback/action-needed/index.mdx) |
| The design of the example, the LLM profiles screen | [LLM profiles](../../../product/experiences/llm-profiles.md) |

## Pictures of the example

These pictures show invented data. Their links all lead to one table on the experience page of the LLM profiles screen, where you can read when the screen is in each state and what it says then.

![A box for the profile that needs a person, above three rows](needs-a-person.png)

[Needs a person](../../../product/experiences/llm-profiles.md#states-of-the-screen): one of four profiles.

![Box and rows in a narrow window, without the navigation](needs-a-person-phone.png)

[Needs a person](../../../product/experiences/llm-profiles.md#states-of-the-screen), on a phone.

![Rows for all profiles, and no box](quiet.png)

[Quiet](../../../product/experiences/llm-profiles.md#states-of-the-screen): after a restart of the server, nothing needs a person.

![One line under the title, and no rows](loading.png)

[Loading](../../../product/experiences/llm-profiles.md#states-of-the-screen): no answer has arrived.

![No profiles, and the command that creates the first one](empty.png)

[Empty](../../../product/experiences/llm-profiles.md#states-of-the-screen): there are no profiles.

![A link to the server, beside the ID of the request](error.png)

[Error](../../../product/experiences/llm-profiles.md#states-of-the-screen): the request failed.

![Old box and rows, under the time of the last answer](stale.png)

[Stale](../../../product/experiences/llm-profiles.md#states-of-the-screen): a refresh failed.
