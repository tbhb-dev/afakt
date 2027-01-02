---
type: Term
title: workload output
x-afakt-id: 01mb24efzyeh1vp6pncsske0ba
description: The results and files that a workload hands back.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

A [workload](workload.md) with `output` in its spec writes them to `/mnt/workload/output`. Small values go into `results.json`, which the server checks against `resultsSchema`. afakt collects the output after the main containers end, or after each turn of a conversation, and stores the files as an image. What the containers print, which `logs` shows, isn't part of it. A [workload input](workload-input.md) can take the files. Nobody has built this. See [output](../engineering/architecture/workloads/input-output.md#output).
