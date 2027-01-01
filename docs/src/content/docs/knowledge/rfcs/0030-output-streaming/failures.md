---
type: RFC Page
title: Failures
description: What becomes of the output when a part of the path fails, and what differs on Linux, macOS, and Windows.
x-afakt-id: 01mb81t6vjerpbag8pb3gaa4fq
generated:
  by: claude-code/claude-opus-5-6
  at: "2027-01-01T07:18:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, server]
sidebar: {label: Failures, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Failures

## Outcomes

| What fails | What happens to the output | The log |
| --- | --- | --- |
| **The instance ends before its process starts,** such as with an image that doesn't exist | There's none | [`Complete`, `NotStarted`](log-format.md#an-instance-that-ends-before-its-process-starts) |
| **The connection to the guest drops** | The virtual machine ends with it, [for now](#a-second-sign-in-of-the-guest). The host keeps what it had received. The output that was still in the guest doesn't arrive. That's 16 MiB at most | `Incomplete`, `GuestLost` |
| **The guest crashes or restarts** | The same. A restart in the guest ends the virtual machine | `Incomplete`, `GuestLost` |
| **The workload proxy ends** | The supervisor ends the virtual machine. The same | `Incomplete`, `GuestLost` |
| **The supervisor crashes** | The virtual machine ends with it, and the host's files stay. The worker sends them, without a last line that's only half there. Then it ends the log | `Incomplete`, `SupervisorLost` |
| **The worker ends or restarts** | The supervisor writes on. The next worker sends from the server's position. Nobody loses anything, as long as the host's log isn't full | Goes on |
| **The worker's computer fails** | The server stores what it has in memory. The last second or so never arrived, and more if the connection was slow | `Open` until the instance counts as lost. Then `Incomplete`, `WorkerLost` |
| **The server restarts** | It stores its memory first, for at most 5 seconds. After a crash, the worker sends again from the position that's stored. Readers connect again and see each byte once | Goes on |
| **The server is away for longer** | The host collects up to 50 MiB for each log. After that, `Newest` loses its oldest part, and `Whole` makes the program wait. While the worker's disk has room, a stop still gets [the rest](limits.md#backpressure) into a `Whole` log | Goes on, perhaps with a gap `Dropped` |
| **The store takes no logs,** because it's full, its disk is low, or (proposed) it refuses writes or fails for another cause | The host keeps it, as when the server is away. An agent's run waits once its log on the host is full, and [says so](limits.md#while-the-store-takes-no-logs). The server refuses a new agent launch. A read shows that [output may still be to come](reading.md#output-still-to-come) | Goes on |
| **The object store refuses a write** | The same. The worker gets an error and tries again. It waits for 1 second at first, and later for 30. [This fault](../../engineering/faults/content-store-unavailable.md) exists already for the store of today. After a [full disk](limits.md#a-full-disk), the store refuses until NATS starts again | The same |
| **The database is away** | The same | The same |
| **The guest's system disk is full** | With `Newest`, the guest counts what it can't write, and tries again with the next piece. The program doesn't wait. With `Whole`, the guest doesn't drop a byte. It stops reading the pipe and tries again, and the agent waits (proposed) | `Newest`: a gap, `NotWritten`. An `exec` fails with an error that says so. `Whole`: no gap |
| **The host's disk is full** | The supervisor does the same, and writes one line to its own log | The same |
| **Somebody or a time limit stops an agent's run while the worker's disk is full** | The run's last output may not reach the log | [`Incomplete`, `SupervisorLost`](log-format.md#a-log-that-lost-its-tail) (proposed), if the run loses output |
| **Somebody or a time limit stops an agent's run while only the guest's disk is full** | A `Whole` log has to get each byte. [How the guest hands over the rest](limits.md#backpressure) isn't designed yet | Never `Complete` without each byte |
| **A stored segment has wrong bytes** | The server notices by the digest. Before the response starts, it answers `500 LogDamaged` (proposed). After the `200` stream has started, it sends a `Stop` with the reason `LogDamaged` at that position (proposed), and never a shorter answer. A read with an `offset` after the segment still works | Doesn't change |
| **A log never ends,** because a process hangs | More can come until the workload ends | `Open` |

- **No failure makes a log look complete that isn't.** It gets `Complete` only through the size that the guest reports at the end, or if no process started.
- **No failure of the path ends a program,** apart from an agent that has to wait, and whose time limit then ends it. When it waits for the store, [its launch says so](limits.md#while-the-store-takes-no-logs). Its run also needs the server for each request to its model, so it can't go on without it anyway.
- **A delete waits until the server has the end of each log,** for at most 15 seconds, as [Workload lifecycle](../../engineering/architecture/workloads/lifecycle.md) says. After that, the delete goes on, and the worker keeps the files of a log until the server has its end (proposed). `delete --force` on a silent worker doesn't wait. Those logs end with `WorkerLost`.

**The exit status goes its own way.** A lost part of the output doesn't change the outcome of the instance, and a known exit status doesn't make a log complete.

## Why nothing arrives twice

- **The supervisor only appends,** so the same position always has the same bytes.
- **The server adds entries only at the end of a log.** It compares the offset, and answers `409` with the right one.
- **After a lost answer,** the worker sends the same entries again. It gets `409` with the right position, and goes on from that one.
- **A second worker program** has a higher run number, and the server refuses the old one.
- **A segment and its row** become valid in one transaction. An object without a row goes away in the next cleanup.

## A second sign-in of the guest

Today, a guest signs in once for each boot. If its session ends, the virtual machine does too. For that reason, output that the host has received counts as taken, and the guest can delete it without an answer.

Once a guest can sign in again, this changes:

- **The supervisor confirms a position** after it has written the entries to its file. The guest then deletes only what's confirmed. The call exists as a proposal, [`confirmOutput`](../../engineering/architecture/workloads/vm-control-api.md#tasks).
- **After the new sign-in, the host asks with its position,** and the log goes on without a gap. Programs run on meanwhile, and wait if 16 MiB aren't confirmed.
- **If the guest agent restarts,** it finds the end of its logs in their files.
- **Another boot is another instance.** Its logs start at 0.

The worker, the server, and the readers don't change.

## Linux, macOS, and Windows

The design is the same on each system. It doesn't need the system's messages about changed files, or a feature of a hypervisor. These points differ:

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Deleting a host log that the worker has open | Works | Works | Works only if each program opens it through Go's `os.Root`. A file from `os.Open` refuses it |
| The end of the virtual machine without its supervisor | The kernel ends it | The framework ends it | Hyper-V ends it, as planned |
| The guest | The same program on each one | | |

- **For Windows,** this is from the source of Go 1.27.5: `syscall.Open` shares a file for reading and writing, and the functions behind `os.Root` also for deleting. Today's code [already opens the output through a root](../../../../../../../internal/modules/workloads/internal/adapters/vmprovider/managedstreams.go). If a delete fails anyway, the supervisor tries again with the next file.
- **For the end without a supervisor,** it's from the measurements in [Supervision](../../engineering/architecture/workloads/supervision.md#dead-processes).
- **The server stores logs in the same way everywhere,** but the speed of the disk differs. On macOS, Go asks the disk to empty its cache with each sync.
- **The [trials of the store](limits.md#trials-of-the-store) measured two systems.** On macOS: the speed of writes, and the delay of events beside them. On Linux: the start and the memory of a store with 8 GiB. A start took 10 ms after a clean stop that came more than 2 minutes after the last write, and 6 and 10 seconds after a `SIGKILL` during writes. For the full disk, `strace` made the writes fail. Nobody has measured Windows.
- **Nobody has run this design** on any of the three. [The switch](steps.md#steps), step 12, needs the test with a real workload on each.
