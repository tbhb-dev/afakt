---
type: Process
title: Workflow engine design
description: Starting points for people and agents who design the workflow engine and check its behavior.
x-afakt-id: 01mb6m2kjmefztgqgtdbsgw83r
x-afakt-process-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T19:41:29Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine design

Start with a question about a run. For example, if one check fails while another still runs, what should the caller see?

The [references](references.md) point to ways to describe the choices and test the result. Use [requirements management](../requirements-management/index.md) to record who needs the behavior and what evidence would show that the engine provides it.

## From a question to a check

In the [computational model](../../engineering/architecture/workflow-engine/computational-model.mdx), a caller gets the first successful result from two checks. The other check can still write a record. Use that example to separate four questions.

| Work | Question | What to record |
| --- | --- | --- |
| Design | Could the caller continue while the other check can still write? | Compare the alternatives and their consequences for the caller and the service. |
| Specification | Which moves does the language allow after the first success? | Describe the configuration, the possible transitions, and what each observer can see. |
| Validation | Can the person or agent who gets the reply remove the record? | Try the task with them. Record whether a late write can undo their work. |
| [Verification](verification/index.md) | Does the engine keep the promise in the requirement? | Identify the observation that would disprove it and the evidence a reviewer can check. |

For example, a caller deletes a record after the reply. A late write puts it back. Even if the engine selected the right winner, the caller may need a stronger guarantee.
