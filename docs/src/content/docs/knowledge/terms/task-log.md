---
type: Term
title: task log
x-afakt-id: 01majw4zxre5btvazzhmp61h2z
description: The guest's record of a task's output and exit, used for replay while retained.
x-afakt-term-status: approved
tags: [events, workloads]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
updated: "2026-12-24"
---

Today the guest keeps a file under `/run` for each task, only ever appends to it, and neither limits nor deletes it. No `afakt` command can connect to an earlier command again to replay it. In the design, a new tunnel replays the retained log from the last position after a connection drops. afakt plans to keep the newest output of a command, at most 16 MiB, send a `truncated` status to a reader that asks for what it dropped, and delete the log 10 minutes after the host has read the exit status. For a main process, it's to delete what the host has confirmed instead, for the sake of long jobs. See [logs of commands](../engineering/architecture/workloads/command-execution.md) and the [command path](../engineering/architecture/workloads/command-path.md).
