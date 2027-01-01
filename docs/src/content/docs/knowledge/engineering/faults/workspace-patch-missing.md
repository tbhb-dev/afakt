---
type: Fault
title: The guest can't send the patch of a workspace
description: A patch from the guest that's too large or too late, breaks off, or can't be made.
x-afakt-id: 01mb1fk8dmfxc802ayj9xgs3ty
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:56:22Z"
x-afakt-fault-step: patch
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/guestconn/diff_test.go#TestDiffWhole"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/diff_test.go#TestDiffTimeLimit"
    shows: stand-in
  - test: "internal/adapter/inbound/guestconn/diff_test.go#TestDiffMaxPatch"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/diff_linux_test.go#TestDiffRefused"
    shows: stand-in
  - test: "internal/guest/hostconn/hosttest/diff_linux_test.go#TestDiffEnds"
    shows: stand-in
  - test: "internal/guest/patch/patch_linux_test.go#TestObjectsElsewhere"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/guestconn/transfer.go
    names: [diff, finish, take]
  - file: internal/guest/agent/diff_linux.go
    names: [workspaceDiff]
  - file: internal/guest/patch/patch_linux.go
    names: [Write, regular]
---

# The guest can't send the patch of a workspace

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

With `workspaceDiff`, the host gets one patch from a commit to the files of an ended workload. The supervisor makes the call at the end of an instance that started from a commit.

## Effect

The caller doesn't get the change. The files stay on the workload's disk until somebody deletes the workload, which is the only way that's built. The plan also [deletes the disks of a finished workload](../architecture/workloads/storage.md#deletion-by-age) when its retention time is over, seven days after its end by default. Severity is 4, because the work goes with that disk.

## Cause

- A patch over 8 MiB, such as after a build whose output Git doesn't ignore.
- A guest that needs more than a minute, or hangs. A pipe with the name `.gitignore` holds Git up that long.
- A broken connection to the guest.
- An agent that deleted `.git`, or put a link into it. The guest then can't read the commit of `HEAD`, or the start commit is missing from the workspace's own objects.
- A `HEAD` whose commit the guest can't read, as with `reftable` or a broken ref.
- A pipe, a socket, a device, or a repository without a commit in place of a tracked file, or a link with the name `.gitmodules`. Git refuses to add these.
- A full scratch disk, where the guest can't make its temporary Git folder.
- A main process that may still run, because nobody knows how it ended.

At commit `8ae5b2030`, tests reproduced all but the full disk, a socket, and a device. A trial in a real virtual machine, with the guest's own Git as root, also reproduced a patch over 8 MiB, the pipe, and a link in each place. The full disk comes from reading the code. The probability is a guess.

## Prevention

None.

## Detection

The supervisor's log says `no patch of the workspace:` with the error, and a record in the instance's folder says `PatchTooLarge` or `PatchMissing`. The worker and the server don't read the record yet. The guest's error has one of the reasons in the [VM control API](../architecture/workloads/vm-control-api.md#workspacediff), and Git's own text.

## Handling

### What afakt does

The call fails, and the supervisor drops what arrived. Meanwhile, the guest deletes its temporary folder. It never changes the workspace, so another call can succeed once the cause is gone.

### What to do

The caller doesn't learn of it yet. To get files from a workload that still runs, [take the work out](../../../manual/guides/workloads/take-work-out.md) by hand.

### Not built yet

The plan has a launch whose harness succeeded fail with `patch-too-large` or `patch-missing`, as in [the patch in the first part](../architecture/workspaces/contents.md#the-patch-in-the-first-part).
