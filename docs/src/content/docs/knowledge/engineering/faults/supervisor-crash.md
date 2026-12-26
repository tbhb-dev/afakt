---
type: Fault
title: A workload's supervisor crashes
description: The process that runs a local workload's virtual machine ends, and the virtual machine ends with it.
x-afakt-id: 01maff46v6f0pv5as0hqastga2
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:43:48Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestLostWorkload"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestDiscard"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md, workload-ends-during-command.md]
x-afakt-code:
  - file: internal/driver/windows/hcs/driver_windows.go
    names: [release]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [Serve, supervise]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, DiscardLost]
---

# A workload's supervisor crashes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

Each workload has one supervisor process, which runs its virtual machine. If the supervisor crashes or something kills it, the virtual machine ends at once.

## Effect

Everything running in the workload ends, and so does anything not yet written to its disk. The files stay. Nothing can connect to the virtual machine's guest again, because it's gone. Severity is 4 because people lose running work.

## Cause

A bug in the supervisor or the hypervisor library, or macOS ending the process. Nobody has seen one, so probability is a guess.

With the driver for Windows, which no command starts yet, the files `NAME.vhd` of the disks then stay in the workload's folder. The driver refuses to start a virtual machine there until someone removes them. A removal that fails at the virtual machine's end leaves them too. This comes from reading the code.

Reproduced at `34fcbfc18` with a real workload: a test ended its supervisor with `SIGKILL` while a command wrote a line to a file each second. The virtual machine ended within 2 seconds. Its disk had a file that the command had synced, but none of the lines from the 6 seconds before the crash.

## Prevention

None.

## Detection

A waiting `run` reports a failed call with status 125. That comes from reading the code. A waiting `exec` prints `the connection to the guest was lost, and the command may still be running`, and returns 1. The next command for that workload says `is lost: its supervisor is gone`, and `list` shows it as `lost`. If the supervisor saved the exit status before the crash, the workload stays `exited`, with that status.

## Handling

### What afakt does

`exec` and `shell` refuse the workload. The error has the `delete` command for a `lost` one, and the exit status for one that's `exited`. afakt keeps the files for ordinary workloads, except for what's in the folder `boot`, such as the kernel. The next command that looks at the workload deletes that, even if it's only `list`. With `run --rm`, the caller can also remove them when it reaps the crashed supervisor.

### What to do

Before you run `delete`, copy the workload's folder if you need anything from it. `afakt workload view --local ID` shows the folder. The work is in its file `work`, a Linux disk image. macOS can't open it by itself, so use a Linux computer.

### Not built yet

Nobody has decided how to reach the files of a lost workload through afakt, or whether the error should say that they're still there.
