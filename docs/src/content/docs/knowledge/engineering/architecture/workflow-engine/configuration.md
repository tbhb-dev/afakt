---
type: Architecture
title: Workflow configuration
description: What the interpreter needs to determine which transitions an instance can take next.
x-afakt-id: 01mb778efmfh194k4mbv4vvtgg
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Configuration, order: 13.2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow configuration

A [program](intermediate-representation.md) specifies two checks and a question. In one [instance](instance-lifecycle.md), both checks have finished and a third branch waits for the answer.

| Part of the configuration | What the next step depends on |
| --- | --- |
| Program | Which definition revision and operation contracts does this instance use? |
| Control | Which branches wait at the join? |
| Data | Can the join use both results? |
| Waits | What question and deadline still apply? |
| Outstanding work | Could a retry still write to the workspace? |

Deliver the same answer on both sides of a change of run. Compare the [permitted transitions](computational-model.mdx#computation) before and after [recovery](replay.md). What evidence lets the interpreter count the answer once?

## Identify a visit

In the [repair example](abstract-syntax.mdx), each pull request gets its own execution of the body. Call that execution a scope instance. Identify a visit by the workflow instance, scope instance, local step name, and visit number. Number attempts within the visit. If the batch runs again, distinguish the new body executions even when the pull request IDs match.

Here is part of the proposed state after the first repair. The second check has started. Its result is still unknown.

```json
{
  "instance": "batch-7",
  "definitionRevision": "r12",
  "scope": "batch-visit-1/item-42",
  "steps": {
    "verify": {
      "visitCount": 2,
      "visits": [
        {
          "id": 1,
          "input": "patch0",
          "output": { "verdict": "failed", "candidate": "patch0" }
        },
        {
          "id": 2,
          "input": "patch1",
          "attempts": [{ "id": 1, "status": "running" }]
        }
      ]
    }
  }
}
```

A delayed reply for visit one must leave visit two open. Give the same reply to a replacement worker after Continue-As-New. Check that the [latest input and output](data-flow.md) still refer to the same visit and the worker doesn't start another attempt.

The example shows what the interpreter needs to identify. How much of the [history](instance-history.md) should it carry into the next run? If it keeps only a reference, how can replay recover the exact revision and earlier values?
