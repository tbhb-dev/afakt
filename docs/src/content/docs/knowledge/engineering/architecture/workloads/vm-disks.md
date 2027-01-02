---
type: Architecture
title: VM disks
description: The disks of a virtual machine, how afakt makes and attaches them, and their sizes.
x-afakt-id: 01mag7azsefmmazgdbw3vxtktv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T06:34:53Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T06:34:53Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 9}
x-afakt-paths:
  - internal/support/cow/
  - internal/driver/files/
  - internal/modules/workloads/internal/adapters/cow/
  - internal/platform/osdrivers/files/sparse_darwin.go
  - internal/platform/osdrivers/files/sparse_linux.go
  - internal/platform/osdrivers/files/sparse_unix.go
  - internal/platform/osdrivers/files/sparse_windows.go
  - internal/modules/workloads/internal/osdrivers/vmfiles/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/no-extra-programs.yaml
    - ../../../../../../requirements/disks-not-mounted.yaml
    - ../../../../../../requirements/ended-workload-files.yaml
    - ../../../../../../requirements/space-for-the-computer.yaml
    - ../../../../../../requirements/supervisor/kept-home-disk.yaml
    - ../../../../../../requirements/supervisor/no-computer-files.yaml
    - ../../../../../../requirements/supervisor/own-machine.yaml
    - ../../../../../../requirements/supervisor/shutdown-writes.yaml
    - ../../../../../../requirements/supervisor/workload-fixed-size.yaml
    - ../../../../../../requirements/worker/resume-with-files.yaml
    - ../../../../../../requirements/workload/full-disk.yaml
    - ../../../../../../constraints/linux-shared-copies.yaml
    - ../../../../../../constraints/macos-disk-while-running.yaml
    - ../../../../../../constraints/windows-shared-copies.yaml
    - ../../security/controls/fixed-machine-size.md
    - ../../security/controls/separate-disks.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM disks

A guest can't see the host's files. It doesn't share folders with the host. All its files are on disks that the host attaches to the virtual machine. For the host, a disk is one file. For the guest, it's a block device with a file system. This page describes which disks a workload has, how the host makes them, and how large they can get. [The workspace volume](../workspaces/volume.md) describes the workspace disk, and [Storage](storage.md) how the server keeps copies of the lasting disks. Most of the design follows these rules:

- **Nothing that a container can write shares a disk with what the guest needs** to run the next command. A command that fills a disk then hurts only itself, and the next command can clean up.
- **The host never mounts a disk that a guest has written.** It copies, compresses, encrypts, and attaches the file, and doesn't read the file system in it. A hostile guest could prepare a file system that attacks whoever reads it.
- **Only the guest agent and the initrd mount disks.** Containers get folders from them. [Container filesystem](container-filesystem.md) lists the paths that a container sees.

[Workload model](model.md) defines the terms.

![Read-only disks are the base system, one for each add-on, the container images, and the toolbox. The virtual machine writes to the system disk for the guest and the input disk, which belong to one instance. It also writes to the scratch, the workspace, home, volume, and output disks, which belong to the workload.](./vm-disks.d2)

**The lasting disks outlast each virtual machine.** The scratch, workspace, home, volume, and output disks belong to the workload, and its next instance gets them. [Storage](storage.md#deletion-by-age) says when afakt deletes them.

## Disks

| Disk | What's on it | File system | Access | When it's attached | Kept for the next instance |
| --- | --- | --- | --- | --- | --- |
| Base | The guest's own programs | EROFS | Read | At boot | It's part of the VM image |
| Add-on, one each | The programs of an [add-on](add-ons.md) | EROFS | Read | At boot | The same |
| Container image, one each | The files of an image. See [Container images](container-images.md) | EROFS | Read | At boot | The digest is |
| Toolbox | The programs for [`afakt workload debug`](command-execution.md#debug-containers) | EROFS | Read | At boot (proposed) | It comes with the VM image |
| **System** | Changes to the base and the records of containerd, with the guest's `/tmp` and `/var/lib` | ext4 | Write | At boot | No |
| **Scratch** | Changes to container roots, `/tmp` and `/var/tmp` of containers, scratch volumes, Docker's data | ext4 | Write | At boot (proposed) | Yes |
| **Workspace** | `/workspace` | ext4 | Write | At the claim | Yes |
| **Home** | The home folder of the run user | ext4 | Write | At the claim | Yes |
| **Volume**, one each | The files of a [volume](spec/volumes.md) on a disk | ext4 | Write | At the claim | Yes |
| **Input** | `/mnt/workload/input`, only with `input.enabled` | ext4 | Write | At the claim | No. Each instance gets [its input anew](input-output.md#input) |
| **Output** | `/mnt/workload/output`, only with `output.enabled` | ext4 | Write | At the claim | Yes |

- **[EROFS](https://docs.kernel.org/filesystems/erofs.html)** is a compressed file system that allows only reads. Virtual machines on a Linux or macOS host can share the same file. On Windows, each one [gets a copy](windows-vmm.md#disks).
- **[ext4](https://docs.kernel.org/filesystems/ext4/)** is for everything that a guest writes. It's plain ext4, with no dependency on the version of the VM image.
- **Command output is on the system disk too,** with a limit for each command and one for their combined output (tbhb-dev/afakt#629). Containers produce it, so without the limits they could fill the guest's disk after all. [Command execution](command-execution.md) has the limits. The guest agent writes it to `/var/lib/afakt/tasks`, and deletes what's there at the next boot (proposed).
- **Input has a disk of its own.** The guest writes it before the first container starts, so a full scratch disk can't make that fail.
- **The guest's `/run` is in memory,** because the keys for the guest-proxy connection are there. They never get onto a disk.

**With a claim or at boot?** A warm virtual machine boots before anybody asks for it, so it can't know the sizes or the workspace. Those disks arrive later, and [Attaching](#attaching) explains how. A machine that boots for a specific workload gets all its disks at boot. That's so on macOS, and for a later instance of a workload.

**Scratch is there at boot in warm machines too,** in the default size (proposed). containerd and add-ons such as Docker start at boot and keep their data there, so it can't come later. A workload with a request for another size boots a machine of its own, and so does a later instance, which needs its stored scratch disk.

### Folders on the disks

The guest agent makes these folders the first time it mounts a disk. The root of each disk belongs to root, so that the run user can't change afakt's own files there. [Workspace contents](../workspaces/contents.md#whats-on-the-disks) has the folders on the workspace and home disks.

| Disk | Path in the guest | Folder | Owner | Use |
| --- | --- | --- | --- | --- |
| Scratch | `/work/scratch` | `containers/NAME/tmp`, `containers/NAME/var-tmp` | Root, mode 1777 | `/tmp` and `/var/tmp` of a container |
| | | `volumes/NAME` | Owner of the folder in the image, or the run user | A scratch volume |
| | | `containerd/` | Root | Snapshots of containerd, with the changes to container roots |
| | | `docker/` | Root | `/var/lib/docker` |
| System | `/` | | Root | Changes to the base, as an overlay |

The guest agent mounts the workspace at `/work/workspace` and the output at `/work/output` (proposed).

`/tmp` and `/var/tmp` are folders of their own and not part of a container's overlay. ext4 keeps some blocks for root, so that a user can't take the last block. That works for these folders. In a test, it didn't work through an [overlay](https://docs.kernel.org/filesystems/overlayfs.html): a user wrote 40 MiB more than the disk showed as free. Probably, the overlay writes with the rights of root, who mounted it. Quotas for each user or project could fail in the same way. afakt doesn't use them, and they aren't in the guest's kernel.

**The home folder starts as a copy** of the one in the default container's image. [Workspace contents](../workspaces/contents.md#first-contents-of-the-home-folder) has the steps. A scratch volume starts in the same way, with the files that the image has at its path.

## A disk of its own for the guest

When the guest and the containers share a disk, a command that fills it can break the whole workload. In a trial, after a command filled `/tmp`, the next `exec` failed, because `runc` couldn't write to the guest's `/tmp`. Later ones hung, so nobody could delete the file.

afakt doesn't take these alternatives:

| Alternative | For | Against |
| --- | --- | --- |
| A disk for `/tmp` and `/var/tmp` only | A small change | A writable root, Docker, or command output still fills the guest's disk |
| The guest's own files in memory | No extra disk | They use the workload's memory. Command output and the records of containerd need a tight limit |
| One disk with quotas | No extra disk | Quotas may not hold through an [overlay](#folders-on-the-disks) |
| `/tmp` in memory | Fast | A large build can use up the memory |

## Sizes

A container's `/tmp` and `/var/tmp` don't share a disk with the guest, and people can set the sizes of the other disks. Those decisions are final, as are the system disk, the default sizes, `resources.disks` with its flag, the rounding, and the limit of 10 GiB for the host. [A disk of its own for the guest](#a-disk-of-its-own-for-the-guest) has the reason for the system disk and the alternatives. Everything else here is a proposal.

| Disk | Size | Who can change it |
| --- | --- | --- |
| System | 2 GiB | Nobody |
| Workspace | 32 GiB by default | The spec |
| Home | 16 GiB by default | The spec |
| Scratch | 64 GiB by default | The spec |
| Output | 1 GiB by default | `output.maxSizeBytes` in the spec |
| Input | As large as the inputs need, up to 16 GiB (proposed) | Nobody |

The defaults are estimates until somebody [measures real projects](#measurements-for-the-defaults). Scratch gets 64 GiB, because an unfinished build of afakt had used 16.8 GiB.

```json
{
  "resources": {
    "disks": {"workspace": "64GiB", "scratch": "128GiB", "home": "16GiB"}
  }
}
```

- **`create` and `run` take a flag for each:** `--disk workspace=64GiB --disk scratch=128GiB`.
- **The order is** the flag, the spec, the configuration, and the default of afakt. Use the first source with a value.
- **The worker's configuration has an upper limit** for each disk. A larger request fails, and the message gives the limit.
- **Sizes are powers of two, from 2 GiB.** Another value rounds up, and `view` shows the result. Each size needs a template, as the next section explains. The input and output disks can be smaller, with sizes from 64 MiB (proposed). For the output, `output.maxSizeBytes` rounds up in the same way, and it stays the limit for what the server takes.
- **The size never changes after `create`.** Nobody has tried yet to grow a disk on all hypervisors.
- **A scratch volume has no size of its own.** The disk is its only limit. A spec that requests such a size fails, so nobody relies on one.

### Measurements for the defaults

Nobody knows yet how large a home folder gets, how much of it changes between two launches, or which folders cause that. The measurement starts with a home disk of 64 GiB, so that nothing hits a limit. It covers one real project in Go, one in Node.js with npm and pnpm, one in Python with uv and pip, one in Rust, one in Java with Maven and Gradle, and one in Bazel. With each agent, the measurement also covers a long session. After a build, ten rounds of edits and tests, an upgrade of the dependencies, and a second branch, it records:

- the used bytes, the space on the host, and the 20 largest folders,
- the bytes and the time to store the disks and to fetch them again, with and without `fstrim`,
- the time of the next build, compared to the same build with an empty `~/.cache`.

| Result | What follows |
| --- | --- |
| The largest home folder without Bazel | The default is twice that, rounded up to the next size |
| A project sends more than 2 GiB each time afakt stores its disks | A template for such projects puts that folder on a [scratch volume](container-filesystem.md#scratch-volumes) |
| A build in a later instance isn't faster with the caches than without | The same |
| `fstrim` saves less than 10% | Leave that step out |

Scratch needs the same measurement, because it also holds the changes to writable container roots. Later, the guest reports the use of the home disk, and the server records the size and the sent bytes of each saved disk. File names don't enter the record.

### Space on the host

On Linux and macOS, a size is a limit and not a cost. The host stores only the parts of a disk that have data, so a new workload with 114 GiB of disks takes almost no space. That has two consequences:

- **The limits can add up to more than the host has.** `create` refuses when the host has less than 10 GiB free, and a worker takes no new workloads below that. Both look at the real free space. The number of 10 GiB is a guess until somebody measures it.
- **Deleting a file in the guest doesn't always free space on the host.** The guest has to tell the disk which blocks are unused, with a [discard](https://man7.org/linux/man-pages/man8/fstrim.8.html). The hypervisor then has to pass that on:

| Hypervisor | Passes discards on |
| --- | --- |
| Cloud Hypervisor | Yes, by default |
| Apple's Virtualization framework | Unknown. In a test, a folder grew from 107 to 1,789 MB with a large file, and stayed that way after the file was gone |
| Hyper-V | Unknown |

Deleting the workload deletes its files, and that frees everything.

**On Windows, a size is a cost while a virtual machine runs.** Hyper-V attaches [no disk with holes](windows-vmm.md#disks), so an instance's workspace and scratch disks take 96 GiB in their default sizes. Once it has ended, the scratch disk is gone, and the worker shrinks the workspace disk to about what the guest wrote. Copies of the kernel, base disk, and image disk come on top. On a [full disk](../../faults/windows-disk-full.md), an instance can't start, and a limit of 10 GiB doesn't prevent this.

## Making a disk

**A new writable disk is a copy of a template.** Each template contains an empty, formatted ext4 file system in a file with holes. CI makes a template for each size with `mke2fs` and publishes it like the other parts of the [VM image](vm-images.md).

- **The topmost folder of each template belongs to root.** The guest agent makes the folders for the run user below it.
- **The guest never formats a disk.** Each set of VM images includes its templates, so a host that can boot a machine has them too. The largest template is also the largest possible disk.
- **The build uses a fixed list of ext4 features,** and the test of the guest's kernel mounts a sample. A kernel that can't read the disks doesn't come out.

The alternative is what the first iteration does: give the guest a disk of zeros and let it format it. For safety, somebody has to check first that the whole disk is empty. When the guest does that, it reads every byte. With 2 GiB, that took about 12 seconds in one test, and the time grows with the size. The host sees the holes in the file, so it needs less than a millisecond. For the scratch disk, it passes the result to the guest on the [kernel's command line](vm-images.md#initial-ram-disk).

**Until somebody writes, the copy shares its blocks with the template.** It takes no time and no space, but the host's file system has to support it:

| Host file system | How | Time for 1 GB |
| --- | --- | --- |
| APFS on macOS | [`clonefile`](https://www.manpagez.com/man/2/clonefile/) | 0.2 ms |
| ReFS on Windows (proposed) | [Block cloning](https://learn.microsoft.com/en-us/windows/win32/fileio/block-cloning) | Not measured |
| XFS and `btrfs` on Linux | [`FICLONE`](https://man7.org/linux/man-pages/man2/ioctl_ficlone.2.html) | Not measured |
| ext4 on Linux | Block sharing isn't possible. The host copies the parts that have data | 690 ms, for a full disk |
| Windows | The copy takes the source's full size, because Hyper-V attaches no disk with holes | Not measured |

A Linux worker keeps its images and disks on XFS or `btrfs`, and `afakt doctor` checks that (proposed). Even a plain copy is quick for an empty template, since it's nearly all holes.

**Hosts don't run `mke2fs`.** macOS and Windows don't have it, and a formatted copy doesn't need it.

### The format of the file

| Hypervisor | Format |
| --- | --- |
| Apple's Virtualization framework, Cloud Hypervisor | The raw bytes of the disk. For Cloud Hypervisor, the supervisor says `image_type=raw`. Otherwise the hypervisor looks at the first bytes to guess the format, and a guest could write a header there that makes it open another file |
| Hyper-V | A [fixed virtual hard disk](https://learn.microsoft.com/en-us/windows/win32/vstor/about-vhd) has the raw bytes followed by 512 bytes with a description. The host adds them before each boot and removes them when the machine ends |

After a [snapshot](snapshots.md#layers-on-linux), a disk on Linux can have `qcow2` layers above its raw file.

This lets a saved disk work on every hypervisor. In a test, workspaces moved between Firecracker and Hyper-V in both directions.

## Attaching

Names like `/dev/vdb` reflect the order in which Linux finds disks and can't identify a disk. The host and the guest agree on something else:

| Hypervisor | At boot | Later | What identifies the disk later |
| --- | --- | --- | --- |
| Apple's Virtualization framework | Serial `afakt-ID` | [USB storage](https://developer.apple.com/documentation/virtualization/vzusbmassstoragedevice) | The place on the USB controller |
| Cloud Hypervisor | Serial `afakt-ID` | A new disk device | Serial `afakt-ID` |
| Hyper-V | Number on the SCSI controller | The same | The number |

- **On Linux, the guest mounts each lasting disk through a `dm-linear` device** from its boot, so that a snapshot can [add a layer](snapshots.md#layers-on-linux) while the machine runs.
- **At boot,** the kernel command line has the ID of each disk with its size in bytes.
- **Later,** the host attaches the disk and then says in a call which device to expect and gives its role and size. See [VM control API](vm-control-api.md).
- **Before mounting, the guest checks the identity and size.** It also checks whether the device has the expected read-only status. For a disk from an earlier instance, it compares the [number of the last set](instances.md#counters) that included the disk after mounting, before any container starts. For a new disk made from a template, it also reads the ext4 header. The file system ID has to match the template's ID. The mount count must be 0 and the last mount time must be empty. If something is off, the start fails. The kernel's command line has the template's ID for new disks that are there at boot, and the call has it for later ones. In a later instance, no lasting disk is new, so this check doesn't apply to those disks.

That check protects against mistakes, such as a disk that another workload has already used. It doesn't protect against the host, which the guest has to trust anyway.

**How long it takes.** Attaching takes 53 ms on Hyper-V and at most 106 ms on Cloud Hypervisor. On macOS, it takes 1.33 seconds. With four disks one after another, that's over 5 seconds on a Mac, as long as a whole boot. For that reason, on macOS the pool has no warm machines, and each workload boots with all its disks (proposed). The pages on [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details.

**Hyper-V needs free places** on its controller from the start. A warm machine reserves a place for each of the workspace, home, input, and output disks. Each machine also reserves a place for another image of [`debug --image`](command-execution.md#debug-containers).

## A full disk

| Disk | What happens |
| --- | --- |
| Workspace, home, or scratch | The write fails with `ENOSPC`. The workload goes on, and the next command can delete files. `view` warns from 80% |
| System | It can't happen from a container, because each thing there has a limit. If it does, that's a fault in afakt |
| The host's own disk | The guest sees write errors, and its file systems can switch to read-only. Nobody has tested this. The limit of 10 GiB is there to avoid it |

## Writing for real

When a program calls `fsync`, the guest tells the disk to flush. The hypervisor has to pass that on to the host's disk, or a power cut can lose data that a database had confirmed:

| Hypervisor | Setting |
| --- | --- |
| Cloud Hypervisor | Passes flushes on by default. 100 calls of `fsync` in a guest led to 200 on the host |
| Apple's Virtualization framework | The [synchronization mode](https://developer.apple.com/documentation/virtualization/vzdiskimagesynchronizationmode) `full`. The mode `fsync` is faster, but leaves data in the cache of the drive |
| Hyper-V | Not checked |

**For a clean save, each writer has to end.** Also, the guest has to unmount the file systems. The answer to a `shutdown` means that both happened. [VM init](vm-init.md) has the order.

## Stored copies

Each lasting disk has its own stored copy, version, and data key, and a workload saves them all as one set. The associated data of each stored chunk uses the ID of the disk. [Storage](storage.md#stored-copies) has the rules.

## When something fails

| Failure | Result |
| --- | --- |
| The host can't make a disk | `create` fails and names the disk |
| A disk doesn't have the right identity, size, or header | The start fails, and the host destroys the virtual machine. The host never uses new disks again. Disks from an earlier instance stay with the workload, which [tries again](instances.md#starting-and-stopping). If the worker got the disks from the server, only its copy goes |
| Attaching fails | The same |
| An unmount fails when the workload ends | The save isn't confirmed, so the worker doesn't store the disks. The next instance repairs the disk from its journal |
| The virtual machine loses its power | ext4 repairs itself from its journal at the next mount. Files without a completed sync can be missing |

## Tests

Before the system disk and larger sizes come out:

- Fill scratch as the run user and as root, through a writable root, and through Docker. `exec` still works each time, and can delete the files.
- Fill the host's own disk under a running guest, on each hypervisor.
- Measure a boot with disks of 2, 16, and 64 GiB from templates.
- Run 20 instances of one workload, one after another. All its lasting disks mount without a repair each time, and the containers have their files.
- Attach a wrong disk, with another size or template, or one that somebody has mounted before. The start fails each time.

## In the first iteration

On `main`, a local workload has four disks: base, scratch, workspace, and the image. [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) describes them.

- **The guest and the containers share the scratch disk.** Filling `/tmp` breaks the workload (tbhb-dev/afakt#646). The system disk is the first change after networking.
- **The workspace defaults to 32 GiB and scratch to 64 GiB.** Local `create` and `run` take `--disk`. Each copy starts from an empty template and grows to the selected size before boot, up to 1 TiB per disk.
- **The guest formats scratch at each boot,** once it knows that the disk is empty. The host checks that and tells the guest. Only without that word does the guest read the whole disk itself. Templates come before larger sizes.
- **The new supervisor attaches a home disk at boot.** Its default size is 16 GiB. It formats a blank copy in the guest and keeps the disk for the next instance. It attaches the disk [with the earlier instance's data](../../../../../../requirements/supervisor/kept-home-disk.yaml). Mounting it as the run user's home and copying the image's files are later work.
- **The workload lacks a workspace image.** The host can't attach disks after the boot, and afakt can't suspend the workspace.

## Open questions

- **Do warm machines get their scratch disk at boot?** containerd and the services of add-ons start then, and need their folders on it. Recommendation: yes, in the default size, as described. The other way is to start them late, after the disk has arrived. A machine from the pool would then be less ready, and the guest agent would have to hold back services.
- **What does a guest see when the host's disk is full, and which hypervisors pass on discards?** Recommendation: test both on each hypervisor before larger sizes are possible.
