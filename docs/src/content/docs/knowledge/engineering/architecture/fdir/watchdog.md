---
type: Architecture
title: The watchdog
description: How a small separate program notices that the server hangs or is gone, what it does about it, and which agent it starts when the server stays down.
x-afakt-id: 01majd78yaezbay4hgw8v2fds3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:36:00Z"
tags: [afakt, faults, architecture]
sidebar: {label: Watchdog, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The watchdog

<!-- cspell:words WATCHDOG SIGQUIT launchd -->

The [fault manager](index.md) runs inside the server, so it can't notice that the server itself hangs. `afakt-watchdog` does. It's a small program of its own, on the same computer.

**Not built yet: nothing installs or starts it.** It isn't in a release, and the server isn't a service that launchd could restart. A person has to start each check. The program [looks at the server once](#one-check), writes down what it saw, and ends. On a Mac, it asks a server that hangs for [a stack dump](#the-stack-dump), and then has launchd [restart it](#restart-steps). Everything else on this page is a plan, such as the alarm and the agent.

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
afakt-watchdog --service=server --address=127.0.0.1:8080 --folder=FOLDER
```

On a Mac, the service `server` is the job `dev.afakt.server` of the user who runs the check. `FOLDER` is the folder of the server's database, because the server puts its stack dumps there.

According to the plan, the service manager starts this command 15 seconds after its last run ended. A check asks `/healthz` and waits up to 5 seconds for the answer. Then it looks at the process that answered last:

| State | Meaning |
| --- | --- |
| `answers` | `/healthz` answered with status 200 and a process ID |
| `silent` | No answer, but the process runs. This is the first or second miss in a row. |
| `restarted` | The third miss in a row. The service manager restarts the server. |
| `hangs` | The third miss in a row, or a later one, but less than an hour after a restart, or without a service to restart |
| `paused` | No answer, because a signal or a debugger has stopped the process |
| `down` | The process is gone or has closed its port, or no server has ever answered. A new one may be starting. |

**Only a process that runs can miss a check.** A server that crashed, or never started, is `down` and never `hangs`. Any other result than a miss starts the count again. After a gap of more than 45 seconds, the computer probably slept, and earlier misses don't count either. Nor do they if somebody set the clock back.

**A slow start isn't a hang.** After an update, the server may change its database for a long time before it answers. Its new process can't miss a check until it has answered once.

**An orderly end isn't a hang either.** The server closes its port first, and can then save secrets for up to a minute. The system refuses a connection to a closed port at once, so the state is `down`. A server that hangs still has its port open. The system then takes the connection, or resets it when its queue is full, and nobody answers.

**The record is `watchdog.json`,** in the folder that the option `--folder` names. Each change of the state goes into the log, such as `server-hangs`. A damaged record, or one without a state, counts as an empty one. The log then has the warning `record-damaged`, and the same check writes a good record. Until the server answers again, its state is `down`, because the watchdog no longer knows its process. It also no longer knows the last restart, so the next one has to wait for an hour.

If a check can't save what it saw, it logs `record-not-saved` with the state, the process ID, and the reason. It does this for each such check, even if it sees the same state again. A check that would restart the server reports `hangs`. With a failed write, the watchdog leaves the saved miss count in place and skips the stack dump and restart for that check.

**Only one check runs at a time.** Each one holds a lock on `watchdog.json.lock`, and a second one ends at once. If something ends a check halfway, it can leave a file whose name starts with `.new-`. After an hour, the next check deletes it.

**A check ends after about a minute at the latest,** with an error, even if a disk doesn't answer. The service manager doesn't start another check while one runs.

**A check never waits for the reader of its log before a restart.** Only at its end does it give a slow reader a second. After that, it drops the lines that nobody took.

## What it checks

| Question | Asks | If the answer is no |
| --- | --- | --- |
| Is the server alive? | `/healthz`, 15 seconds after the last check | After three misses in a row, it has the service manager restart the server |
| Can the server work? | `/readyz`, every 10 seconds | After 5 minutes, it raises an alarm. It doesn't restart anything, and doesn't start an agent. |
| Is the worker alive? | The worker's own `/healthz` | After a minute, it has the service manager restart the worker, and tells the server |

**Not ready isn't a reason for a restart.** The database may be down, and a restart wouldn't change that. The fault manager is alive then, and handles it. Its alarm goes [only to the operator](../alarms/index.md#while-the-server-is-down) for now. Later, once a real outage has shown the need, the watchdog could also start an agent at the server's request, because the server can't do that itself without its database or Temporal.

**`/healthz` answers 200 while the server can handle a request,** as [`go-service-002`](../../../../../../rules/engineering/go/service.yaml) says. The plan has one exception. Once there's a fault manager, `/healthz` also fails if that hangs, because nothing in the process could react then.

**The answer includes the process ID:** `{"status":"ok","pid":71234}`. The server gives it without asking any other service. With this ID, the watchdog can tell a server that hangs from one that has ended or is still starting.

**For any other part that hangs, the fault manager restarts only that part,** and raises an alarm if that doesn't help. The server as a whole keeps running, because a restart breaks off every open request and can end running agent launches. Each part that the server can't do without gives a regular sign of life. [F Prime](https://fprime.jpl.nasa.gov/latest/Svc/Health/docs/sdd/), from the National Aeronautics and Space Administration (NASA), checks its parts like that, and each has to answer from its own thread.

## Restart steps

The service manager does each restart at the watchdog's request. The watchdog itself never does. This works on a Mac. On other systems, the check fails with an error and the state stays `hangs`.

1. **The watchdog writes the restart into its record first.** If that fails, it restarts nothing. A crash in the middle then can't lead to a second restart.
2. **It asks the service manager for the service's process.** If that isn't the one that stopped answering, it restarts nothing, and the restart doesn't count. The server may have ended since, or somebody runs it in a terminal. If launchd's answer has a format that the watchdog doesn't know, it restarts nothing either, and the check's error says so.
3. **The service manager restarts the service.** It asks the server to end, and ends it by force if it doesn't. For launchd, the job's definition says how long that takes, 5 seconds if it doesn't say so.

The plan is that the server hears why from the watchdog, once it's ready again. The fault then shows in the history, as `server-hangs`.

**This restart is all right even though it can end running agent launches,** and a built-in Temporal without a folder for data loses all its jobs. In a server that hangs, they don't go on anyway. If only the fault manager hangs, they're the price of getting it back. For a server that still works, that's [a reason not to restart it](recovery.md#recovery-actions).

**The watchdog restarts the server at most once in an hour.** After that hour, it restarts a server that still hangs again, without a person's yes. At night, nobody could give one. A restart that the service manager refuses counts too, because nobody knows how far it got. If somebody sets the clock back, the hour starts again.

**After a second hang within the hour, the watchdog raises an alarm and starts the agent (planned).** The limit counts for that agent too.

## The stack dump

**The server writes down what each of its goroutines is doing when it gets the signal `SIGQUIT`,** and goes on running. A person can later use that to find out why it hung.

1. **At the second miss in a row, the watchdog sends the signal to the process that stopped answering.** Right before, it asks the service manager whether that's still the service's process. A new server has another process number, so the signal can't end it. The server that hangs then has until the third miss to write the dump, about 15 seconds.
2. **The log of the check has `dump-requested`,** or `dump-request-failed` with the reason. A request that fails doesn't hold up the restart. After 10 seconds, the watchdog gives up on it, so that the next check still counts as the third in a row.
3. **At the third miss, the entry `server-hung` names the dump** in `afakt.server.dump`. It's `missing` if the server didn't write one after its last answer, or if it writes them to another folder. For that case, `afakt.server.dump_folder` says that the watchdog looked in the one that `--folder` names. Logs don't contain paths.

**A dump has no values, because they can be secrets.** It has the names of functions and files with line numbers, and the number of goroutines with the same stack.

Arguments, labels, and the texts of errors aren't in it. For that reason, the server doesn't use the dumps that Go can write by itself. Of each stack, Go keeps only the innermost 32 calls.

**The file is `server-dump-TIME.txt`,** beside the server's database. The time is when that server started. The server opens the file at its start, because one that has run out of file descriptors couldn't do it later. A second dump of the same server replaces the first. Each start deletes the empty files, and all but the newest four others.

**The signal doesn't end a server that has a folder for its database.** If the server can't open the file, it logs a warning at its start and goes on without dumps. A server ends from it if its database is in memory, or if it hasn't taken the lock on its database yet. The watchdog sends nothing to a server that hasn't answered before.

A person can ask for a dump too, [with `kill -QUIT`](../../faults/server-hangs.md#what-to-do).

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
