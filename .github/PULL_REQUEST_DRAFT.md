---
base: main
---

# fix(workload): stop a stuck guest without waiting on it

## Why

A destroy during boot waited for boot to finish, a supervisor that never answered ran for four more seconds, and the worker couldn't end a managed one at all.

Issue: tbhb-dev/afakt#475

## Behavior change

The supervisor now serves destroy and shutdown at any boot step, and forced stops don't wait on the guest. The worker ends a supervisor that doesn't accept a stop within one second: `SIGTERM`, then `SIGKILL` for it and its boot children. It first checks the boot record's key, process identifier (ID), start time and, for managed guests, owner.

A shutdown the guest doesn't confirm returns `workload.ErrUnsaved` and keeps managed disks.

## Decisions

- Chose a `fence` file over signalling any unanswered managed supervisor, so a superseded worker never kills one.
- Kept the guest's one-second sync limit, because raising it needs a new guest image.

## Deviations from the task

Graceful shutdown takes the place of pause, which the supervisor doesn't have yet. Both review points were already on `main`: `TestAcceptGuest`, `TestAcceptGuestTimeout` and the package docs.

The diff exceeds 380 lines.

## Needs human judgment

The kernel here has no SysRq and ignores `SIGSTOP` sent to the first process. The tests freeze the agent's cgroup and panic the kernel by exhausting memory.

## Risk

Forced stops lose whatever the guest hadn't written to disk. As after a crash, `Running` fails and relaunch fails until someone removes a kept managed directory. Stop running workloads before upgrading. CI skips the VM tests.

## Verification

`TestSilentSupervisor`, `TestUnsavedShutdown` and `TestFallbackChecksTheBootRecord` cover the fallback without a VM.

On a local Apple silicon Mac at `64d4e923`:

```sh
AFAKT_STUCK_RUNS=20 AFAKT_VZ_TEST=<assets> go test -mod=vendor -count=1 -v -run 'TestStuckGuest|TestStopDuringBoot' -timeout 40m ./internal/bootstrap/worker
```

```text
stuck agent, destroy: 20/20 gone, slowest 81ms
stuck agent, shutdown: 20/20 gone, slowest 1.105s
stuck kernel, destroy: 20/20 gone, slowest 67ms
stuck kernel, shutdown: 20/20 gone, slowest 1.081s
stuck supervisor, destroy: 20/20 gone, slowest 1.6s
stuck supervisor, shutdown: 20/20 gone, slowest 1.597s
stop at "spawned": gone in 61ms
stop at "control socket open": gone in 50ms
stop at "disks cloned": gone in 61ms
stop at "VM started": gone in 32ms
stop at "clock synced": gone in 1.086s
stop at "image ensured": gone in 432ms
stop at "managed, spawned": gone in 50ms
stop at "managed, fetching images": gone in 29ms
stop at "managed, fetching images longer": gone in 30ms
stop at "managed, VM started": gone in 46ms
stop at "supervisor stuck, VM started": gone in 1.586s
stop at "supervisor stuck, managed, fetching images": gone in 1.534s
--- PASS: TestStuckGuest (715.76s)
--- PASS: TestStopDuringBoot (17.95s)
```

🤖 Generated with [Claude Code](https://claude.com/claude-code)
