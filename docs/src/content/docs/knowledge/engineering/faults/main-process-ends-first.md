---
type: Fault
title: A main process ends while people use the workload
description: Every other command in the workload is killed, and nobody can read the files through afakt anymore.
x-afakt-id: 01mamxm26nebqban0wdw9hpjb1
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:10:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/killed_internal_test.go#TestWhyKilled"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestLostWorkload"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/local/host_test.go#TestEndedWorkload"
    shows: stand-in
  - test: "test/e2e/workload/workload_test.go#TestLocalRun"
    shows: real-guest
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/app/workload/killed.go
    names: [whyKilled]
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [Enter, checkExit]
  - file: internal/guest/runtime/workload_linux.go
    names: [follow, report]
  - file: internal/guest/runtime/process_linux.go
    names: [await]
---

# A main process ends while people use the workload

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Real guest, Stand in |

The command that someone gives `create` or `run` is the main process of the workload. When it ends, for whatever reason, the container ends with it.

## Effect

The kernel kills every other command and shell in the workload at once, without a warning. From then on, `exec` and `shell` refuse the workload, so nobody can copy its files out. That's also true for the results of the main process itself. Severity is 4 because people lose running work. The files stay on the workload's disk.

## Cause

- **The main process finishes,** while an agent or a person works beside it.
- **It crashes,** or [the workload runs out of memory](workload-memory-full.md).
- **A `run` without `--rm` ends,** and somebody wants the files that it made.

Reproduced at `00763aa28` with a real workload. Its main process ended after 12 seconds, while a command from `exec` wrote a line each second. The command ended with status 137. The next `exec` couldn't read the lines that it had written. Probability is 3, a guess. People use `run` and `exec` together for this, and nobody has counted how often it goes wrong.

## Prevention

None. Without a main command, `create` starts a process that never ends.

## Detection

`exec` and `shell` return 137. When afakt has the main process's exit record, standard error says `main-process-ends-first: the workload's main process ended with status`, the number, and `and that ends every command in the workload`.

The next `exec` says `its main process has ended with status` and the number, and `list` shows the workload as `exited`.

## Handling

### What afakt does

After status 137, afakt checks for the main process's exit record for up to one second. Tests exercise late, missing, and unreadable records. On macOS, the supervisor test checks the message and status with a real guest.

The supervisor records the exit status, then asks the guest to save its disks and stops the virtual machine. New commands fail as soon as they read the exit record. The disks and record stay until someone runs `delete`. afakt can't start the main process again.

### What to do

**Before:** start the workload without a main command if you want to run more than one. Each of them then goes through `exec`. To get files out of a `run`, let its command wait at the end, such as with `sleep 600`. Copy them out in that time.

**After:** don't run `delete` yet, because you can't undo it, and the files go too. `afakt workload view --local ID` shows the folder. The files from `/workspace` are in its file `work`, a Linux disk image that macOS can't open by itself. At the end, the guest saves that disk before the virtual machine stops. The save [can fail or take too long](last-save-fails.md), and then the newest files can be missing or incomplete. In that case, the supervisor's log, whose path `view` shows too, has a line that starts with `save:`.

**With `run --rm`,** afakt deletes the files when `run` returns, and sometimes earlier. If it hasn't returned yet, such as when [its output is stuck](run-output-blocked.md#what-to-do), copy `work` right away. The virtual machine still runs then, so the newest files can be missing or incomplete.

In every other case, wait about 15 seconds after the end, so that the virtual machine has stopped. If the command came from `run`, count from the moment when `run` returned.

Copy `work` to a Linux computer, and read the copy with `debugfs` from the package `e2fsprogs`:

```sh
mkdir files
debugfs -R 'rdump /workspace files' work
```

Check the files before you run `delete`.

Don't mount the image on a computer that you need. Programs in the workload wrote it, and a crafted file system [can attack the kernel that mounts it](../architecture/workloads/vm-hardening.md#virtual-machine). `debugfs` doesn't mount anything, and works without root. If you have to mount it, use a virtual machine that you can throw away.

### Not built yet

The plan is that a command that has ended [doesn't run again](../architecture/workloads/instances.md#one-off-workloads). People can read the files from a workload on a [snapshot](../architecture/workloads/snapshots.md#reading-files-from-outside) of it. The plan also has a [folder for output](../architecture/workloads/input-output.md#output), which the server keeps after the end.
