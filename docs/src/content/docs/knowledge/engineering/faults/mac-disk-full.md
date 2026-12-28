---
type: Fault
title: The Mac's disk fills up
description: Workload disks grow as they fill, and the Mac runs out of space while workloads are running.
x-afakt-id: 01maff46v6f80v7nf6fh6dtjx7
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/workload/space_internal_test.go#TestCheckSpace"
    shows: stand-in
  - test: "internal/app/workload/start_internal_test.go#TestNothingStarted"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/private_test.go#TestPrivateFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_test.go#TestKeepExit"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedFirstWrite"
    shows: stand-in
  - test: "internal/adapter/outbound/watchdogrecord/watchdogrecord_test.go#TestUnwritableFolder"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [schedule-change-cut-short.md]
x-afakt-code:
  - file: internal/app/workload/space.go
    names: [checkSpace]
  - file: internal/adapter/outbound/vmimage/private.go
    names: [failure]
  - file: internal/adapter/outbound/vmprovider/local/boot.go
    names: [storage]
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [createDisk]
  - file: internal/domain/workload/disks.go
    names: [scratchSize, workspaceSize, MaxDiskSize]
  - file: internal/adapter/outbound/vmprovider/serve.go
    names: [clone]
  - file: internal/adapter/outbound/vmprovider/main.go
    names: [keepExit, recordExit]
  - file: internal/app/watchdog/watchdog.go
    names: [Run]
  - file: internal/adapter/outbound/watchdogrecord/watchdogrecord.go
    names: [Save]
  - file: internal/adapter/outbound/stackdump/stackdump.go
    names: [Open, Write]
  - file: internal/adapter/outbound/installation/add.go
    names: [Add]
  - file: internal/adapter/outbound/agentstore/store.go
    names: [AppendTranscript]
---

# The Mac's disk fills up

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

By default, each workload has a 64 GiB scratch disk and a 32 GiB workspace disk. The person starting a workload can set each size up to 1 TiB. They take space on the Mac only as they fill, so the Mac can run out while workloads are running.

## Effect

Writes inside the guest fail, and that may damage its file system. Severity is 4 because people can lose work. Nobody has tested what the guest does. The run-specific cause comes from reading the code.

Other parts of afakt meet a full disk too:

- **The server** goes on, and `/readyz` still answers 200. If the disk fills up during its first start, that start fails. The next one [should work](migration-interrupted.md) after someone frees some space. If it can't write its audit log, a model request that has to load a secret gets `audit-unavailable`, and the agent's program tries again. That part comes from reading the code.
- **`afaktup`** can't install an update. The old version keeps working. `afaktup update` saves a record before it downloads a release, and doesn't download one if it can't.
- **The pull of afakt's private image** fails. `create` and `run` show `image-pull-failed`, and the server's log has `image-pull-failed: the disk is full`. The server answers `audit-unavailable` if it can't write its audit log either.
- **The local agent run store** reports a failed transcript write with the system error. A failed append may have saved part of the input. After freeing space, a caller can read the saved byte count to resume copying. This comes from reading the code. No command uses the store yet.

## Cause

Disks of old and running workloads, saved images, which take up to 50 GB, or anything else that fills the Mac. Each workload with an LLM profile also leaves a [log of its connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) of at most 10 MiB. The logs of deleted workloads take up to 1 GB together. A workload that ended keeps its disks until someone deletes it, unless `run --rm` removed them. The probability is a guess, because nobody has counted. On Linux, the server and `afaktup` ran at `00763aa28` on a small file system in memory until it ran out of space, and so did the watchdog at `857270600`. For `afaktup install`, a limit on the size of a file stood for the full disk. A person has to start the watchdog.

## Prevention

`create` and `run` don't start a workload when the disk for workloads has less than 10 GiB free. They also keep the saved images under 50 GB. With an LLM profile, they remove the oldest logs of connections of deleted workloads above 1 GB. A log that they can't remove stays. If they can't tell whether a workload still exists, all logs stay. In either case they warn with `connection logs not cleaned` and the reason, and start the workload anyway. Running workloads, and anything else on the Mac, can still fill the rest.

## Detection

`create` and `run` read the free space before they download anything. Below 10 GiB, their error is `mac-disk-full`. It says how much is free, and then `Free some space first. To see your workloads, run afakt workload list --local`. afakt counts only the space that's free right now, so Finder can show more. A worker refuses an agent launch in the same way. The launch's result only says `workload-not-started`, and the worker's log has `agent workload didn't start` with this error. If the disk fills while the server downloads afakt's private image, the server's log has `image-pull-failed: the disk is full`. afakt doesn't watch the space while a workload runs. macOS warns when it runs low. If a workload's main process ends while the disk is full, the supervisor logs `exit status not recorded yet` with the reason, once. The log is on the same disk, so the entry can be missing. Until the supervisor saves the status, `list` and `view` still show the workload as `running`. If it ends without having saved it, they show `lost`. That doesn't apply to `run --rm`, which removes the workload. A missing permission on the workload's folder looks the same, except for the reason, and stood for the full disk in the test.

The [watchdog](../architecture/fdir/watchdog.md) logs `record-not-saved` when a full disk keeps it from saving its record, as `"event":"record-not-saved"` in its log. The check then fails with `write the record: replace` and the reason. On a full disk, that's `no space left on device`. With another reason, such as a missing permission, the disk isn't the cause. When that entry repeats with the same `process.pid`, and `afakt.server.state` is `silent` or `hangs`, the [server hangs](server-hangs.md). If the log is a file on the same full disk, those entries are missing too. A server can't write its stack dump then either, and logs `stack-dump-failed`, as `"event":"stack-dump-failed"` in its log. Nobody has tried writing the dump on a full disk.

## Handling

### What afakt does

`create` and `run` refuse to start another workload until the disk has 10 GiB free again, and running workloads go on. If afakt can't read the free space, it refuses too, with the reason and without the name of this fault.

The supervisor writes the main process's exit status to a new file and renames it in one step. A failed write starts shutdown anyway, with retries once a second and a final try as the supervisor stops. Without a saved status, `list` and `view` show `running` until the supervisor has stopped, and then `lost` with an unknown status. The workload keeps its disks, also when the command of a `create` ends at once: the supervisor then ends with the process status 3, which also works on a full disk. The guest sends the exit status to `run` directly, so it can still return it. A `create` or `run` that can't write the first files of a new workload fails with the reason and removes the workload's folder. Connections go on even when their log loses lines it can't write. A workload can't start if the supervisor can't create its connection log. Both come from reading the code. afakt never frees space on a full disk itself.

`afaktup` deletes what it unpacked and fails with `no space left on device`. It doesn't check the free space first. Moving a link to a version that's already there still worked.

### What to do

If the server hangs, [restart it by hand](server-hangs.md#what-to-do), which also ends its jobs. The watchdog can't restart it while it can't save its record.

Free some space outside afakt first. If you're quick, that also keeps the exit status of a main process that ended a moment ago: the supervisor is already stopping, and tries to save it until then. After that, the status is gone, and `list` shows the workload as `lost`.

If that isn't enough, delete workloads that you don't need. `afakt workload list --local` shows them, and the ones that are `lost` still take space.

`afakt workload delete --local ID` stops a workload at once and deletes its files, including `/workspace`. You can't undo that. If you need something from a running workload, [take it out](../../../manual/guides/workloads/take-work-out.md) first. An `exited` or `lost` workload can still have work that nobody saved, and `exec` can't get it out anymore. [Copy its folder](main-process-ends-first.md#what-to-do) to another disk.

The saved images in `~/Library/Caches/dev.afakt/` take space too. Don't delete them on a computer with a worker, because they include the private agents image. A worker can't sign in to download it. Until the image is back, each agent launch fails with `workload-not-started`. On the server's computer, `afakt workload create` with that image downloads it again. On another Mac, [copy it into the folder](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker).

Without a worker, you can delete them after the last workload is gone. The next `create` downloads what it needs.

### Not built yet

The plan has an alarm for low space on a worker's computer, before the disk is full. The plan has `prune` for local workloads, which removes those whose main process has ended.
