---
type: Fault
title: A workload fails to start
description: The virtual machine hangs, stops or takes too long while it's starting.
x-afakt-id: 01maff46vaefkrqhdjcg8nbaxt
x-afakt-fault-status: draft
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
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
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
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The guest has 60 seconds to sign in to its supervisor, and then 20 seconds for its clock and its container. `create` and `run` wait 90 seconds for the supervisor after the fetch. A guest that ends or needs longer than that doesn't become a workload.

## Effect

The workload doesn't start. Severity is 2 because the workload needs to start again. With `create -- COMMAND`, the command may have started already.

## Cause

A busy Mac, an image that lacks a program, [a damaged image disk](image-disk-damaged.md), a guest that hangs while starting, or a guest whose kernel panics. Probability is a guess, because nobody has measured a busy Mac. Stand-in tests exercise the time limit of the sign-in, and a test supplies a failed launch to `run` and checks the returned status.

At `f1d15148e`, the first process of the guest ended at each boot. Each panic restarted the guest in the same virtual machine until `run` failed after 61 seconds. `images/vm-base/supervisor-test.sh` repeats it with the pinned image. With the Linux 7.3.11 image, an oops triggers the `panic=1` path. A crash printed its trace and ended the boot in the Mac trial for tbhb-dev/afakt#1165. The cause of the first fault is still unknown.

If disk lookup or formatting fails during first boot, the kernel panics before the guest signs in.

A failed module lock check or module pack failure stops `/init`. `images/vm-base/modules_test.sh` exercises bad checksums and pack selections, and uses a stand-in to simulate a failed insertion.

A guest can also be late with its clock. At startup, each `syncClock` call asks for 5 seconds and the host waits up to 6 seconds, within the shared 20-second boot budget. If a call runs out of time, the supervisor sends the newer time again until the budget ends.

## Prevention

A launch that fails, such as during the fetch, frees the lock on the workload's folder at once. The next launch then starts its own supervisor, even if that one is late.

## Detection

`create` fails and `run` returns 125. The error of both has the supervisor's reason, after `the workload ended`, and then the path of the supervisor's log:

| Reason | What happened |
| --- | --- |
| `container did not start`, and the guest's own reason | The guest refused the container, or took too long |
| `the guest's clock isn't set` | The guest signed in, and then failed, took too long, or lost its connection. If the boot budget ran out on a late clock, the error adds `the computer may be busy` |
| `no sign-in from the guest within a minute` | The guest hangs while it starts, or its VM image doesn't belong to this afakt. A kernel that panics at each boot looks the same. The error says that the kernel may have crashed, and has the reason of the last attempt |
| `the guest and its supervisor refused each other's certificates` | The guest's certificates are from another boot, or its program doesn't belong to this afakt. A wrong clock [isn't the reason](guest-clock-wrong.md) |
| `the VM ended before its guest signed in` | The guest switched the virtual machine off |
| `the VM failed: the guest's kernel may have crashed` | macOS reported an error, as it does when something kills the virtual machine's process, or when the guest's kernel [panics after the sign-in](guest-connection-breaks.md) |
| Another text | The supervisor couldn't start the virtual machine. It may lack the right to do so |

If something kills the supervisor, nobody can write a reason. The error then says `stopped while booting` and suggests two possible causes: the image, or the workspace disk.

The guest console reports a bad pack selection as `invalid module pack:` followed by the name.

## Handling

### What afakt does

It stops the virtual machine and deletes its folder. The supervisor's log goes to `ID.failed.log` in the folder for logs, and afakt keeps the last 5 of these. If files of the folder stay, the error says which command deletes them. On Linux, a failed hypervisor writes `the hypervisor failed`, its status, and the last 2 KiB of the console as a quoted attribute before cleanup. A stand-in emits a console line and exits with a failure status to exercise this. If the guest hangs, the log may omit the cause. After a Ctrl-C, afakt deletes the log too.

A worker tries up to three times. If the supervisor ends by itself during the first try, afakt refuses the other two, because the first one marked the folder as someone's work. A test with a stand-in reproduced that.

Every 100 milliseconds, the guest tries to sign in again. A lost or late attempt doesn't stop the next one, but the first refused certificate or broken rule ends the start.

What if someone stops a workload while it boots? Once the guest has signed in, the boot gets 2 seconds to finish, so that the guest can save its disks. Without a save, the caller hears that the stop is unsaved, and the disks stay.

### What to do

If the error has the guest's reason, fix that first, such as a program that the image lacks. Otherwise read the log at the path in the error, and run the command again if that doesn't explain the failure. If it keeps failing, close other programs first.

### Not built yet

Recording the guest console on macOS and retrying a worker launch are still open.
