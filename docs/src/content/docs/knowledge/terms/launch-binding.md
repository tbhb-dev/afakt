---
type: Term
title: launch binding
x-afakt-id: 01majw4zxvf2r93jjqek776kjq
description: The server's association of a new stream from the guest with the workload's current launch, or the workload itself when none is active.
x-afakt-term-status: approved
tags: [connections, agents]
x-afakt-relations:
  distinct-from: [agent-launch-slot.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-28"
---

The design gives the supervisor's own requests a separate identity and interface on the [supervisor connection](supervisor-connection.md). Before any agent uses a workload, it keeps the access from its creation, such as its LLM profile. Once an agent has used it, a request without a running launch gets `403 launch-not-running` unless it reports ports or telemetry. afakt plans for the server to look the binding up in its own records each time a stream opens, out of the guest's reach. When an [agent launch](agent-launch.md) ends, its streams are to end too, but the server doesn't do any of this yet. [Agent identity](../engineering/architecture/agents/identity.md#attribution-of-a-request) describes the design.

The binding is about streams, while an [agent launch slot](agent-launch-slot.md) is a unit of a worker's capacity.
