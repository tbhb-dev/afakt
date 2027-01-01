---
type: Architecture
title: Failure and cancellation
description: How a failure or a request to stop affects work in progress.
x-afakt-id: 01mb6k6zabf4qvsrjsd2txvvg7
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Failure and cancellation, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Failure and cancellation

One check fails while another is writing a record. Who can stop the write? If it succeeds anyway, when should the workflow undo it and who can see the result?
