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
updated: "2026-12-29"
---

Each new holder gets a higher value. Every write that the token guards includes it. A holder that lost its authority still presents the old value, and its write fails. afakt plans instance numbers, owner epochs, writer epochs, and [connection generations](connection-generation.md) as tokens. The number of a [workload instance](workload-instance.md) stops a host that returns with an old virtual machine. See what each one guards under [leases and fencing](../engineering/architecture/08-crosscutting-concepts.md).
