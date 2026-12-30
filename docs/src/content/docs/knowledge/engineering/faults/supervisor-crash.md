---
type: Fault
title: A workload's supervisor crashes
description: The process that runs a local workload's virtual machine ends, and the virtual machine ends with it.
x-afakt-id: 01maff46v6f0pv5as0hqastga2
x-afakt-fault-status: approved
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
  - test: "internal/adapter/outbound/vmprovider/boottest/vz_darwin_test.go#TestCrash"
    shows: real-guest
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestLostWorkload"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestDiscard"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
  can-cause: [mac-disk-full.md, workload-ends-during-command.md]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [Serve, supervise]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [Lost, DiscardLost]
---

# A workload's supervisor crashes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real guest, Stand in |

Each workload has one supervisor process, which runs its virtual machine. If the supervisor crashes or something kills it, the virtual machine ends at once.

## Effect

Everything running in the workload ends, and so does anything not yet written to its disk. The files stay, except with `run --rm`. Nothing can connect to the virtual machine's guest again, because it's gone. Severity is 4 because people lose running work.

## Cause

A bug in the supervisor or the hypervisor library, or macOS ending the process. Nobody has seen one, so probability is a guess.

Reproduced at `34fcbfc18` with a real workload: a test ended its supervisor with `SIGKILL` while a command wrote a line to a file each second. The virtual machine ended within 2 seconds. Its disk had a file that the command had synced, but none of the lines from the 6 seconds before the crash.

## Prevention

None.

## Detection

A waiting `exec` or `run` prints `the connection to the guest was lost, and the command may still be running`. `exec` returns 1, and `run` returns 125. For `run`, that comes from reading the code. After that, `exec` and `shell` say `is lost: its supervisor is gone`, `list` shows the workload as `lost`, and `view` says `its supervisor is gone, so its main process has ended`. If the supervisor saved the exit status before the crash, the workload stays `exited`, with that status.

## Handling

### What afakt does

`exec` and `shell` refuse the workload. The error has the `delete` command for a `lost` one, and the exit status for one that's `exited`. afakt keeps the files for ordinary workloads, except for what's in the folder `boot`, such as the kernel. The next command that looks at the workload deletes that, even if it's only `list`. With `run --rm`, the waiting command deletes all the files when the supervisor ends. If that command has exited too, the files stay until the next `run` or agent launch on this computer deletes them.

### What to do

`delete` removes the workload's files, and nothing can bring them back. If you need any of them, copy the workload's folder first. `afakt workload view --local ID` shows the folder. The files from `/workspace` are in its file `work`, a Linux disk image that macOS can't open by itself. [Read the copy on a Linux computer](main-process-ends-first.md#what-to-do), without mounting it. Then run `delete`.

### Not built yet

The plan has no command that copies files out of an ended workload. A [snapshot](../architecture/workloads/snapshots.md#taking-one) and a workload from it do that, after the next instance has saved the disks. Nobody has decided whether the error should say that the files are still there.
