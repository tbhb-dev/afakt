---
type: Architecture
title: VM disks
description: The disks of a virtual machine, how afakt makes and attaches them, their sizes, workspace images, and the format of a saved disk.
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
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/no-extra-programs.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/start-command/start-keeps-files.yaml
    - ../../../../../../requirements/disks-not-mounted.yaml
    - ../../../../../../requirements/ended-workload-files.yaml
    - ../../../../../../requirements/space-for-the-computer.yaml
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

A guest can't see the host's files. It doesn't share folders with the host. All its files are on disks that the host attaches to the virtual machine. For the host, a disk is one file. For the guest, it's a block device with a file system. This page describes which disks a workload has, how the host makes them, how large they can get, and what happens to them when afakt suspends the workspace. Most of the design follows these rules:

- **Nothing that a container can write shares a disk with what the guest needs** to run the next command. A command that fills a disk then hurts only itself, and the next command can clean up.
- **The host never mounts a disk that a guest has written.** It copies, compresses, encrypts, and attaches the file, and doesn't read the file system in it. A hostile guest could prepare a file system that attacks whoever reads it.
- **Only the guest agent and the initrd mount disks.** Containers get folders from them. [Container filesystem](container-filesystem.md) lists the paths that a container sees.

[Workload model](model.md) defines the terms.

![Read-only disks are the base system, one for each add-on, the container images, the toolbox, and the workspace image. The virtual machine writes to four disks, and they all stay on the host when it stops. Suspending the workspace deletes the system disk for the guest and the scratch disk for containers. It keeps the workspace disk and the home disk.](./vm-disks.d2)

**A stop preserves the disks.** An `exited` workload keeps its four writable disks on the host for the next `start`, which boots a new virtual machine with them. Only a suspend or a termination deletes any.

## Disks

| Disk | What's on it | File system | Access | When it's attached | Kept when suspended |
| --- | --- | --- | --- | --- | --- |
| Base | The guest's own programs | EROFS | Read | At boot | It's part of the VM image |
| Add-on, one each | The programs of an [add-on](add-ons.md) | EROFS | Read | At boot | The same |
| Container image, one each | The files of an image. See [Container images](container-images.md) | EROFS | Read | At boot | The digest is |
| Toolbox | The programs for [`afakt workload debug`](command-execution.md#debug-containers) | EROFS | Read | At boot (proposed) | It comes with the VM image |
| Workspace image | A prepared checkout of the repository, with the output of its setup script. Only with a Git workspace. See [Workspace images](#workspace-images) | ext4 | Read | When somebody claims the machine | The digest is |
| **System** | Changes to the base, the guest's `/tmp` and `/var/lib`, the records of containerd, `/input`, and `/context` | ext4 | Write | At boot | No |
| **Scratch** | Changes to container roots, `/tmp` and `/var/tmp` of containers, scratch volumes, Docker's data | ext4 | Write | At boot (proposed) | No |
| **Workspace** | `/workspace` and `/output` | ext4 | Write | At the claim | Yes |
| **Home** | The home folder of the run user | ext4 | Write | At the claim | Yes |

- **[EROFS](https://docs.kernel.org/filesystems/erofs.html)** is a compressed file system that allows only reads. Virtual machines on a host can share the same file.
- **[ext4](https://docs.kernel.org/filesystems/ext4/)** is for everything that a guest writes. It's plain ext4, with no dependency on the version of the VM image.
- **Command output is on the system disk too,** with a limit for each command and one for their combined output (tbhb-dev/afakt#629). Containers produce it, so without the limits they could fill the guest's disk after all. [Command execution](command-execution.md) has the limits. The guest agent writes it to `/var/lib/afakt/tasks`, and deletes what's there at the next boot (proposed).
- **`/input` and `/context` are on the system disk,** because root writes them before each launch. On a full scratch disk, that would fail.
- **The guest's `/run` is in memory,** because the keys for the guest connection are there. They never get onto a disk.

**With a claim or at boot?** A warm virtual machine boots before anybody asks for it, so it can't know the sizes or the workspace. Those disks arrive later, and [Attaching](#attaching) explains how. A machine that boots for a specific workload gets all its disks at boot. That's so with `--local`, and at each `start` of an `exited` workload.

**Scratch is there at boot in warm machines too,** in the default size (proposed). containerd and add-ons such as Docker start at boot and keep their data there, so it can't come later. A workload with a request for another size boots a machine of its own.

### Folders on the disks

The guest agent makes these folders the first time it mounts a disk. The root of each disk belongs to root, so that the run user can't change afakt's own files there.

| Disk | Path in the guest | Folder | Owner | Use |
| --- | --- | --- | --- | --- |
| Workspace | `/work/.afakt/upper` | `upper/`, `work/` | Run user, root | Both folders of the overlay for `/workspace` |
| | | `output/` | Run user | `/output` in the container |
| | | `populated.json` | Root | The generation, the image, the commit, and the report of the first start |
| | | `launch-trees/` | Root | The state of the files at the start of each launch, for comparing single launches |
| Home | `/work/home` | `home/` | Run user | The home folder |
| | | `seed.json` | Root | The image that the home folder started from |
| Scratch | `/work/scratch` | `containers/NAME/tmp`, `containers/NAME/var-tmp` | Root, mode 1777 | `/tmp` and `/var/tmp` of a container |
| | | `volumes/NAME` | Owner of the folder in the image, or the run user | A scratch volume |
| | | `containerd/` | Root | Snapshots of containerd, with the changes to container roots |
| | | `docker/` | Root | `/var/lib/docker` |
| System | `/` | | Root | Changes to the base, as an overlay |
| | `/work` | `input/`, `context/` | Root | `/input` and `/context` in the container |

The guest agent mounts the workspace at `/work/workspace` and the output at `/work/output` (proposed).

`/tmp` and `/var/tmp` are folders of their own and not part of a container's overlay. ext4 keeps some blocks for root, so that a user can't take the last block. That works for these folders. In a test, it didn't work through an [overlay](https://docs.kernel.org/filesystems/overlayfs.html): a user wrote 40 MiB more than the disk showed as free. Probably, the overlay writes with the rights of root, who mounted it. Quotas for each user or project could fail in the same way. afakt doesn't use them, and they aren't in the guest's kernel.

**The workspace** is an overlay when there's a workspace image: the image below, and the workspace disk on top. Without an image, `upper/` is the workspace itself. The disk only makes sense on the image that it started with, so a resume always uses that one.

**The home folder starts as a copy** of the one in the default container's image. [Container filesystem](container-filesystem.md#first-contents) has the steps.

The home folder of an image for development containers had 15 MB in one test. An image with a whole language in its home folder costs that much at the first start, and again when afakt first suspends the workspace. Nobody has measured how long the first copy takes.

A scratch volume starts in the same way, with the files that the image has at its path.

## Sizes

A container's `/tmp` and `/var/tmp` don't share a disk with the guest, and people can set the sizes of the other disks. Those decisions are final, as are the system disk, the default sizes, `resources.disks` with its flag, the rounding, and the limit of 10 GiB for the host. [RFC 0001](../../../rfcs/0001-workload-storage/index.md) has the reasons and the alternatives. Everything else here is a proposal.

| Disk | Size | Who can change it |
| --- | --- | --- |
| System | 2 GiB | Nobody |
| Workspace | 32 GiB by default | The spec |
| Home | 16 GiB by default | The spec |
| Scratch | 64 GiB by default | The spec |

The defaults are estimates until somebody [measures real projects](#measurements-for-the-defaults).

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
- **Sizes are powers of two, from 2 GiB.** Another value rounds up, and `view` shows the result. Each size needs a template, as the next section explains.
- **The size never changes after `create`.** Nobody has tried yet to grow a disk on all hypervisors.
- **A scratch volume has no size of its own.** The disk is its only limit. A spec that requests such a size fails, so nobody relies on one.
- **A builder has no home disk.** Its home folder is on scratch.

### Measurements for the defaults

Nobody knows yet how large a home folder gets, how much of it changes between two launches, or which folders cause that. The measurement starts with a home disk of 64 GiB, so that nothing hits a limit. It covers one real project in Go, one in Node.js with npm and pnpm, one in Python with uv and pip, one in Rust, one in Java with Maven and Gradle, and one in Bazel. With each agent, the measurement also covers a long session. After a build, ten rounds of edits and tests, an upgrade of the dependencies, and a second branch, it records:

- the used bytes, the space on the host, and the 20 largest folders,
- the bytes and the time to suspend and to resume, with and without `fstrim`,
- the time of the next build, compared to the same build with an empty `~/.cache`.

| Result | What follows |
| --- | --- |
| The largest home folder without Bazel | The default is twice that, rounded up to the next size |
| A project sends more than 2 GiB each time afakt suspends it | A template for such projects puts that folder on a [scratch volume](container-filesystem.md#scratch-volumes) |
| A build after a resume isn't faster with the caches than without | The same |
| `fstrim` saves less than 10% | Leave that step out |

Scratch needs the same measurement, because it also holds the changes to writable container roots. Later, the guest reports the use of the home disk, and the server records the size and the sent bytes of each saved disk. File names don't enter the record.

### Space on the host

A size is a limit and not a cost. The host stores only the parts of a disk that have data, so a new workload with 114 GiB of disks takes almost no space. That has two consequences:

- **The limits can add up to more than the host has.** `create` refuses when the host has less than 10 GiB free, and a worker takes no new workloads below that. Both look at the real free space.
- **Deleting a file in the guest doesn't always free space on the host.** The guest has to tell the disk which blocks are unused, with a [discard](https://man7.org/linux/man-pages/man8/fstrim.8.html). The hypervisor then has to pass that on:

| Hypervisor | Passes discards on |
| --- | --- |
| Cloud Hypervisor | Yes, by default |
| Apple's Virtualization framework | Unknown. In a test, a folder grew from 107 to 1,789 MB with a large file, and stayed that way after the file was gone |
| Hyper-V | Unknown |

Deleting a workload with `--local` deletes its files, and that frees everything. With a server, deleting its workspace does.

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
| ReFS on Windows | [Block cloning](https://learn.microsoft.com/en-us/windows/win32/fileio/block-cloning) | Not measured |
| XFS and `btrfs` on Linux | [`FICLONE`](https://man7.org/linux/man-pages/man2/ioctl_ficlone.2.html) | Not measured |
| ext4 on Linux, NTFS on Windows | Block sharing isn't possible. The host copies the parts that have data | 690 ms on ext4, for a full disk |

A Linux worker keeps its images and disks on XFS or `btrfs`, and `afakt doctor` checks that (proposed). Even a plain copy is quick for an empty template, since it's nearly all holes.

**Hosts don't run `mke2fs`.** macOS and Windows don't have it, and a formatted copy doesn't need it.

### The format of the file

| Hypervisor | Format |
| --- | --- |
| Apple's Virtualization framework, Cloud Hypervisor | The raw bytes of the disk. For Cloud Hypervisor, the supervisor says `image_type=raw`. Otherwise the hypervisor looks at the first bytes to guess the format, and a guest could write a header there that makes it open another file |
| Hyper-V | A [fixed virtual hard disk](https://learn.microsoft.com/en-us/windows/win32/vstor/about-vhd) has the raw bytes followed by 512 bytes with a description. The host adds them to a copy, and removes them before it saves the disk |

This lets a saved disk work on every hypervisor. In a test, workspaces moved between Firecracker and Hyper-V in both directions.

## Attaching

Names like `/dev/vdb` reflect the order in which Linux finds disks and can't identify a disk. The host and the guest agree on something else:

| Hypervisor | At boot | Later | What identifies the disk later |
| --- | --- | --- | --- |
| Apple's Virtualization framework | Serial `afakt-ID` | [USB storage](https://developer.apple.com/documentation/virtualization/vzusbmassstoragedevice) | The place on the USB controller |
| Cloud Hypervisor | Serial `afakt-ID` | A new disk device | Serial `afakt-ID` |
| Hyper-V | Number on the SCSI controller | The same | The number |

- **At boot,** the kernel command line has the ID of each disk with its size in bytes.
- **Later,** the host attaches the disk and then says in a call which device to expect and gives its role and size. See [VM control API](vm-control-api.md).
- **Before mounting, the guest checks the identity and size.** It also checks whether the device has the expected read-only status. For a workspace that it had before, it also compares the [disk generation](lifecycle.md#suspend). For a new disk made from a template, it also reads the ext4 header. The file system ID has to match the template's ID. The mount count must be 0 and the last mount time must be empty. If something is off, the start fails. The kernel's command line has the template's ID for new disks that are there at boot, and the call has it for later ones. At a `start` of an `exited` workload, no disk is new, so this check doesn't apply.

That check protects against mistakes, such as a disk that another workload has already used. It doesn't protect against the host, which the guest has to trust anyway.

**How long it takes.** Attaching takes 53 ms on Hyper-V and at most 106 ms on Cloud Hypervisor. On macOS, it takes 1.33 seconds. With four disks one after another, that's over 5 seconds on a Mac, as long as a whole boot. For that reason, on macOS the pool has no warm machines, and each workload boots with all its disks (proposed). The pages on [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details.

**Hyper-V needs free places** on its controller from the start. A warm machine reserves a place for the workspace image, one for the workspace, and one for the home folder. Each machine also reserves a place for another image of [`debug --image`](command-execution.md#debug-containers).

## Workspace images

A **workspace image** has a ready-to-use clone of the repository along with the files from its setup script, such as installed packages. Each workload can skip cloning and running the script again.

1. Somebody pushes to the forge, and the server queues a build for that commit.
2. A [builder](model.md), a workload without an agent, clones the repository through the [forge proxy](network-credentials.md#git). Then it runs the repository's setup script, `.afakt/setup.sh`, if there is one.
3. It makes an ext4 file system from the result and compresses it. The worker publishes that as an OCI artifact with one file, `workspace.ext4.zst`.
4. A workload for this repository gets the newest image. If there's none, the worker runs the same build first.
5. The supervisor attaches the image to the virtual machine. Then the guest fetches, and checks out the commit. If the image is from an older commit, it runs the setup script again. For that reason, the script has to work when its own results are already there.

The artifact records its sources, which are the commit, toolchain, and setup script hash, along with the container image digest, CPU architecture, and disk size.

- **A new container image or a new toolchain needs a new workspace image** (proposed). A new VM image doesn't. All that it shares with the workspace image is ext4.
- **It saves time if the worker already has it.** In tests, the first package of a project passed its tests after 12.7 instead of 24.7 seconds on macOS, and after 12.5 instead of 22.9 seconds on Windows. On Linux, a worker that first had to get an image of 8 GiB was 4.8 seconds slower than without an image. For that reason, workers fetch new images before a launch needs them. That happens in the background, and the record of a launch says whether the image was there (proposed).
- **The worker keeps the newest 3 for each repository and architecture** (proposed). It also keeps each one that a workspace on this host started from, for as long as that workspace exists. That includes a suspended one, because its disk only makes sense on top of that image.
- **The server's registry keeps an image for as long as any workspace needs it** (proposed). Another worker can then resume the workspace.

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

## Suspend and resume

Suspending a workspace packs the workspace and home disks, and deletes everything else. [Workload lifecycle](lifecycle.md) has the steps and the states. This section has the part about disks.

**The guest has no part in it.** Its work was done when the workload ended: the [shutdown](vm-init.md#shutdown) runs `fstrim`, writes the new generation to `populated.json` and unmounts the disks. `fstrim` matters here, because deleted files then don't take up space in the copy. In a test on Linux, it took 36 ms and cut the saved disks from 108.3 to 7.6 MB.

**On the host,** the worker takes the lock of the workload's folder and packs both disks. By then, the virtual machine and its supervisor have ended. The worker never reads the file system in a disk.

### The stored format

This whole format is a proposal. Before people keep files in suspended workspaces, the format must be final. afakt reads only one format, and changing it makes the saved disks unreadable.

![The worker cuts a disk into chunks of 4 MiB. It compresses and then encrypts each chunk with the key of the workspace. Groups of 16 chunks become one blob. A manifest lists the digest of each chunk, their number, and the size of the disk. It's encrypted with the generation. The blobs and the manifest go to the worker's cache and the server's registry. The server's record has the digest of the manifest.](./vm-disks-suspend.d2)

| Part | Value |
| --- | --- |
| Chunk | 4 MiB of the disk. The worker stores each chunk, holes included, so nobody can turn a part into zeros by leaving it out |
| Compression | [`zstd`](https://datatracker.ietf.org/doc/html/rfc8878), each chunk by itself |
| Encryption | AES-256 in [Galois/Counter Mode](https://csrc.nist.gov/pubs/sp/800/38/d/final) (GCM), each chunk by itself |
| Nonce | The first 12 bytes of `HMAC-SHA256(k, ...)` over the workspace ID, the role of the disk, the number of the chunk, and the compressed chunk. The nonce uses a key `k` that comes from the data key and doesn't serve any other purpose |
| Associated data | Workspace ID, role, and number of the chunk |
| Blob | 16 chunks, so 64 MiB of the disk |
| Manifest (one per disk per generation) | The digest of each chunk, the number of chunks, and the size of the disk. Encrypted in the same way, with the workspace ID, the generation, and the role as associated data |
| Storage | One [OCI artifact](https://github.com/opencontainers/image-spec/blob/147f9c13cedb47a0c4d9a11a222961073d585877/manifest.md) for each disk, in the repository `workspace-disks/WORKSPACE_ID` with the tag `gN` for generation N |
| Record in the database | The generation and the digest of each manifest |

- **The same content gives the same encrypted chunk.** When afakt suspends a workspace again, it stores and sends only what changed. In a test, one working session changed 81 to 145 of 2,560 chunks. With blobs of 64 MiB, that's 162 to 286 MB instead of 1.5 GB.
- **Whoever can read the registry sees which parts of a disk changed between two generations.** They can't see the contents.
- **Small independent chunks are also faster.** Packing was 3 to 10 times as fast as with one stream, because all CPUs can work on it.
- **Workspace images aren't encrypted.** They only have what a build made from the repository, and are as private as the registry.

### The key

- **Each workspace has a data key of 256 bits.** The server makes it with the workspace. Both disks use that one key throughout their generations.
- **The server keeps it encrypted,** with a key of its own that's in the keychain of the operating system.
- **A worker requests it for packing or unpacking.** It keeps the key in memory for that job only, and never puts it in a file, an argument, or the environment.
- **Deleting a workspace deletes the key.** All copies of its disks are then unreadable, also those that a registry still has.

That last point only holds if no copy of the key got onto a disk. A Go program can't erase all copies in its memory. To reduce that risk, a worker that handles keys turns off core dumps, and refuses to start on a host with unencrypted swap, unless its configuration accepts that (proposed).

**Encryption by the host's own disk doesn't replace this.** [FileVault](https://support.apple.com/guide/security/volume-encryption-with-filevault-sec4c6dc1b6e/web) protects the files on that host, but not the copy in a registry. It also doesn't notice when somebody swaps a disk for an older one.

**The disks of a running workload have no encryption from afakt.** The host's user account protects them, and the encryption of the host's disk if it's on. The hypervisor needs the plain contents in any case.

### Checks on a resume

1. The worker compares the digest of the artifact and of the manifest with the server's record.
2. Next, it decrypts the manifest with the generation from the record. An older manifest fails here.
3. Each chunk has to match the manifest before the worker decrypts and unpacks it into a new file.
4. It checks the number of chunks and the size of the disk.
5. In the guest, the generation in `populated.json` has to be the one that the host names.

A chunk from another disk or workspace, a missing chunk, a changed order, or a shorter disk fails at one of these steps. A copy that fails counts as missing. The worker then tries the server's registry, and after that the resume fails.

**Unpacking takes most of the time of a resume:** 1.4 to 3.2 seconds for a typical workspace with 4.6 GiB. The encryption adds up to 0.4 seconds.

### Cleaning up

- **A new generation replaces the old one,** once it's stored. Blobs that the new manifest still lists stay.
- **After packing, the worker deletes the plain files.** If it crashes before that, the next worker packs them again.
- **The cache deletes the disks that nobody used for the longest time first.** It never deletes a disk of a suspended workspace that exists only there, or one that a workload is using.

## When something fails

| Failure | Result |
| --- | --- |
| The host can't make a disk | `create` fails and names the disk |
| A disk doesn't have the right identity, size, or header | The start fails, and the host destroys the virtual machine. The host never uses new disks again. Disks from an earlier boot stay with the workload, which is `exited` again, and the next `start` checks them again. After a failed resume, only the copy goes. [Workload lifecycle](lifecycle.md#states) has the rule |
| Attaching fails | The same |
| An unmount fails when the workload ends | The save isn't confirmed. The workload is `exited`, and afakt doesn't suspend it by itself. The next `start` repairs the disk from its journal |
| The worker stops while packing | The plain files are still there, and the next worker continues |
| The host's disk breaks after a suspend and before any resume, and no registry has a copy | The workspace is `lost` |
| The virtual machine loses its power | ext4 repairs itself from its journal at the next mount. Files without a completed sync can be missing |

## Tests

Before the system disk and larger sizes come out:

- Fill scratch as the run user and as root, through a writable root, and through Docker. `exec` still works each time, and can delete the files.
- Fill the host's own disk under a running guest, on each hypervisor.
- Measure a boot with disks of 2, 16, and 64 GiB from templates.
- Stop a workload and start it again, 20 times. All four disks mount without a repair each time, and the containers have their files.
- Attach a wrong disk, with another size or template, or one that somebody has mounted before. The start fails each time.
- Save a disk, and then swap, leave out, reorder, or cut its chunks, or offer an older generation. The resume fails each time.

## In the first iteration

A local workload has four disks: base, scratch, workspace, and the image. [Storage in a local workload](../../../../manual/explanation/workloads/storage.md) describes them.

- **The guest and the containers share the scratch disk.** Filling `/tmp` breaks the workload (tbhb-dev/afakt#646). The system disk is the first change after networking.
- **The workspace defaults to 32 GiB and scratch to 64 GiB.** Local `create` and `run` take `--disk`. Each copy starts from an empty template and grows to the selected size before boot, up to 1 TiB per disk.
- **The guest formats scratch at each boot,** after the host and the guest have checked that the disk is empty. Templates come before larger sizes.
- **The workload lacks a home disk and a workspace image.** The host can't attach disks after the boot, and afakt can't suspend the workspace.

## Open questions

- **Does the encrypted form of a chunk stay the same when its content does?** Recommendation: yes, as described. With random nonces, nobody could see which parts changed, but afakt would send the whole disk each time.
- **Does a worker refuse to start with unencrypted swap?** Recommendation: yes, with a setting to accept it. A warning would come too late, because the key could already be on the disk.
- **Do warm machines get their scratch disk at boot?** containerd and the services of add-ons start then, and need their folders on it. Recommendation: yes, in the default size, as described. The other way is to start them late, after the disk has arrived. A machine from the pool would then be less ready, and the guest agent would have to hold back services.
- **Can a worker keep the plain disks of a suspended workspace for a quicker resume?** Recommendation: later, off by default, and only on an encrypted volume that can share blocks. It saves 1 to 3 seconds for a typical workspace.
- **What does a guest see when the host's disk is full, and which hypervisors pass on discards?** Recommendation: test both on each hypervisor before larger sizes are possible.
