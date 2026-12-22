---
base: main
---

# feat(workflow): create independent workloads durably

## Why

Creating a workload needs a durable operation that can resume after a worker restart (tbhb-dev/afakt#510). This replaces tbhb-dev/afakt#518, whose branch ends in an unsigned commit.

## Behavior change

A `workload/<id>` workflow on the embedded worker records the workload as `provisioning` and boots the guest. On success the row becomes `idle` under its lease generation. Duplicate starts fail. The server leaves agent launches as they were, on their existing store, and only workloads created this way use the new table.

For a failed or cancelled create, the worker destroys the guest before recording `lost`. Boot gets three attempts within ten minutes. Until the provider confirms destruction, the row reads `releasing` and the workflow keeps retrying. If the store keeps refusing the insert, the create fails before any guest can start.

If the worker stops after boot, the retry reuses the running guest. `VMProvider` also gets a `Discard` method that boots nothing.

## Decisions

Chose to retry the destroy without an attempt limit over recording `lost` at a limit, because `lost` is final and nothing would then look for a guest that may still run.

## Deviations from the task

None.

## Needs human judgment

A transient failure of the `idle` update uses one of the three boot attempts. If all three fail, the worker destroys a working guest and records `lost`.

On macOS, launch fetches images inside the three-minute activity timeout, and nobody has measured whether a cold fetch fits.

## Risk

The macOS code, including `Discard`, is untested here. On macOS, a dead supervisor for one of these workloads stops the next server start, as one for an agent workload already does.

## Verification

Against SQLite and a fake VM provider, the server tests cover these outcomes:

- success and a second start
- failed health check and failed launch
- unsupported launch and cancellation
- refused row and unconfirmed destroy
- retry that adopts the first guest

```sh
bazelisk test //internal/bootstrap/server:server_test
```

The replay test reads two recorded histories from `testdata`, one successful create, and one failed. Temporarily removing the destroy step made it fail, as did adding a timer before the boot.

The adoption test abandons an attempt after the boot. It doesn't restart a worker process.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Issue: tbhb-dev/afakt#510
