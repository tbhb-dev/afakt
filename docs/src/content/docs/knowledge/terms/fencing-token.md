---
type: Term
title: fencing token
x-afakt-id: 01majw4zy5er9bpzvpdrka47xj
description: A monotonically increasing value used to reject writes by an earlier holder of authority.
x-afakt-term-status: approved
tags: [connections, sessions]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

Each new holder gets a higher value. Every write that the token guards includes it. A holder that lost its authority still presents the old value, and its write fails. Today the server's database refuses a change to a workload's state with an older lease generation. afakt plans owner epochs, writer epochs, disk generations, and [link generations](link-generation.md) as further tokens. See what each one guards under [leases and fencing](../engineering/architecture/08-crosscutting-concepts.md).
