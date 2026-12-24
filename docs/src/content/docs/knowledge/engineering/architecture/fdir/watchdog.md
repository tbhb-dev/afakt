---
type: Architecture
title: The watchdog
description: How a small separate program notices that the server hangs or is gone, what it does about it, and which agent it starts when the server stays down.
x-afakt-id: 01majd78yaezbay4hgw8v2fds3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T19:13:32Z"
tags: [afakt, faults, architecture]
sidebar: {label: Watchdog, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The watchdog

<!-- cspell:words WATCHDOG SIGQUIT launchd -->

The [fault manager](index.md) runs inside the server, so it can't notice that the server itself hangs. `afakt-watchdog` does. It's a small program of its own, on the same computer.

**Today, the program can only notice a hang.** `afakt-watchdog` [looks at the server once](#one-check), writes down what it saw, and ends. A person has to start it, because it isn't in a release or a service yet. It doesn't restart the server. The server's `/healthz` names its process. Everything else on this page is a plan.

Decisions exist for these points, and the rest of this page is a proposal:

- It's a separate program on the server's computer.
- It may restart a server that hangs, at most once in an hour.
- It starts [an agent](#the-agent-that-it-starts) when the server stays down. That agent works outside a workload.
- [`afakt-observer`](observer.md), on another computer, notices when nothing comes from the watchdog anymore.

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

## Why on the same computer

Only a program on that computer can restart the server without a way in from outside, and a login that lets one computer repair another is a risk of its own. There's a second reason. Seen from another computer, a server that hangs looks the same as a broken network.

Kubernetes splits the work in the same way. On each node, an agent [restarts containers](https://kubernetes.io/docs/concepts/workloads/pods/probes/), and the control plane notices when [a node stops sending its heartbeat](https://kubernetes.io/docs/concepts/architecture/nodes/#node-heartbeats).

**Computers with a worker need a watchdog too (proposed).** `afakt-worker` is a program of its own, also next to a server. The server notices when a worker on another computer hangs, but it can't restart that worker. Running workloads go on during the restart, because each one has its own supervisor.

## One check

```sh
afakt-watchdog --service=NAME --address=127.0.0.1:8080 --folder=FOLDER
```

According to the plan, the service manager starts this command 15 seconds after its last run ended. A check asks `/healthz` and waits up to 5 seconds for the answer. Then it looks at the process that answered last:

| State | Meaning |
| --- | --- |
| `answers` | `/healthz` answered with status 200 and a process ID |
| `silent` | No answer, but the process runs. This is the first or second miss in a row. |
| `hangs` | The third miss in a row, or a later one |
| `paused` | No answer, because a signal or a debugger has stopped the process |
| `down` | The process is gone, or no server has ever answered. A new one may be starting. |

**Only a process that runs can miss a check.** A server that crashed, or never started, is `down` and never `hangs`. Any other result than a miss starts the count again. After a gap of more than 45 seconds, the computer probably slept, and earlier misses don't count either. Nor do they if somebody set the clock back.

**A server that shuts down in an orderly way can look like one that hangs.** It closes `/healthz` first, and its process can go on for a while. If the watchdog misses it three times in that phase, the state is `hangs`. That's harmless while the watchdog doesn't restart the server. The [restart](#restart-steps) has to tell the two apart.

**The record is `watchdog.json`,** in the folder that the option `--folder` names. Each change of the state goes into the log, such as `server-hangs`. A damaged record counts as an empty one. The log then has the warning `record-damaged`, and the same check writes a good record. Until the server answers again, its state is `down`, because the watchdog no longer knows its process.

**A check ends after a minute at the latest,** with an error, even if a disk doesn't answer. The service manager doesn't start another check while one runs.

## What it checks

| Question | Asks | If the answer is no |
| --- | --- | --- |
| Is the server alive? | `/healthz`, 15 seconds after the last check | After three misses in a row, it has the service manager restart the server |
| Can the server work? | `/readyz`, every 10 seconds | After 5 minutes, it raises an alarm. It doesn't restart anything, and doesn't start an agent. |
| Is the worker alive? | The worker's own `/healthz` | After a minute, it has the service manager restart the worker, and tells the server |

**Not ready isn't a reason for a restart.** The database may be down, and a restart wouldn't change that. The fault manager is alive then, and handles it. Its alarm goes [only to the operator](../alarms/index.md#while-the-server-is-down) for now. Later, once a real outage has shown the need, the watchdog could also start an agent at the server's request, because the server can't do that itself without its database or Temporal.

**`/healthz` answers 200 while the server can handle a request,** as [`go-service-002`](../../../../../../rules/engineering/go/service.yaml) says. The plan has one exception. Once there's a fault manager, `/healthz` also fails if that hangs, because nothing in the process could react then.

**The answer includes the process ID:** `{"status":"ok","pid":71234}`. The server gives it without asking any other service. With this ID, the watchdog can tell a server that hangs from one that has ended or is still starting.

**For any other part that hangs, the fault manager restarts only that part,** and raises an alarm if that doesn't help. The server as a whole keeps running, because a restart would end the live jobs in the built-in Temporal. Each part that the server can't do without gives a regular sign of life. [F Prime](https://fprime.jpl.nasa.gov/latest/Svc/Health/docs/sdd/), from the National Aeronautics and Space Administration (NASA), checks its parts like that, and each has to answer from its own thread.

## Restart steps

The service manager does each restart, at the watchdog's request. It also sends every signal.

1. **It saves the evidence.** On Linux and macOS it has the service manager send the signal `SIGQUIT`, and a Go program then [writes what each part is doing, and ends](https://pkg.go.dev/os/signal). Windows needs another way.
2. **After 10 seconds, if the server is still there,** the service manager ends it by force.
3. **The service manager starts it again.** The watchdog never starts the server itself, so there's only one that does.
4. **Once the server is ready, it hears why** from the watchdog. The fault then shows in the history, as `server-hangs`.

**This restart is all right even though the built-in Temporal loses its jobs.** In a server that hangs, they don't go on anyway. If only the fault manager hangs, they're the price of getting it back. For a server that still works, that's [a reason not to restart it](recovery.md#recovery-actions).

**The watchdog restarts the server at most once in an hour.** If the server hangs again before that, the watchdog raises an alarm and starts the agent. The limit counts for that agent too. After it, a restart needs a person's yes. The count is in a file.

**It can start in observe mode,** as [each new action](recovery.md#trying-out-a-new-action) does.

## The agent that it starts

For most alarms, the server starts an agent. When it's down, the watchdog does.

A person gets the alarm at the same moment, even if no agent can start.

**This agent works outside a workload.** Inside one, even with `--local`, it couldn't see the computer that it has to repair. The LLM gateway is down too, and that leaves a direct connection to the vendor.

**Claude does this job, with a token of its own.** The command `claude setup-token` makes one that [lasts a year](https://code.claude.com/docs/en/authentication) and uses a subscription. Because the secrets service is down as well, the token is in the computer's own credential store. Once a day, the watchdog checks that it still works. A month before it ends, the watchdog reports a fault, and a person makes a new one.

| Allowed | Actions |
| --- | --- |
| By itself | Read afakt's logs, state, and disk use. Restart the server, within the same limit of once in an hour. Clear afakt's caches. |
| After a person says yes | Go back to the previous version. Stop running workloads. Change settings. |
| Never | Delete data. Read other secrets. Change permissions or alarm definitions. Touch anything outside afakt. |

**A user account of its own enforces this.** Rules for shell commands in Claude Code [aren't a security boundary](https://code.claude.com/docs/en/permissions). The account can read afakt's logs and state, but none of its other files. For each allowed action there's one fixed command. The commands of the second row need a person's yes each time. Only one agent runs at once, for at most 30 minutes, and its full record goes into the history when the server is back.

## Its alarm

The alarm can't lead through the server. [Alarm delivery](../alarms/delivery.md) describes that way.

## Planned stops

An update or a person may stop the server on purpose. The program that does it tells the watchdog for how long, at most 10 minutes. After that, the watchdog checks again by itself, so nobody can forget to turn it back on.

## Who watches the watchdog

- **The service manager** starts it again if it crashes.
- **The server** notices if nothing comes from it anymore, and reports `watchdog-silent`. In this way, each of them watches the other.
- **[`afakt-observer`](observer.md)** notices if neither of them runs, such as when the computer is off.

## Where it isn't needed

| Place | What does its job |
| --- | --- |
| A server in Kubernetes | [Its own checks](https://kubernetes.io/docs/concepts/workloads/pods/probes/) of `/healthz` and `/readyz` |
| A workload supervisor | Its worker |
| `afakt` with `--local` | Nothing. There's no server. |

## Tests that have to pass

- A server that hangs is running again within two minutes, and the evidence is there.
- A fault manager that hangs makes `/healthz` fail.
- Any other part of the server that hangs restarts alone, with an alarm if that doesn't help, and the server keeps running.
- Without a database, the watchdog raises an alarm, and doesn't restart the server.
- A server that hangs again right after its restart leads to an alarm, and not to a second restart.
- Running workloads go on during all this.
- When the server can't start, an agent starts, and a person gets the alarm even if that fails.
- The agent can't restart the server a second time in an hour without a person's yes.
- The agent's account can't read a secret, delete data, or run a command that isn't on its list.
- When someone ends the watchdog, it comes back. When it stays away, the server reports it.
