---
type: RFC Page
title: Hostile output and secrets
description: What the server never does with output, and who may read it. Also what afakt promises about secrets, and where telemetry begins.
x-afakt-id: 01mb81t6w1fhgbwhjpzf3hdwvw
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Security, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Hostile output and secrets

## Output is hostile

Programs in a workload can print any bytes, without an end. If an attacker controls the guest agent, the sizes and the order can be false too.

**The server never does this with output:**

- open, unpack, or run it, or look in it for a command, a path, or an address
- put a part of it into its own logs, its error messages, an event, an [audit record](../../../../../requirements/audit-no-content.yaml), a metric, or the history of a workflow
- decide anything about a workload from it, because the end and the exit status have a message of their own
- send it as a page: an answer has the media type `application/jsonl` and the header `X-Content-Type-Options: nosniff`, with the output in Base64
- believe the guest's count

For the last one, the supervisor counts the bytes for itself. Only the size of a gap comes from the guest. If the guest has another number at the end, the log is `Incomplete`.

**One count comes from the proxy.** With the Agent Client Protocol (ACP), standard output doesn't pass the supervisor. For that reason, the proxy counts the bytes that it [passes on](path.md#room-for-harness-events) and sends their number, `total` in `outputPassedOn` (proposed). That goes on top of the supervisor's own count. A sum that differs from the size that the guest reports makes the log `Incomplete`. Also, the proxy sends that size to the supervisor only after the session's owner has confirmed the last of those bytes (proposed).

**One part of the server does read an agent's output:** the harness's adapter, which looks for the answer and the outcome. It belongs to the agents layer, and has [limits of its own](../../engineering/architecture/agents/execution.md). A success that the agent made up is still only a claim.

The commands have others:

- **On a terminal,** each control character, each control sequence, and each character that turns the direction of text shows as text. Line breaks, tabs, and colors stay. That's the approved requirement [`control-sequences`](../../../../../requirements/command-line-tool/workload-commands/control-sequences.yaml). The filter keeps its state from one entry to the next, because a sequence can arrive in two pieces.
- **After a gap, the filter starts again,** so half a sequence before the gap can't hide the text behind it.
- **A file or a pipe gets each byte unchanged.**
- **Text from output never goes into an error message** of a command.

**An agent that reads a log reads text from a stranger.** It can contain instructions that look like they're from a person. The commands can't prevent that. `--json` keeps the text in one field. An agent then sees where it begins and ends.

## Who may read a log

| Permission | Allows |
| --- | --- |
| `workloads.logs.read` | To list and read the logs of containers |
| `workloads.execs.read` | To read the log of a command, as [already proposed](../../engineering/architecture/workloads/command-execution.md#routes-and-permissions) |
| `workloads.logs.delete` | To delete stored logs |

- **The server checks each request itself,** because who somebody is doesn't give them a right yet.
- **For a reader that follows, the server checks again every minute,** and closes the connection when somebody has taken the right away.
- **A worker may only add to the logs of an instance that it has claimed.** It can't read a log from the server.
- **A workload can't read a log,** not even its own, because it has no identity for these routes.
- **Until the API has policies,** whoever may use the API can read each log, as with everything else about a workload.

**Reading a log doesn't write an audit record.** Agents read logs all the time. The page on command execution proposes a record for each `logs`, and this RFC takes that back. Each deletion has a record with the caller and the instance. It doesn't have the contents.

The supervisor's user alone can open the files on the host, as the server's user can for the store. Neither encrypts them.

## Secrets in output

**What afakt promises:** the values of credentials that [the server](../../engineering/architecture/secrets/index.md) or the proxy adds to a request never get into the guest. No program there can print what it never had. That covers the tokens for models. The one exception is a service that repeats a credential in its answer. [RFC-0009](../0009-credential-brokering/requests.md#answers) has a later step for that.

**What afakt doesn't promise:** that a log is free of secrets. A program can print a password from the repository, or a token that it made itself. It can also print a key that somebody put into a variable. Treat a log like the files of its workload. **A log without a limit keeps every secret that a program printed into it.** The log of an agent's run has no cap and no age, so a secret in it stays until a person deletes the log, or the agent's task or conversation.

**afakt doesn't look for secrets in output.** A search for known patterns fails for a secret that's split over two lines, encoded, or unknown. It would also change bytes, and the positions after them. People would rely on it, and a program can get around it. What helps:

- **A person can delete the logs** of an instance at once, [also during the run](retention.md#what-deletes-a-log).
- **The server doesn't store the output of commands,** where people look at files and variables.
- **A `Newest` log goes after 30 days.** A `Whole` log [doesn't](retention.md#the-logs-of-agents).
- **The arguments of a command aren't in its log.** They can have a secret too. They stay in the command's own record.

## The line to telemetry

**Who wrote the text decides, and not where it appears.** A line of the supervisor is telemetry even if it quotes a guest. A harness prints output, even if that looks like a log line of afakt.

| Text | Kind | Goes to |
| --- | --- | --- |
| What a process in a container prints | Process output | The log in this RFC |
| Lines of `afakt-workload`, `afakt-workload-proxy`, the guest agent, the worker, and the server | Telemetry | [The collector](../../engineering/architecture/observability/index.md) |
| The console of the guest's kernel | Telemetry about afakt's own machine, with text from a guest | The same, with its own limit of 1 MiB |
| The supervisor's copies after a failed start | Telemetry | The same. At most 5 stay, as today |
| Logs, spans, and metrics that a harness sends by itself | Telemetry from a workload | The same, by the worker's address for it |
| What an agent said and did | The transcript | Its own store |

Telemetry may lose a little. The log has to say what it lost. Output is content, and telemetry must not have any. For that reason, **process output never goes to the collector,** not even as a copy.

This RFC needs the following from the design of telemetry, and doesn't design it:

- **Names for the workload, the instance, and the container** in the lines of the supervisor, so that somebody can go from a log to the lines about the same time.
- **Counters and sizes:** bytes that afakt took or dropped, and why. Also how much waits for the server, how long a write to the store takes, and how full the store has become. One more is [the size of each agent's log](retention.md#the-size-of-each-log). A label never has the name or the ID of a workload or of a launch.
- **An alarm** when the store for logs is 80% full or its disk has less than 20 GiB free (proposed), when a write to it fails, and when the server takes no output for 5 minutes.
- **Its own limits and its own store,** so that the two can't fill each other's.
- **A rule for text from a guest** in afakt's own lines: quoted, cut, and never the output of a process.
