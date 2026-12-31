---
type: Architecture
title: Events and waits
description: How the engine matches an event to a waiting instance.
x-afakt-id: 01mb6k6zabebrta7z5nxw6rzwb
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-31T22:36:26Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Events and waits, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Events and waits

An answer arrives after the workflow sends a question but before it starts waiting for a reply. Can the answer still count? What if the same answer arrives again after the next question?

## What does a notification establish?

Suppose a service records an answer in an inbox and sends a Signal to wake the workflow. In a test, queue a request to [continue as new](temporal-foundations.md#carry-an-open-question-into-a-new-run) before the wake. Let the old run close without reading the wake. Compare that case with one where the service never sends it.

The histories differ. In both cases the answer remains pending. If the service retires the entry when Temporal accepts the Signal, where can the next run look for it?

Scan for pending entries after the handoff. Then lose the reply after applying one.

What can a retry change? For a local counter, one transaction can increment the counter and mark the entry as applied if the entry is pending. A retry can inspect the mark. For a remote write, what prevents the destination from applying it twice?

What evidence does an [event source](extensions.md) supply when Temporal accepts a notification? Identify separate evidence that the workflow consumed it and the destination committed the effect. Check progress with a missing wake and count effects after a duplicate. State who scans for missed work and when.
