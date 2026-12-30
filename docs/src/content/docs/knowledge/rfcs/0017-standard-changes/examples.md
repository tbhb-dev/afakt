---
type: RFC Page
title: Examples of standard changes
description: A loop's change to a runtime setting, and one to the list that says how risky a file is.
x-afakt-id: 01mb2nb6fvfm9vdccv8h5jwhjr
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:08:23Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Examples, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Examples of standard changes

These two examples are a part of [standard changes](index.md). Both start with a loop that looks for improvements.

## A setting that isn't a control

Downloads of images sometimes fail, and the next try comes so soon that it fails too. How long afakt waits before that try is a runtime setting. It isn't a control on agents, and its definition says so.

1. The loop files a `Configuration` request. In it are the standard change for runtime settings, the setting with its new value, and the measurement that should get better.
2. An agent from outside the loop agrees with the request, and writes a change whose origin is the loop.
3. Next, the workflow checks that the setting exists and that the value is valid. It reads the current value for the way back, and writes a version with one step. A program writes the value, the check is that the server has loaded it and passes its health check, and the way back is `Undo`.
4. The rows before the sixth one don't fit, so the row for a pre-approved standard change does, and the table asks nobody. But users, agents, or programs notice the difference, and that makes the risk `Medium`. A question goes to the operator, unless the loop may start `Medium` alone.
5. After a yes, the attempt runs. The check passes, and the change is `Done`.
6. Later, the loop looks at its measurement.

## The list of files by risk

A loop finds that changes to a folder of test data always count as `High`, because no row of the list names it. It asks to put the folder into a lower row. That alters how afakt judges work, and the list itself is always `High`.

1. The loop files a `Configuration` request with the folder and the row that it proposes.
2. An agent from outside the loop writes a change for it.
3. A standard change for this list can prepare the steps. afakt reads the file to work out risks, which makes it a file that a program applies. The version has the exact diff and one step for a pull.
4. Here the third row of who decides fits, and it comes before pre-approval. Another agent reviews the steps. After that, the operator gets a question, and their yes covers the change and the pull.
5. Next, the attempt opens the pull, and another agent gives its verdict on it. After the merge, the check is that the server reports the new revision as loaded.

What judges this change is the list that was in force before it, which means that the change can't make itself easier to approve.
