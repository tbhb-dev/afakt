---
base: main
draft: false
---

# feat(workload): prepare unmanaged local workload lifecycle

## Why

Developers need to manage workloads and run guest commands on macOS without starting afakt services ([tbhb-dev/afakt#454](https://github.com/tbhb-dev/afakt/issues/454)). This is the first slice replacing tbhb-dev/afakt#463, whose history contains unsigned launcher commit `360e07a1`.

## Behavior change

The macOS provider opens a private append-only `supervisor.log` for unmanaged workloads and refuses symbolic links. It can discover running unmanaged supervisors while skipping those owned by a worker. The local workload bootstrap supports creation, guest command execution and deletion, and returns a specific error for unknown workload IDs. Other platforms report that local workloads require macOS.

## Deviations from the task

The full rebuild exceeded the pull request limit of 400 code lines. This slice contains the provider and bootstrap changes and their tests. The remaining slice connects the bootstrap to the command-line tool and exposes the create, exec, and delete commands. It also adds command and linked binary tests and repeats the real VM lifecycle test through those commands.

## Verification

Provider tests cover supervisor log append, permissions, symlink refusal and worker-owned workload filtering. Local workload tests cover ID matching, unknown IDs, missing assets, and unsupported platforms.

Issue: tbhb-dev/afakt#454
