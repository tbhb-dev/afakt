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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T02:35:00Z"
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
| The command line keeps the time until `KILL` | No new field in the API | A laptop that sleeps or loses its network after Ctrl-C never sends the `KILL` |
| The server keeps the time | One place for `run` and `exec` | A restart of the server loses it, unless the server stores each timer. The supervisor and the guest are with the process |
| A Ctrl-C ends `run` with today's stop, which sends `TERM` | No change of the API | A command that cleans up on an interrupt doesn't get one, and `run-interrupt` asks for it |
| A signal call for the main process, and a stop 10 seconds later | A stop doesn't change | Two calls, and somebody has to keep the time between them |
| Leaving a shell ends it, as before | No forgotten shells | The design says that a command goes on. A closed terminal and a lost network would differ from the leave keys. `view --execs` and `kill --exec` find and end a forgotten one |
| A closed terminal of `run` sends a stop at once | The command ends sooner | A lost network can't send one. The server needs the 30 seconds anyway. A short break shouldn't stop a command |
| The command line keeps `--local` | A workload without a server | A second path for every command, with its own rules |
| Input that's sent again after a break | No lost keys | A command can run twice |

## Rulings

| Date | Who | Decision |
| --- | --- | --- |
| 2026-12-22 | The operator | A disconnect stops `run`, but not `exec` |
| 2026-12-22 | The operator | A change takes the old way out everywhere, and afakt has no code for backwards compatibility |
| 2026-12-23 | The operator | Code for one host system sits in that system's driver |
| 2026-12-26 | The operator | An interface stands beside the use case that calls it, and its values and errors go to `internal/domain` |
| 2026-12-27 | The operator | The architecture audit looks for broken patterns of the architecture, code beyond what its cases need, and guards against cases that can't arise |
| 2026-12-28 | The operator | One Ctrl-C ends `run` within 15 seconds, also with a command that ignores it |
| 2026-12-30 | The operator | Every workload runs through a server and a worker, also on one computer |
