---
type: Architecture
title: VM disks
description: The disks of a virtual machine, how afakt makes and attaches them, their sizes, and the format of a parked disk.
x-afakt-id: 01mag7azsefmmazgdbw3vxtktv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:31:11Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:31:11Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM disks

A guest sees no files of the host, and has no shared folder with it. All its files are on disks that the host attaches to the virtual machine. For the host, a disk is a single file. For the guest, it's a block device with a file system.

This page describes which disks a workload has, how the host makes them, how large they can get, and what happens to them when a workload parks. Three rules explain most of it:

- **Nothing that a container can write shares a disk with what the guest needs** to run the next command. A command that fills a disk then hurts only itself, and the next command can clean up.
- **The host never mounts a disk that a guest has written.** It copies, compresses, encrypts, and attaches the file, and doesn't read the file system in it. A hostile guest could prepare a file system that attacks whoever reads it.
- **Only the guest agent and the initrd mount disks.** Containers get folders from them. [Container file system](container-filesystem.md) lists the paths that a container sees.

[Workload model](model.md) defines the terms.

![Read-only disks are the base system, one for each add-on, the container images, and the workspace image. The virtual machine writes to four disks. A park deletes the system disk for the guest and the scratch disk for containers. It keeps the workspace disk and the home disk.](./vm-disks.d2)

## Disks

| Disk | What's on it | File system | Access | When it's attached | Kept by a park |
| --- | --- | --- | --- | --- | --- |
| Base | The guest's own programs | EROFS | Read | At boot | It's part of the guest image |
| Add-on, one each | The programs of an [add-on](add-ons.md) | EROFS | Read | At boot | The same |
| Container image, one each | The files of an image. See [Container images](container-images.md) | EROFS | Read | At boot | The digest is |
| Workspace image | A prepared checkout of the repository, with the output of its bootstrap. Only with a Git workspace | ext4 | Read | When somebody claims the machine | The digest is |
| **System** | Changes to the base, the guest's `/tmp` and `/var/lib`, the records of containerd, `/input`, and `/context` | ext4 | Write | At boot | No |
| **Scratch** | Changes to container roots, `/tmp` and `/var/tmp` of containers, scratch volumes, Docker's data | ext4 | Write | At the claim | No |
| **Workspace** | `/workspace` and `/output` | ext4 | Write | At the claim | Yes |
| **Home** | The home folder of the run user | ext4 | Write | At the claim | Yes |

- **[EROFS](https://docs.kernel.org/filesystems/erofs.html)** is a compressed file system that can only be read. Many virtual machines on a host can use the same file.
- **[ext4](https://docs.kernel.org/filesystems/ext4/)** is for everything that a guest writes. It's plain ext4, with no dependency on the version of the guest image.
- **Command output is on the system disk too,** with a limit for each command and one for all of them (tbhb-dev/afakt#629). Containers produce it, so without the limits they could fill the guest's disk after all. [Command execution](command-execution.md) has the limits.
- **`/input` and `/context` are on the system disk,** because root writes them before each launch. On a full scratch disk, that would fail.
- **The guest's `/run` is in memory,** because the keys for the hop are there. They never get onto a disk.

**With a claim or at boot?** A warm virtual machine boots before anybody asks for it, so it can't know the sizes or the workspace. Those disks arrive later, and [Attaching](#attaching) explains how. A machine that boots for a certain workload, as with `--local`, gets all its disks at boot.

### Folders on the disks

The guest agent makes these folders the first time it mounts a disk. The root of each disk belongs to root, so that the run user can't change afakt's own files there.

| Disk | Path in the guest | Folder | Owner | What it is |
| --- | --- | --- | --- | --- |
| Workspace | `/work/.afakt/upper` | `upper/`, `work/` | Run user, root | The two folders of the overlay for `/workspace` |
| | | `output/` | Run user | `/output` in the container |
| | | `hydrated.json` | Root | The generation, the image, the commit, and the report of the first start |
| Home | `/work/home` | `home/` | Run user | The home folder |
| | | `seed.json` | Root | The image that the home folder started from |
| Scratch | `/work/scratch` | `containers/NAME/tmp`, `containers/NAME/var-tmp` | Root, mode 1777 | `/tmp` and `/var/tmp` of a container |
| | | `volumes/NAME` | Owner of the folder in the image, or the run user | A scratch volume |
| | | `containerd/` | Root | Snapshots of containerd, with the changes to container roots |
| | | `docker/` | Root | `/var/lib/docker` |
| System | `/` | | Root | Changes to the base, as an overlay |

`/tmp` and `/var/tmp` are folders of their own and not part of a container's overlay. ext4 keeps some blocks for root, so that a user can't fill a disk completely. In a test, that didn't work through an [overlay](https://docs.kernel.org/filesystems/overlayfs.html): a user's file took the last block. Probably, the overlay writes with the rights of root, who mounted it.

**The workspace** is an overlay when there's a workspace image: the image below, and the workspace disk on top. Without an image, `upper/` is the workspace itself. The disk only makes sense on the image that it started with, so a resume always uses that one.

**The home folder starts as a copy** of the one in the default container's image. A new disk would hide what the image has there, such as shell settings or tools:

1. After the guest has filled the workspace and before it creates a container, the guest agent measures the folder in the image. If it needs more than half the home disk, `create` fails with `home-seed-too-large`.
2. The agent copies it to `home.partial/`, with modes, numeric owners, links, and extended attributes. It doesn't follow symbolic links, and leaves out devices and sockets.
3. It syncs, renames the folder to `home/`, and writes `seed.json`.
4. With `seed.json` there, it never copies again, even if the image is newer.

A scratch volume starts in the same way, with the files that the image has at its path.

## Sizes

| Disk | Size | Who can change it |
| --- | --- | --- |
| System | 2 GiB | Nobody |
| Workspace | 32 GiB by default | The spec |
| Home | 16 GiB by default | The spec |
| Scratch | 16 GiB by default | The spec |

The defaults are guesses, until somebody measures real projects.

```json
{
  "resources": {
    "disks": {"workspace": "64GiB", "scratch": "32GiB", "home": "16GiB"}
  }
}
```

- **`create` and `run` take a flag for each:** `--disk workspace=64GiB --disk scratch=32GiB`.
- **The order is** the flag, the spec, the configuration, and the default of afakt. The first one that has a value wins.
- **The worker's configuration has an upper limit** for each disk. A larger request fails, and the message names the limit.
- **Sizes are powers of two, from 2 GiB.** Another value rounds up, and `view` shows the result. Each size needs a template, as the next section explains.
- **The size never changes after `create`.** Nobody has tried yet to grow a disk on all hypervisors.
- **A scratch volume has no size of its own.** The disk is its only limit. A spec that asks for one is refused, so that nobody relies on it.

### Space on the host

A size is a limit and not a cost. The host stores only the parts of a disk that have data, so a new workload with 66 GiB of disks takes almost no space. That has two consequences:

- **The limits can add up to more than the host has.** `create` refuses when the host has less than 10 GiB free, and a worker takes no new workloads below that. Both look at the real free space.
- **Deleting a file in the guest doesn't always free space on the host.** The guest has to tell the disk which blocks are unused, with a [discard](https://man7.org/linux/man-pages/man8/fstrim.8.html), and the hypervisor has to pass that on:

| Hypervisor | Passes discards on |
| --- | --- |
| Cloud Hypervisor | Yes, by default |
| Apple's Virtualization framework | Unknown. In a test, a folder grew from 107 to 1,789 MB with a large file, and stayed that way after the file was gone |
| Hyper-V | Unknown |

Releasing a workload deletes its files, and that frees everything.

## Making a disk

**A new writable disk is a copy of a template.** The template is an empty, formatted ext4 file system in a file with holes. CI makes one for each size with `mke2fs`, and publishes them like the other parts of the [guest image](vm-images.md).

The alternative is what the first iteration does: give the guest a disk of zeros and let it format it. For safety, the guest then has to read the whole disk first and check that it's empty. For 2 GiB, that took about 12 seconds in one test, and the time grows with the size.

**The copy shares its blocks with the template** until somebody writes. It takes no time and no space, but the host's file system has to support it:

| Host file system | How | Time for 1 GB |
| --- | --- | --- |
| APFS on macOS | [`clonefile`](https://www.manpagez.com/man/2/clonefile/) | 0.2 ms |
| ReFS on Windows | [Block cloning](https://learn.microsoft.com/en-us/windows/win32/fileio/block-cloning) | Not measured |
| XFS and btrfs on Linux | [`FICLONE`](https://man7.org/linux/man-pages/man2/ioctl_ficlone.2.html) | Not measured |
| ext4 on Linux, NTFS on Windows | Not possible. The host copies the parts that have data | 690 ms on ext4, for a full disk |

A Linux worker keeps its images and disks on XFS or btrfs, and `afakt doctor` checks that (proposed). For an empty template the plain copy is quick too, because the template is nearly all holes.

**No host runs `mke2fs`.** macOS and Windows don't have it, and a formatted copy doesn't need it.

### The format of the file

| Hypervisor | Format |
| --- | --- |
| Apple's Virtualization framework, Cloud Hypervisor | The raw bytes of the disk. For Cloud Hypervisor, the supervisor says `image_type=raw`. Otherwise the hypervisor looks at the first bytes to guess the format, and a guest could write a header there that makes it open another file |
| Hyper-V | A [fixed virtual hard disk](https://learn.microsoft.com/en-us/windows/win32/vstor/about-vhd): the raw bytes, followed by 512 bytes with a description. The host adds them to a copy, and removes them before a park |

So a saved disk works on every hypervisor. In a test, workspaces moved between Firecracker and Hyper-V in both directions.

## Attaching

Linux gives names such as `/dev/vdb` in the order in which it finds disks, so a name says nothing about which disk it is. The host and the guest agree on something else:

| Hypervisor | At boot | Later | What identifies the disk later |
| --- | --- | --- | --- |
| Apple's Virtualization framework | Serial `afakt-ID` | [USB storage](https://developer.apple.com/documentation/virtualization/vzusbmassstoragedevice) | The place on the USB controller |
| Cloud Hypervisor | Serial `afakt-ID` | A new disk device | Serial `afakt-ID` |
| Hyper-V | Number on the SCSI controller | The same | The number |

- **At boot,** the kernel command line has the ID of each disk with its size in bytes.
- **Later,** the host attaches the disk and then says in a call which device to expect, with its role and its size. See [VM control API](vm-control-api.md).
- **The guest checks before it mounts:** the identity, the size, and whether the device is read-only as it should be. For a new disk made from a template, it also reads the ext4 header. The ID of the file system has to be the template's, and nobody may have mounted it yet. If something is off, the start fails.

That check protects against mistakes, such as a disk that another workload has already used. It doesn't protect against the host, which the guest has to trust anyway.

**How long it takes:** 53 ms on Hyper-V, at most 106 ms on Cloud Hypervisor, and 1.33 seconds on macOS. With four disks one after another, that's over 5 seconds on a Mac, as long as a whole boot. So on macOS the pool has no warm machines, and each workload boots with all its disks (proposed). The pages on [macOS](macos-vmm.md), [Linux](linux-vmm.md), and [Windows](windows-vmm.md) have the details.

**Hyper-V needs free places** on its controller from the start. A warm machine keeps four: for the workspace image, the workspace, the home folder, and scratch.

**Scratch in a warm machine:** containerd runs before the scratch disk arrives. The guest agent mounts the disk and only then lets containerd use the folder for snapshots. An add-on with data on scratch, such as Docker, starts after that too. See [Open questions](#open-questions).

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
| Apple's Virtualization framework | The [synchronization mode](https://developer.apple.com/documentation/virtualization/vzdiskimagesynchronizationmode) `full` (proposed). The mode `fsync` is faster, but leaves data in the cache of the drive |
| Hyper-V | Not checked |

**A clean save needs more than that:** all writers have to end, and the file systems have to be unmounted. The answer to a `shutdown` means that both happened. [VM init](vm-init.md) has the order.

## Park and resume

A park saves the workspace and home disks, and deletes everything else. [Workload lifecycle](lifecycle.md) has the steps and the states. This section has the part about disks.

**In the guest,** the call `workspace.park` does this:

1. Stop the containers, as in a shutdown.
2. Run `fstrim` on both disks, so that deleted files don't take up space. In a test on Linux, that cut the saved disks from 108.3 to 7.6 MB.
3. Write the new generation to `hydrated.json`, and sync.
4. Unmount the overlay, and then both disks. This has a limit of 30 seconds.
5. Answer with the generation.

**On the host,** the supervisor detaches both disks and destroys the virtual machine. After that, the worker packs them. The supervisor never reads what's in a disk.

### The stored format

The format is proposed as a whole. It has to be settled before the first release that parks, because changing it later means reading two formats.

![The worker cuts a disk into chunks of 4 MiB, compresses each one, and encrypts it with the key of the workspace. Groups of 16 chunks become one blob. A manifest lists the digest of each chunk, their number, and the size of the disk. It's encrypted with the generation. The blobs and the manifest go to the worker's cache and the server's registry. The server's record has the digest of the manifest.](./vm-disks-park.d2)

| Part | Value |
| --- | --- |
| Chunk | 4 MiB of the disk. Every chunk is stored, holes included, so nobody can turn a part into zeros by leaving it out |
| Compression | [Zstandard](https://datatracker.ietf.org/doc/html/rfc8878), each chunk by itself |
| Encryption | AES-256 in [Galois/Counter Mode](https://csrc.nist.gov/pubs/sp/800/38/d/final) (GCM), each chunk by itself |
| Nonce | The first 12 bytes of `HMAC-SHA256(k, ...)` over the workspace ID, the role of the disk, the number of the chunk, and the compressed chunk. The key `k` is derived from the data key, and isn't used for anything else |
| Associated data | Workspace ID, role, and number of the chunk |
| Blob | 16 chunks, so 64 MiB of the disk |
| Manifest, one for each disk and generation | The digest of each chunk, the number of chunks, and the size of the disk. Encrypted in the same way, with the workspace ID, the generation, and the role as associated data |
| Storage | One [OCI artifact](https://github.com/opencontainers/image-spec/blob/147f9c13cedb47a0c4d9a11a222961073d585877/manifest.md) for each disk, in the repository `sessions/WORKSPACE_ID` with the tag `gN` for generation N |
| Record in the database | The generation and the digest of each manifest |

- **The same content gives the same encrypted chunk.** A park therefore stores and sends only what changed. In a test, one working session changed 81 to 145 of 2,560 chunks. With blobs of 64 MiB, that's 162 to 286 MB instead of 1.5 GB.
- **What that reveals:** whoever can read the registry sees which parts of a disk changed between two parks. They can't see the contents.
- **Small independent chunks are also faster.** Packing was 3 to 10 times as fast as with a single stream, because all CPUs can work on it.
- **Workspace images aren't encrypted.** They only have what a build made from the repository, and are as private as the registry.

### The key

- **Each workspace has a data key of 256 bits.** The server makes it with the workspace. One key covers all generations of both disks.
- **The server keeps it encrypted,** with a key of its own that's in the keychain of the operating system.
- **A worker asks for it when it packs or unpacks.** It keeps the key in memory for that job only, and never puts it in a file, an argument, or the environment.
- **Releasing a workspace deletes the key.** All copies of its disks are then unreadable, also those that a registry still has.

That last point only holds if no copy of the key got onto a disk. A Go program can't erase all copies in its memory. So a worker that handles keys turns off core dumps, and refuses to start on a host with unencrypted swap, unless its configuration accepts that (proposed).

**Encryption by the host's own disk doesn't replace this.** [FileVault](https://support.apple.com/guide/security/volume-encryption-with-filevault-sec4c6dc1b6e/web), for example, protects the files on that host, but not the copy in a registry. It also doesn't notice when somebody swaps a disk for an older one.

**The disks of a running workload have no encryption from afakt.** The host's user account protects them, and the encryption of the host's disk if it's on. The hypervisor needs the plain contents in any case.

### Checks on a resume

1. The worker compares the digest of the artifact and of the manifest with the server's record.
2. It decrypts the manifest with the generation from the record. An older manifest fails here.
3. It checks each chunk against the manifest, decrypts it, and unpacks it into a new file.
4. It checks the number of chunks and the size of the disk.
5. In the guest, the generation in `hydrated.json` has to be the one that the host names.

A chunk from another disk or workspace, a missing chunk, a changed order, or a shorter disk fails at one of these steps. A copy that fails counts as missing. The worker then tries the server's registry, and after that the resume fails.

**Unpacking takes most of the time of a resume:** 1.4 to 3.2 seconds for a typical workspace with 4.6 GiB. The encryption adds up to 0.4 seconds.

### Cleaning up

- **A new generation replaces the old one,** once it's stored. Blobs that the new manifest still lists stay.
- **After packing, the worker deletes the plain files.** If it crashes before that, the next worker packs them again.
- **The cache deletes the disks that nobody used for the longest time first.** It never deletes a disk of a parked workspace that exists only there, or one that a workload is using.

## When something fails

| Failure | Result |
| --- | --- |
| The host can't make a disk | `create` fails and names the disk |
| A disk doesn't have the right identity, size, or header | The start fails. The host destroys the virtual machine, and doesn't use its disks again |
| Attaching fails | The same |
| An unmount fails during a park | The workload goes back to `idle`, and the worker tries again later |
| The worker dies while it packs | The plain files are still there, and the next worker continues |
| The host's disk breaks after a park, and no registry has a copy | The workspace is `lost` |
| The virtual machine loses its power | ext4 repairs itself from its journal at the next mount. Files that weren't synced can be missing |

## In the first iteration

A local workload has three disks: base, scratch, and work. [Storage in a local workload](../../../../explanation/workloads/storage.md) describes them.

- **The guest and the containers share the scratch disk.** Filling `/tmp` breaks the workload (tbhb-dev/afakt#646). The system disk is the first change after networking.
- **Both writable disks have 2 GiB,** and nobody can change that. `Resources.DiskBytes` in `internal/domain/workload/workload.go` has no effect.
- **The guest formats scratch at each boot,** after it has checked that the disk is empty. Templates come before larger sizes.
- **There's no home disk,** no workspace image, no attaching after the boot, and no parking.

## Open questions

The first five come from the proposal for [workload storage](../../../rfcs/0001-workload-storage/index.md), which also explains the alternatives. This page is written as if the answer to each were yes.

- **Does the guest get a system disk of its own?** Recommendation: yes. It's the only option that covers every way in which a container can fill a disk.
- **Do all sizes go into `resources.disks`, with `--disk NAME=SIZE`?** Recommendation: yes.
- **Do sizes round up to powers of two?** Recommendation: yes. Otherwise, each odd size needs a template of its own.
- **Are 32, 16, and 16 GiB good defaults for workspace, home, and scratch?** Recommendation: yes, until there are measurements. The number that counts is the largest home folder of a real project, doubled.
- **Does `create` refuse below 10 GiB of free space on the host?** Recommendation: yes. The number is a guess too.
- **Does the encrypted form of a chunk stay the same when its content does?** Recommendation: yes, as described. With random nonces, nobody could see which parts changed, but each park would send the whole disk.
- **Does a worker refuse to start with unencrypted swap?** Recommendation: yes, with a setting to accept it. A warning would come too late, because the key could already be on the disk.
- **Do warm machines with an add-on get their scratch disk at boot?** The services of an add-on start at boot, and need their folder on scratch. Recommendation: yes, in the default size, and a workload that asks for another size boots a machine of its own.
- **Can a worker keep the plain disks of a parked workspace for a quicker resume?** Recommendation: later, off by default, and only on an encrypted volume that can share blocks. It saves 1 to 3 seconds for a typical workspace.
- **What does a guest see when the host's disk is full, and which hypervisors pass on discards?** Recommendation: test both on each hypervisor before larger sizes are possible.
