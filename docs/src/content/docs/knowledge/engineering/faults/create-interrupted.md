---
type: Fault
title: Something ends a create partway
description: The command ends before it can clean up, and leaves a folder and a partial download behind.
x-afakt-id: 01maff46vce7dbebck1enc7bkt
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/lost_test.go#TestRunDiscardsAbandoned"
    shows: stand-in
  - test: "internal/adapter/outbound/imagedisk/image_test.go#TestOpenRemovesOnlyStalePartialFolders"
    shows: stand-in
  - test: "cmd/afakt-next/process_test.go#TestInterruptedCreate"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [spawn]
  - file: internal/adapter/outbound/vmprovider/lost.go
    names: [discardAbandoned]
  - file: internal/adapter/outbound/imagedisk/publish.go
    names: [Open, Publish]
  - file: internal/app/workload/start.go
    names: [Create, Run]
  - file: internal/app/workload/repository.go
    names: [createWithRepository]
  - file: internal/modules/workloads/internal/cli/afakt/workload/run/run.go
    names: [Run]
---

# Something ends a create partway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 1 | 4 | 4 | Reproduced | Stand in |

A closed terminal, `kill -9`, a crash, or a power loss ends a `create` before it can clean up. Except for the closed terminal, they do this to a `run` too, while it fetches the images. Both commands clean up after Ctrl-C, and after a failure before the supervisor starts, such as [on a full disk](mac-disk-full.md).

## Effect

The workload's folder stays on the disk until someone deletes it, or, after `run --rm`, until the next `run` or agent launch on this computer. A partial download stays in the cache. The next `create` or `run` continues it or deletes it. A `create --repo` that's killed while it bundles the repository can leave an `afakt-bundle-*` folder in the temporary folder.

If `create` ends while the virtual machine boots, the workload starts anyway. If it's killed while it copies a repository, the workload keeps running, and its repository has no commit. Severity is 1, because these are only leftovers.

## Cause

- **The terminal closes.** That ends a `create` without `--repo` at once. `run` and `create --repo` clean up first.
- **`kill -9`, a crash, or a power loss,** during `create` or during the fetch of `run`. After the supervisor starts, its lifetime pipe handles [a disconnected run](run-client-disconnects.md).

People close terminals all the time, so probability is 4. A test reproduces the folder that a dead `run` leaves, with a stand-in. The rest comes from reading the code.

The client needs the reply. At `34d3ee340`, a stand-in server closed the connection before replying, so `afakt-next` exited with status 125 and couldn't send a stop.

## Prevention

None.

## Detection

`create` ended before it printed the workload's ID, or `run` ended before it started the main process, but `list` shows the workload as `running` or `lost`. If `create` ended before it wrote the workload's record, `list` warns about the folder instead, with `local workload folder not listed`. For `create --repo` killed during the copy, the workload is `running` and `git log` in `/workspace` has no commit. afakt doesn't report partial downloads or leftover temporary folders. This comes from reading the code.

With `afakt-next`, a lost create reply can give the error code `unknown-result`. The server might have created the workload. After a second Ctrl-C or `SIGTERM` while `run` waits for that reply, or a first one when the reply never comes, the message is:

```text
the server may have created the workload; check afakt-next workload list
```

## Handling

### What afakt does

afakt can't clean up before a supervisor starts. The next `run` or agent launch removes the folder that a `run --rm` left, if that run had already written the workload's record. The folder of a `create`, or of a `run` without `--rm`, stays.

A crash can leave a `.partial` folder. A test leaves one beside the image disks and checks that the cache keeps it while a build holds the lock and clears it on the next open after the build ends.

`afakt-next workload run` returns without sending a stop if the create call fails before the client has the workload ID. If the server did create the workload, it [stops it 30 seconds later](run-client-disconnects.md) and keeps its files.

### What to do

Run `afakt workload list --local`, and find the workload by its image and age. Make sure that nobody else uses it, because `delete` stops a running workload and removes its files, and you can't undo that. If you need files from it, [copy them first](main-process-ends-first.md#what-to-do). Then run `afakt workload delete --local ID`.

If the warning gives the reason `it has no boot record`, look for a file named `work` in the folder. Without one, the virtual machine never started, and you can remove the folder by hand. With one, or for any other reason, the folder can hold someone's work. See [afakt can't read a workload's boot record](workload-record-damaged.md).

For `afakt-next`, check `afakt-next workload list` before repeating the run. To end the command, use `afakt-next workload stop ID` with the same socket.

### Not built yet

Nobody has decided how afakt should clean up after an interrupted `create`. The plan has `prune`, but only for workloads whose main process has ended.
