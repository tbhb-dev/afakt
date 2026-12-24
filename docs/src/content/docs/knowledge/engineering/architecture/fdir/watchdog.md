---
type: Architecture
title: The watchdog
description: How a small separate program notices that the server hangs or is gone, what it does about it, and who watches the watchdog.
x-afakt-id: 01majd78yaezbay4hgw8v2fds3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T21:34:23Z"
tags: [afakt, faults, architecture]
sidebar: {label: Watchdog, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The watchdog

<!-- cspell:words WATCHDOG SIGQUIT launchd -->

The [fault manager](index.md) runs inside the server, so it can't notice that the server itself hangs. `afakt-watchdog` does. It's a small program of its own, on the same computer. Nobody has built it yet. Decisions exist for two points: it's a separate program, and it may restart a server that hangs, at most once in an hour. The rest of this page is a proposal.

## Reasons for a separate program

**The computer's service manager isn't enough.** It starts the server again after a crash. A server that hangs is still running, though:

| System | Restarts a service that ended | Restarts one that hangs |
| --- | --- | --- |
| Linux, with systemd | Yes | [Only if the service sends regular signs of life](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html) |
| macOS, with launchd | Yes | Its manual has nothing about it |
| Windows | [Yes](https://learn.microsoft.com/en-us/windows/win32/api/winsvc/ns-winsvc-service_failure_actionsw) | Its documentation has nothing about it |

**It shares as little as possible with the server.** It doesn't need a database, Temporal, or a message bus, and it isn't a command of `afakt`. A bug that stops the server then can't stop the watchdog as well.

**It seldom changes,** because workloads, agents, and faults aren't part of it.

**The fault manager stays in the server.** It needs the database, the fault catalog, the connections to the workers, and a way to start agents. In the watchdog, all that could make the watchdog hang as well. Permits would also have to come from another program, for each piece of new work.

## What it checks

| Question | Asks | If the answer is no |
| --- | --- | --- |
| Is the server alive? | `/healthz`, every 10 seconds | After a minute, it restarts the server |
| Can the server work? | `/readyz`, every 10 seconds | After 5 minutes, it raises an alarm. It doesn't restart anything. |

**Not ready isn't a reason for a restart.** The database may be down, and a restart wouldn't change that. The fault manager is alive then, and handles it.

**`/healthz` has to mean something.** A server can answer requests while one of its parts hangs. For that reason, each part that the server can't do without, such as the fault manager, gives a regular sign of life. `/healthz` fails if one is missing. [F Prime](https://fprime.jpl.nasa.gov/latest/Svc/Health/docs/sdd/), from the National Aeronautics and Space Administration (NASA), checks its parts like that, and each has to answer from its own thread.

## Restart steps

1. **It saves the evidence.** On Linux and macOS it sends the signal `SIGQUIT`, and a Go program then [writes what each part is doing, and ends](https://pkg.go.dev/os/signal). Windows needs another way.
2. **After 10 seconds, if the server is still there,** it ends it by force.
3. **The service manager starts it again.** The watchdog never starts the server itself, so there's only one that does.
4. **Once the server is ready, it hears why** from the watchdog. The fault then shows in the history, as `server-hangs`.

**This restart is all right even though the built-in Temporal loses its jobs.** In a server that hangs, they don't go on anyway. For a server that still works, that's [a reason not to restart it](recovery.md#recovery-actions).

**The watchdog restarts the server at most once in an hour.** After that, it raises an alarm. The count is in a file.

**It can start in observe mode,** as [each new action](recovery.md#trying-out-a-new-action) does.

## Its alarm

The server can't pass this alarm on, and it can't start an agent to answer it. For that reason, the alarm needs a way that doesn't lead through the server. Who gets it, and how, is a question for alarm management, which has no design yet.

## Planned stops

An update or a person may stop the server on purpose. The program that does it tells the watchdog for how long, at most 10 minutes. After that, the watchdog checks again by itself, so nobody can forget to turn it back on.

## Who watches the watchdog

- **The service manager** starts it again if it crashes.
- **The server** notices if nothing comes from it anymore, and reports `watchdog-silent`. In this way, each of them watches the other.
- **Something outside the computer** has to notice if neither of them runs, such as when the computer is off. The watchdog sends it a sign of life every minute, and a missing one raises the alarm. This is optional, because it needs a service that somebody else runs.

## Where it isn't needed

| Place | What does its job |
| --- | --- |
| A server in Kubernetes | [Its own checks](https://kubernetes.io/docs/concepts/workloads/pods/probes/) of `/healthz` and `/readyz` |
| A worker | The server, which notices [its silence](detectors.md#placement-of-detectors) |
| A workload supervisor | Its worker |
| `afakt` with `--local` | Nothing. There's no server. |

## Tests that have to pass

- A server that hangs is running again within two minutes, and the evidence is there.
- A part of the server that's stuck makes `/healthz` fail, even if the server still answers.
- Without a database, the watchdog raises an alarm, and doesn't restart the server.
- A server that hangs again right after its restart leads to an alarm, and not to a second restart.
- Running workloads go on during all this.
- When someone ends the watchdog, it comes back. When it stays away, the server reports it.
