---
type: RFC Page
title: Alternatives and rulings
description: The options that the design sets aside, with the reason for each, and the rulings that bind it.
x-afakt-id: 01mawvhfbdexj957d4pg1b9a4n
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T23:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T23:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Alternatives and rulings

## Alternatives

| Option | For | Against |
| --- | --- | --- |
| One type that starts a command and waits for its end | One place for both | A command that ends at once can make it lose a start that succeeded. It also starts the wait before the terminal is raw |
| A `KILL` after a failed read of a terminal that's still there | Covers a terminal that fails while it's open | The drivers return the same kind of error for that and for a closed terminal. They return `io.EOF` only for a read of 0 bytes and pass every other error on. On Linux, a closed terminal failed 1 of 2,000 reads after `poll` with `EIO`. A wrong `KILL` ends the shell and what runs in it. A wrong message that the command may still be running costs one `delete` |
| One `pipeInput` for `exec` and `run -i` | Less code | `run` already uses the input reader of `exec`. Both still have the `KILL` on a read error and the end timer, 13 lines, and the two loops differ after a signal |
| A new `ErrInvalidCommand` for `CheckCommand` | A named error | The message changes. `fs.ErrInvalid` keeps it, and the domain can't import `os` |
| Call `Enter` without the caller's context | `Enter` never stops halfway | A call that hangs, such as on a configured file that's a pipe, goes on after afakt gave up on it. `Enter` only adopts the workload. A canceled call leaves the workload unchanged |
| One loop for `exec` and `run` | One place | The start of `run` can wait for a guest that never answers. The loop has to pass a signal on to the command during that wait |

## Rulings

| Date | Who | Decision |
| --- | --- | --- |
| 2026-12-22 | The operator | A disconnect stops `run`, but not `exec` |
| 2026-12-22 | The operator | A change takes the old way out everywhere, and afakt has no code for backwards compatibility |
| 2026-12-23 | The operator | Code for one host system sits in that system's driver |
| 2026-12-26 | The operator | An interface stands beside the use case that calls it, and its values and errors go to `internal/domain` |
| 2026-12-27 | The operator | The architecture audit looks for broken patterns of the architecture, code beyond what its cases need, and guards against cases that can't arise |
| 2026-12-28 | The operator | One Ctrl-C ends `run` within 15 seconds, also with a command that ignores it |
