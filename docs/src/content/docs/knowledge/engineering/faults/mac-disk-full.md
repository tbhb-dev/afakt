---
type: Fault
title: The Mac's disk fills up
description: Workload disks grow as they fill, and the Mac runs out of space while workloads are running.
x-afakt-id: 01maff46v6f80v7nf6fh6dtjx7
x-afakt-fault-status: draft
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
  - test: "internal/bootstrap/localworkload/space_test.go#TestCheckSpace"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestPullImageFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/main_darwin_test.go#TestKeepExit"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/provider_test.go#TestFailedFirstWrite"
    shows: stand-in
  - test: "internal/bootstrap/watchdog/watchdog_test.go#TestUnwritableFolder"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [schedule-change-cut-short.md]
x-afakt-code:
  - file: internal/bootstrap/localworkload/space.go
    names: [checkSpace]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [pullFailure]
  - file: internal/adapter/outbound/vmprovider/disks.go
    names: [createDisk]
  - file: internal/domain/workload/disks.go
    names: [scratchSize, workspaceSize, MaxDiskSize]
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [clone]
  - file: internal/adapter/outbound/vmprovider/main_darwin.go
    names: [keepExit, recordExit]
  - file: internal/bootstrap/watchdog/watchdog.go
    names: [check]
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
- **`afaktup`** can't install an update. The old version keeps working. Its rules for unattended updates, which no command starts yet, save a record before their work, and download nothing if they can't.
- **[`afakt server start --try`](../../../manual/reference/commands/afakt/afakt-server-start.1.md#try-another-version)** fails if two copies of the database don't fit. It deletes what it copied, and changes neither the database nor an earlier copy.
- **The pull of afakt's private image** fails with `image-pull-failed: the disk is full`. No command uses it yet.
- **The local agent run store** reports a failed transcript write with the system error. A failed append may have saved part of the input. After freeing space, a caller can read the saved byte count to resume copying. This comes from reading the code. No command uses the store yet.

## Cause

Disks of old and running workloads, saved images, which take up to 50 GB, or anything else that fills the Mac. Each workload with an LLM profile also leaves a [log of its connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) of at most 10 MiB. The logs of deleted workloads take up to 1 GB together. A workload that ended keeps its disks until someone deletes it, unless `run --rm` removed them. The probability is a guess, because nobody has counted. On Linux, the server and `afaktup` ran at `00763aa28` on a small file system in memory until it ran out of space, and so did the watchdog at `857270600`. For `afaktup install`, a limit on the size of a file stood for the full disk. A person has to start the watchdog.

## Prevention

`create` and `run` don't start a workload when the disk for workloads has less than 10 GiB free. They also keep the saved images under 50 GB. With an LLM profile, they remove the oldest logs of connections of deleted workloads above 1 GB. A log that they can't remove stays. If they can't tell whether a workload still exists, all logs stay. In either case they warn with `connection logs not cleaned` and the reason, and start the workload anyway. Running workloads, and anything else on the Mac, can still fill the rest.

## Detection

`create` and `run` read the free space before they download anything. Below 10 GiB, their error is `mac-disk-full`. It says how much is free, and then `Free some space first. To see your workloads, run afakt workload list --local`. afakt counts only the space that's free right now, so Finder can show more. afakt doesn't watch the space while a workload runs. macOS warns when it runs low. If a workload's main process ends while the disk is full, the supervisor logs `exit status not recorded yet` with the reason, once. Until the supervisor saves the status, `list` and `view` still show the workload as `running`. That doesn't apply to `run --rm`, which removes the workload. A missing permission on the workload's folder looks the same, except for the reason, and stood for the full disk in the test.

The [watchdog](../architecture/fdir/watchdog.md) logs `record-not-saved` when a full disk keeps it from saving its record, as `"event":"record-not-saved"` in its log. The check then fails with `write the record: replace` and the reason. On a full disk, that's `no space left on device`. With another reason, such as a missing permission, the disk isn't the cause. When that entry repeats with the same `process.pid`, and `afakt.server.state` is `silent` or `hangs`, the [server hangs](server-hangs.md). If the log is a file on the same full disk, those entries are missing too. A server can't write its stack dump then either, and logs `stack-dump-failed`, as `"event":"stack-dump-failed"` in its log. Nobody has tried writing the dump on a full disk.

## Handling

### What afakt does

`create` and `run` refuse to start another workload until the disk has 10 GiB free again, and running workloads go on. If afakt can't read the free space, it refuses too, with the reason and without the name of this fault.

The supervisor saves the exit status of a main process in a new file, and then renames it into place in one step, so nobody reads half a status. If that fails, it tries again every second. It stops once that works or the virtual machine has ended. In the second case, `list` and `view` show the workload as `lost` and its exit status as `unknown`. `run` gets the status from the guest and not from the file, so it can still return it. A `create` or `run` that can't write the first files of a new workload fails with the reason and removes the workload's folder. The log of a workload's connections loses the lines that it can't write, and the connections go on. If the supervisor can't make that file, the workload doesn't start. Both come from reading the code. afakt never frees space on a full disk itself.

`afaktup` deletes what it unpacked and fails with `no space left on device`. It doesn't check the free space first. Moving a link to a version that's already there still worked.

### What to do

If the server hangs, restart it by hand. The watchdog can't restart it while it can't save its record.

Free some space, or delete workloads that you don't need. `afakt workload list --local` shows them, and the ones that are `lost` still take space. Once there's space, a workload whose main process has ended changes from `running` to `exited` within about a second. To keep its exit status, free the space before you delete the workload or restart the Mac. Without any workloads left, you can also delete the saved images in `~/Library/Caches/dev.afakt/`. The next `create` downloads what it needs.

### Not built yet

The plan has an alarm for low space on a worker's computer, before the disk is full. The plan has `prune` for local workloads, which removes old ones.
