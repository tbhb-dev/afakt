---
description: How afakt behaves at startup and through an agent launch.
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    surface: exec
    at: "2026-12-17T20:47:37Z"
status: draft
tags: [afakt, architecture]
title: Runtime view
type: Architecture Overview
---

# 6. Runtime view

## Server startup

1. `afakt server` loads its configuration: the port, from defaults, TOML files, `AFAKT_PORT` and `--port`.
2. It opens the SQLite store in memory and checks a write and a read.
3. It starts the embedded Temporal service and the workers for the `hello` and `agents` task queues.
4. It starts the in-process message bus and the OCI registry.
5. It runs the echo workflow once as a smoke check.
6. It serves HTTP on loopback. `/readyz` answers once the server is ready.

## Agent launch

![AgentDispatcher queues a request for AgentLauncher](./launch.d2)

The launch path exists as workflows and activities, tested with the fake VM provider. No API route or command starts it yet.

1. `AgentDispatcher`, workflow ID `agent-launch-request/<id>`, records the request and queues it.
2. `AgentLauncher`, workflow ID `agent-launch/<id>`, places the launch, provisions a workload, prepares its workspace, runs the agent harness, then collects the results and cleans up.
3. `WorkloadRelease`, workflow ID `workload/<id>/release`, releases the workload when its lease ends.

Each step is an activity on `activities.Agents`: `QueueLaunch`, `PlaceLaunch`, `ProvisionWorkload`, `PrepareWorkspace`, `RunHarness`, `Kill`, `Collect`, `Cleanup` and `ReleaseWorkload`.

## Guest control

```d2 The guest dials the host over vsock
guest -> host: vsock
```

1. The guest's PID 1 configures its network, then dials the host over vsock (host CID 2, port 29173).
2. yamux carries one stream per call. Each frame is a big-endian `uint32` length followed by the payload.
3. The host calls `Health`, `SyncClock`, `PrepareWorkspace`, `EnsureImage`, `RunContainer`, `Exec`, `Signal`, `ExtractChanges`, `DialPort`, `WatchPorts` and `Shutdown`. The guest calls back for `Mirror`, `Relay`, `Fetch` and `Push`.
4. `Exec` and `RunContainer` events can be replayed from an offset, so a dropped connection loses no output.

`proto/guest.proto` defines the frame. The calls are documented in its comments.
