---
type: Architecture
title: Events and waits
description: How the engine matches an event to a waiting instance.
x-afakt-id: 01mb6k6zabebrta7z5nxw6rzwb
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Events and waits, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Events and waits

An answer arrives after the workflow sends a question but before it starts waiting for a reply. Can the answer still count? What if the same answer arrives again after the next question?
