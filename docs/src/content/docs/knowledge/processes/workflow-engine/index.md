---
type: Process
title: Workflow engine design
description: Starting points for people and agents who design the workflow engine and check its behavior.
x-afakt-id: 01mb6m2kjmefztgqgtdbsgw83r
x-afakt-process-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:58:58Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine design

Start with a question about a run. For example, if one check fails while another still runs, what should the caller see?

The [references](references.md) point to ways to describe the choices and test the result. Use [requirements management](../requirements-management/index.md) to record who needs the behavior and what evidence would show that the engine provides it.
