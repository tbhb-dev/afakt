---
type: RFC
title: Workload storage
description: Gives the guest a disk of its own, and lets people set the size of a workload's other disks.
x-afakt-id: 01mag0bt6bfsx8qdztk177x83z
x-afakt-label: RFC-0001
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-22T23:11:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-22T23:11:00Z"
tags: [workloads, storage]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload storage

## Summary

1. **The guest gets a small disk of its own, the system disk.** Containers can't write to it. The scratch disk then belongs to the containers alone.
2. **People can set the sizes** of the workspace, home, and scratch disks in one place, `resources.disks`. The system disk always has the same size.

## Problem

Today, containers and the guest write to the same disk:

| Who writes | What | Disk |
| --- | --- | --- |
| Commands | `/workspace` | Work |
| Commands | `/tmp`, `/var/tmp`, and the rest of the container's root | Scratch |
| The guest | Its own `/tmp`, `/run`, and system changes | Scratch |
| containerd | Images, snapshots, and its records | Scratch |
| The guest, for commands | Everything that each command prints (tbhb-dev/afakt#629) | Scratch |

**A full scratch disk ends the workload** (tbhb-dev/afakt#646). After a command filled `/tmp`, the next `exec` failed, because `runc` couldn't write to the guest's `/tmp`. Later ones hung, so nobody could delete the file.

**People can size only two disks.** `--disk` and `resources.disks` set the workspace disk, 32 GiB by default, and the scratch disk, 64 GiB by default. A local workload keeps its home folder on the scratch disk.

**ext4's reserve doesn't help.** ext4 keeps some blocks for root. A test on a local workload on macOS wrote 40 MiB more than `df` showed as available, as user 1000:

| Folder | Mounted as | Result |
| --- | --- | --- |
| `/workspace` | ext4 | The write stopped at the limit |
| `/tmp` | Part of the container's overlay | The whole file fit, out of root's reserve |

Probably, an overlay writes to its upper folder with the rights of root, who mounted it. Root can also exceed ext4's quota limits, so project quotas may fail in the same way. Nobody has tested quotas, and the guest's kernel doesn't have them.

## Proposal

**Nothing that a container can write shares a disk with what the guest needs** to run the next command. Moving only `/tmp` and `/var/tmp` isn't enough. A writable root, Docker's images, and command output can fill the same disk.

| Disk | What's on it | Size | Kept for the next instance |
| --- | --- | --- | --- |
| **System** (new) | The guest's `/tmp`, `/run`, and system changes, the records of containerd, and command output | Fixed, 2 GiB | No. It belongs to the guest |
| Scratch | Container roots, `/tmp`, `/var/tmp`, scratch volumes, Docker's data, and unpacked images | Configurable | Yes |
| Workspace | `/workspace` | Configurable | Yes |
| Home | The home folder | Configurable | Yes |
| Input (optional) | `/mnt/workload/input` | As large as the inputs need | No. It belongs to the instance |
| Output (optional) | `/mnt/workload/output` | `output.maxSizeBytes` | Yes |

A disk that's kept belongs to the workload. The [stages of an idle conversation](../../engineering/architecture/workloads/instances.md#idle-conversations) say how long a worker keeps it, and [stored copies](../../engineering/architecture/workloads/storage.md#stored-copies) how the server keeps it.

- **Command output needs two limits:** one for each command, and one for the total. Containers produce it, and the guest stores it on the system disk (tbhb-dev/afakt#629).
- **[Input](../../engineering/architecture/workloads/input-output.md#input) has a disk of its own.** Each instance gets it anew, and a full scratch disk can't block that.
- **`/tmp` and `/var/tmp` become folders of their own on scratch.** They're then plain ext4 mounts and not part of an overlay. The reserve works there.

**When a disk is full:**

| Disk | Effect |
| --- | --- |
| Scratch, workspace, or home | The write fails with `ENOSPC`. The next command runs and can delete files |
| System | Only afakt can fill it, so that's a defect |

### Sizes

```json
{
  "resources": {
    "vcpus": 4,
    "memory": "8GiB",
    "disks": {"workspace": "64GiB", "scratch": "128GiB", "home": "16GiB"}
  }
}
```

- **On the command line:** `afakt workload create --disk workspace=64GiB --disk scratch=128GiB`.
- **The flag comes first.** Without one, afakt uses the spec, then the configuration, and then its own default.
- **The worker's configuration has an upper limit** for each disk. A larger request fails, and the message gives the limit.
- **`create` fixes the sizes.** This page leaves out growing a disk later, because nobody has tried it on all three hypervisors.
- **Sizes are powers of two, from 2 GiB.** Another value rounds up, and `workload view` shows the result. Each blank disk is a copy of a formatted template, and every size needs a template.

| Disk | First default | Reason |
| --- | --- | --- |
| Workspace | 32 GiB | A guess, until somebody measures |
| Home | 16 GiB | A guess, until somebody measures |
| Scratch | 64 GiB | In a test, an unfinished build of afakt had used 16.8 GiB |

### Space on the host

The host stores only the parts of a disk that have data, so four large disks take up almost no space until something fills them. That has two effects:

- **The limits can add up to more than the host has.** `create` refuses when the host has less than 10 GiB free, and a worker takes no new workloads below that. Both look at the real free space, not at the sum of the limits. What a guest sees when the host's own disk is full is untested.
- **Deleting a file doesn't free space on a Mac.** A workload's folder went from 107 MB to 1,789 MB when a file filled `/workspace`. After deleting the file, the folder had the same size. Deleting the workload frees everything. Firecracker can pass a guest's discards on to the file. Whether the macOS hypervisor can is unknown.

### Warm virtual machines

A warm virtual machine boots before anyone asks for a size.

- **The system disk is there at boot.** The others arrive when someone claims the machine, so the pool doesn't need a class for each size.
- **That's a fourth disk to attach.** On Hyper-V, it takes a fourth reserved slot. On macOS, attaching a disk to a running machine took 1.33 seconds, so there it could boot with every disk attached.
- **To check:** containerd already runs in a warm machine. Its snapshot folder has to move to scratch before the first container starts.

### The order of work

1. The system disk, for local workloads. It fixes tbhb-dev/afakt#646.
2. Limits on command output, tbhb-dev/afakt#629.
3. Disk templates. Today the guest reads the whole scratch disk at boot to check that it's empty. For 2 GiB, that took about 12 seconds on Firecracker, and the time grows with the size.
4. `--disk` and `resources.disks` for workspace and scratch. Local workloads have no home disk yet. The size test in tbhb-dev/afakt#637 changes with this step.

**Before building, test these:**

- Fill scratch as user 1000, as root, through a writable root, and through Docker. `exec` still works each time.
- Fill the host's disk under a running guest, on each hypervisor.
- Time a boot with disks of 2, 16, and 64 GiB. Try both blank disks and templates.

## Alternatives

| Option | For | Against |
| --- | --- | --- |
| A disk for `/tmp` and `/var/tmp` only | Small change | A writable root, Docker, or command output still fills the guest's disk |
| The guest's own files in memory | No extra disk | Uses the workload's memory. Command output and the records of containerd need a tight limit |
| One disk with quotas | No extra disk | Quotas may not hold through an overlay |
| `/tmp` in memory | Fast | A large build can use up the memory. An earlier decision put `/tmp` on scratch |

## Decisions

| Date | Who | Decision |
| --- | --- | --- |
| 2026-12-21 | The operator | A container's `/tmp` is on the scratch disk, not in memory |
| 2026-12-22 | The operator | `/tmp` and `/var/tmp` don't share a disk with the guest, and people can set disk sizes |
| 2026-12-25 | The operator | The guest gets a disk of its own |
| 2026-12-25 | The operator | All sizes go in `resources.disks`, with `--disk NAME=SIZE` |
| 2026-12-25 | The operator | Sizes round up to powers of two |
| 2026-12-25 | The operator | The first defaults are 32 GiB for the workspace, 16 GiB for home, and 64 GiB for scratch |
| 2026-12-25 | The operator | `create` refuses when the host has less than 10 GiB free. The number is a guess |
