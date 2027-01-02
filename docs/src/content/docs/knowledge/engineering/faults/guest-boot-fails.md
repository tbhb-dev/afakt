---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: boot
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/linux/cloudhypervisor/driver_linux_test.go#TestEndOfVM"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestUnasked"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/supervise_test.go#TestStopDuringBoot"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLaunchGivesReason"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/stage_test.go#TestLateSupervisorFindsBootFiles"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartKeepsLog"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedStartsKeepFewLogs"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestSlowStartKeepsLog"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestFailedSignIn"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestFailedContainer"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestRefusedCertificates"
    shows: stand-in
  - test: "internal/adapter/supervisor/guesttest/guest_test.go#TestSlowClock"
    shows: stand-in
  - test: "internal/modules/workloads/internal/osdrivers/macos/vz/boottest/boot_test.go#TestBoot"
    shows: real-guest
  - test: "internal/modules/workloads/internal/osdrivers/macos/vz/boottest/boot_test.go#TestScratchWithData"
    shows: real-guest
  - test: "internal/modules/workloads/internal/adapters/vmprovider/osdrivers/host_windows_test.go#TestStartError"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/adapters/vmprovider/osdrivers/host_windows.go
    names: [startError]
  - file: internal/adapter/supervisor/firstboot.go
    names: [FirstBoot]
  - file: internal/driver/linux/cloudhypervisor/driver_linux.go
    names: [finish, tail]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [Serve, see, sign]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [launchLimit, removeFiles, endReason]
  - file: internal/adapter/outbound/vmprovider/main.go
    names: [unasked]
  - file: internal/adapter/supervisor/guest.go
    names: [signInLimit, containerLimit, clockCallLimit, attempted]
  - file: internal/adapter/outbound/vmprovider/launch.go
    names: [failed, keepLog]
---

# A workload fails to start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real guest, Stand in |

The guest has 60 seconds to sign in to its supervisor, and then 20 seconds for its clock and its container. `create` and `run` wait 90 seconds for the supervisor after the fetch. A guest that ends or needs longer than that doesn't become a workload.

## Effect

The workload doesn't start. Severity is 2 because the workload needs to start again. With `create -- COMMAND`, the command may have started already.

## Cause

A busy Mac, [a damaged image disk](image-disk-damaged.md), a guest that hangs while starting, or a guest whose kernel panics.

Probability is a guess, because nobody has measured a busy Mac. Stand-in tests exercise the time limit of the sign-in, and a test supplies a failed launch to `run` and checks the returned status.

A trial at `f1d15148e` on a Mac put `exec /bin/false` into the guest's init, so that its first process ended at each boot. Each panic restarted the guest in the same virtual machine until `run` failed after 61 seconds. `images/vm-base/supervisor-test.sh` repeats it with the pinned image. With the Linux 7.3.11 image, an oops triggers the `panic=1` path. In a trial on a Mac, a crash printed its trace and ended the boot.

afakt now [prevents](#prevention) one more cause. On an M1 Mac that was short of memory, the guest's kernel also crashed by itself, or the start stalled. macOS had chosen the caching mode for the guest's disks, and reading a disk then damaged the guest's memory.

If disk lookup or formatting fails during first boot, the kernel panics before the guest signs in.

On Windows, the program that starts afakt may run it in a job object that doesn't allow a breakaway. Windows then refuses to start the supervisor outside the job, so afakt starts none.

A failed module lock check or module pack failure stops `/init`. `images/vm-base/modules_test.sh` exercises bad checksums and pack selections, and uses a stand-in to simulate a failed insertion.

A guest can also be late with its clock. At startup, each `syncClock` call asks for 5 seconds and the host waits up to 6 seconds, within the shared 20-second boot budget. If a call runs out of time, the supervisor sends the newer time again until the budget ends.

## Prevention

A launch that fails, such as during the fetch, frees the lock on the workload's folder at once. The next launch then starts its own supervisor, even if that one is late.

On a Mac, afakt attaches each disk with the caching mode `cached`. The trials for that change, `82d8c798e`, ran on a Mac that was short of memory: none of 89 starts failed with the mode, across all rounds. In one round without it, 9 of 12 failed.

## Detection

`create` fails and `run` returns 125. The error of both has the supervisor's reason, after `the workload ended`, and then the path of the supervisor's log:

| Reason | What happened |
| --- | --- |
| `container did not start`, and the guest's own reason | The guest refused the container, or took too long |
| `the guest's clock isn't set` | The guest signed in, and then failed, took too long, or lost its connection. If the boot budget ran out on a late clock, the error adds `the computer may be busy` |
| `no sign-in from the guest within a minute` | The guest hangs while it starts, or its VM image doesn't belong to this afakt. On a Mac, a kernel that panics at each boot looks the same. The error says that the kernel may have crashed, and has the reason of the last attempt |
| `the guest and its supervisor refused each other's certificates` | The guest's certificates are from another boot, or its program doesn't belong to this afakt. A wrong clock [isn't the reason](guest-clock-wrong.md) |
| `the guest's sign-in failed` | The guest broke a rule of the protocol, so its program may not belong to this afakt |
| `the VM ended before its guest signed in` | The guest switched the virtual machine off. On Linux, a kernel that panics looks the same, because a restart ends the virtual machine there |
| `the workload ended: the VM failed: the guest's kernel may have crashed` | macOS reported an error, as it does when something kills the virtual machine's process, or when the guest's kernel [panics after the sign-in](guest-connection-breaks.md). On Linux, the hypervisor failed or something killed it, and the supervisor's log has `the hypervisor failed` |
| `Windows refused to start the supervisor outside this program's job object` | A job object holds afakt and doesn't allow a breakaway. Start afakt from a program outside that job |
| Another text | The supervisor couldn't start the virtual machine. It may lack the right to do so |

`af-next` doesn't have these texts. In a trial on a Mac, a VM image with guest programs from before the [check of the host by its ID](../security/controls/one-connection-per-boot.md) made `run` fail with `workload ended with outcome Failed (reason: BootFailed)`.

There, no virtual machine starts without a certificate of the workload from the server, and the supervisor's log has `get the workload's certificate` and the reason. The server was away, or couldn't sign, for longer than 10 seconds, or it refused the instance.

After 90 seconds without a ready supervisor, the error is `context deadline exceeded: its log is` and the path, without a reason.

Nobody can write a reason if something kills the supervisor. In that case, the error says `stopped while booting`, and names the workspace disk or a tool that the image lacks as possible causes. A missing program isn't the cause, because the workload starts anyway and its command ends with status 127.

A bad pack selection shows up on the guest console as `invalid module pack:` followed by the name. That line isn't in the supervisor's log.

When an agent launch fails this way, the worker's log has the error after `agent workload didn't start`.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder. The supervisor's log goes to `ID.failed.log` in the folder for logs, and afakt keeps the last 5 of these. If files of the folder stay, the error says which command deletes them. On Linux, a failed hypervisor writes `the hypervisor failed`, its status, and the last 2 KiB of the console as a quoted attribute before cleanup. A stand-in emits a console line and exits with a failure status to exercise this. If the guest hangs, the log may omit the cause. After a Ctrl-C, afakt deletes the log too.

A worker tries once. The launch then ends as `failed` with the reason `workload-not-started`.

Every 100 milliseconds, the guest tries to sign in again. A lost or late attempt doesn't stop the next one, but the first refused certificate or broken rule ends the start.

If someone presses Ctrl-C or deletes the workload while it boots, afakt ends the virtual machine at once. It doesn't save the disks, and deletes them with the folder.

### What to do

If the error has the guest's reason, fix that first. Otherwise read the log at the path in the error, and run the command again if that doesn't explain the failure. If it keeps failing, close other programs first.

### Not built yet

Recording the guest console on macOS and retrying a worker launch are still open.
