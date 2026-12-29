---
type: Architecture
title: Suspend and resume
description: What afakt saves when nobody uses a workspace, where and how encrypted it keeps it, disk generations, where a resume may run, and what a suspend loses.
x-afakt-id: 01mayhcxm2ffrt4qdggk86nhwv
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-28T14:38:15Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.358
      model: anthropic:claude-opus-5-5
      at: "2026-12-28T14:38:15Z"
tags: [afakt, workspaces, architecture]
sidebar: {order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/one-resume.yaml
    - ../../../../../../requirements/worker/resume-with-files.yaml
    - ../../../../../../requirements/worker/disks-until-saved.yaml
    - ../../../../../../requirements/server/suspend-unused-workspace.yaml
    - ../../../../../../requirements/worker/encrypt-before-leaving.yaml
    - ../../../../../../requirements/worker/check-stored-copy.yaml
    - ../../../../../../requirements/server/delete-workspace-key.yaml
    - ../../../../../../constraints/aes-gcm-unique-nonce.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Suspend and resume

**None of this page is in [the first part](index.md#the-first-part).** A build there is one launch, and its change leaves as a patch. Suspend and resume wait for workspaces with an ID, the home disk, and a final stored format.

An `exited` workload doesn't use memory, but its disks take up space on one host, and only that host can start it. Suspending the workspace packs and stores the files, then terminates the workload. Resuming creates a new workload on the same workspace, which can happen days later and on another host. As with a suspended Kubernetes [Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/#suspending-a-job), what ran is gone, and nothing keeps its memory. Here, though, the files stay. [Workspace architecture](index.md#life-of-a-workspace) has the states of the workspace.

## Auto-suspend delay

**afakt suspends a workspace 5 minutes after the last use of its workload.** This time is the auto-suspend delay. It depends on the workload:

| Workload | What happens after 5 minutes |
| --- | --- |
| `exited`, if it's of the type `empty`, or if whoever created it asked for a suspend, as the agents layer does for each launch (proposed) | The server suspends the workspace |
| `running`, and its main container has `hold` | The supervisor stops the workload first, as with `stop`. Then the server suspends the workspace |
| Any other that's `exited` | Nothing. A person may want to `start` it again, with everything on its scratch disk. Only the lease ends it |
| With a main process that runs, or paused | Nothing |

- **A command from `exec` or `shell` is a use** (proposed), even after a disconnect. Another use is an [editor](../workloads/network-ingress.md#end-of-the-editor) that somebody has open. Each delays the stop for as long as it's there, leaving only the `ttl` to end the workload.
- **The supervisor measures the time while the virtual machine runs,** because it knows which commands run. It refuses new ones from the moment when it stops the workload. The server measures the time when the workload is `exited` (proposed).
- **With `--local`,** nothing suspends, because there's no workspace resource. The `idle_timeout` is the only limit of that kind.

## Suspend

A suspend starts when the virtual machine is gone. The guest saved the disks at the [end of the workload](../workloads/lifecycle.md#exit) and raised their generation then, so the rest is work for the host:

| Step | Workspace | Workload |
| --- | --- | --- |
| 1. The server stops new launches and starts, in one transaction | `attached` to `suspending` | `exited` to `terminating` |
| 2. The worker compresses, encrypts, and stores the disks | | |
| 3. The server records the stored copies, with their generation | `suspending` to `suspended` | `terminating` to `terminated` |
| 4. The worker deletes all disks of the workload | | |

- **The guest has no part in it.** Its work was done when the workload ended: the [shutdown](../workloads/vm-init.md#shutdown) runs `fstrim`, writes the new generation to `hydrated.json` and unmounts the disks. `fstrim` matters here, because deleted files then don't take up space in the copy. In a test on Linux, it took 36 ms and cut the saved disks from 108.3 to 7.6 MB.
- **On the host,** the worker takes the lock of the workload's folder and packs both disks. By then, the virtual machine and its supervisor have ended. The worker never reads the file system in a disk.
- **A suspend can't fail halfway and leave a workload without its disks.** If the worker crashes, the plain disks are still there, and the next worker repeats step 2 (proposed).
- **Nothing has to mount a disk again,** because no guest takes part. A disk that the guest couldn't unmount shows at the end of the workload already, and not here.
- **afakt doesn't suspend by itself after a save that isn't confirmed** (proposed), because the disks may need a repair. A new `start` repairs them, and the next end confirms the save. If the lease ends first, the workspace is `lost`.
- **A `delete` without `--discard` is a suspend** too. [Termination](../workloads/lifecycle.md#termination) has the steps on the workload's side.

### Disk generation

The disk generation is a counter on the workspace, which goes up by one at each confirmed save, and so at each end of a workload. `hydrated.json` on the workspace disk has the number too. The guest compares the two at the next boot, and refuses an old copy of a disk. The counter has nothing to do with the lease generation of the workload.

- **The server records the generation at each confirmed save** (proposed), and not only at a suspend. A `start` of an `exited` workload then also finds an older disk.
- **afakt keeps the stored disks of the last suspend** until the next one replaces them.

## Resume

1. In one transaction, the server moves the workspace from `suspended` to `resuming` and creates a workload with a new ID. Like any other, it's `waiting` until a worker claims it.
2. The [scheduler](../workloads/scheduling.md) reserves room on a worker with the same CPU architecture. That worker uses its own copy of the disks, or fetches them from the server's registry. It checks them against the record, and only then claims the workload and decrypts them. In the first version, a worker that has a copy isn't preferred.
3. It takes a virtual machine from the warm pool, which has had its scratch disk since boot (proposed). The supervisor attaches a copy of the two disks, and the workspace image if the workspace has one. If none fits, the supervisor boots one with them. The digest of the workspace image is the one from before the suspend, never a newer one, because the saved files only make sense on top of it.
4. Once it has mounted the disks, the guest compares the generation with the one in `hydrated.json`, before any container starts. It doesn't run the setup script again.
5. Once the add-ons are ready, the proxy has the guest agent create the containers from the stored spec (proposed).
6. As after a `start`, the proxy runs the reconcile loop (proposed). Init containers run again, because the virtual machine is new.
7. Now the server records the workspace as `attached`, and the workload as `running`. A workload without a command waits, as with `start --hold` (proposed).

The database allows one live workload for each workspace. If two people resume the same one, the second gets `workload-busy`.

| Failure | Result |
| --- | --- |
| Something fails before step 7 | afakt terminates the new workload. The workspace is `suspended` again, at the same generation. The stored disks haven't changed, because the guest had a copy (proposed) |
| None of the workers and no registry has the disks | The workspace is `lost` |
| No worker has the right architecture | The error is `platform-mismatch`, and the workspace is still `suspended` |

**Unpacking takes most of the time of a resume:** 1.4 to 3.2 seconds for a typical workspace with 4.6 GiB. The encryption adds up to 0.4 seconds.

### Hosts for a resume

- **On any worker with the same CPU architecture.** Programs in the workspace and the home folder only run on that one.
- **On any hypervisor.** The stored disk is plain ext4. [The format of the file](../workloads/vm-disks.md#the-format-of-the-file) says why.
- **With the current set of VM images.** A resumed workload is a new workload. Nothing of the workspace depends on the version of the guest.
- **With the same container images** as before, by their digests, and the same workspace image if there is one.

## Files after a suspend

| Path | Disk | `exited`, then `start` | Suspend and resume | `delete` |
| --- | --- | --- | --- | --- |
| `/workspace`, `/output` | Workspace | Kept | Kept | Kept without `--discard` |
| The home folder | Home | Kept, but [new for each launch](../agents/spec/later-launches.md#home-folder) of an agent | Kept, but new for each launch of an agent | Kept without `--discard` |
| Scratch volumes | Scratch | Kept | Start again from the image | Gone |
| `/tmp`, `/var/tmp` | Scratch | Kept | Empty | Gone |
| Changes to a container's root, such as an installed package | Scratch | Kept | Gone | Gone |
| Docker's images and containers | Scratch | Kept, but the containers have stopped | Gone | Gone |
| `/input`, `/context` | System | Kept until the next launch replaces them | Gone | Gone |
| Logs of commands from `exec` | System | Gone (proposed) | Gone | Gone |
| `/run`, `/dev/shm`, and processes | Memory | Gone | Gone | Gone |
| Logs of main processes | On the host | Kept | Kept for a while | Kept for a while |

A restart of one container in a running virtual machine keeps all this except `/run`, `/dev/shm`, and the processes of that container. With `--local`, there's no workspace resource, and `delete` removes all files.

Caches that a program needs after a resume go in the workspace. Without an agent, the home folder works too. For a project that sends more than 2 GiB at each suspend, a [scratch volume](../workloads/container-filesystem.md#scratch-volumes) can take that folder instead, as [Measurements for the defaults](../workloads/vm-disks.md#measurements-for-the-defaults) proposes.

## The stored format

This whole format is a proposal. Before people keep files in suspended workspaces, the format must be final. afakt reads only one format, and changing it makes the saved disks unreadable.

![The worker cuts a disk into chunks of 4 MiB. It compresses and then encrypts each chunk with the key of the workspace. Groups of 16 chunks become one blob. A manifest lists the digest of each chunk, their number, and the size of the disk. It's encrypted with the generation. The blobs and the manifest go to the worker's cache and the server's registry. The server's record has the digest of the manifest.](./stored-format.d2)

| Part | Value |
| --- | --- |
| Chunk | 4 MiB of the disk. The worker stores each chunk, holes included, so nobody can turn a part into zeros by leaving it out |
| Compression | [`zstd`](https://datatracker.ietf.org/doc/html/rfc8878), each chunk by itself |
| Encryption | AES-256 in [Galois/Counter Mode](https://csrc.nist.gov/pubs/sp/800/38/d/final) (GCM), each chunk by itself |
| Keys | The [HMAC-based key derivation function](https://www.rfc-editor.org/rfc/rfc5869) makes the key for AES-GCM and the key `k` for the nonces from the data key. Neither serves any other purpose |
| Nonce | The first 12 bytes of `HMAC-SHA256(k, ...)` over the associated data and the compressed chunk |
| Associated data | Workspace ID, role, and number of the chunk |
| Blob | 16 chunks, so 64 MiB of the disk |
| Manifest (one per disk per generation) | The digest of each chunk, the number of chunks, and the size of the disk. Encrypted in the same way, with the workspace ID, the generation, and the role as associated data. Its nonce covers the generation too |
| Storage | One [OCI artifact](https://github.com/opencontainers/image-spec/blob/147f9c13cedb47a0c4d9a11a222961073d585877/manifest.md) for each disk, in the repository `workspace-disks/WORKSPACE_ID`. Its tag has the role and the generation, such as `home-g7`, because a tag points to one manifest |
| Record in the database | The generation and the digest of each manifest |

- **The same content gives the same encrypted chunk.** When afakt suspends a workspace again, it stores and sends only what changed. In a test, one working session changed 81 to 145 of 2,560 chunks. With blobs of 64 MiB, that's 162 to 286 MB instead of 1.5 GB.
- **A nonce repeats only for the same message.** It covers the plaintext and the whole associated data. Encryptions with the same nonce then have the same input, and give the same result. The [constraint on GCM](../../../../../../constraints/aes-gcm-unique-nonce.yaml) is about a repeated nonce for other input. Without the generation, the nonce of a manifest would repeat in a later generation with equal content. The associated data would differ, and that's enough to forge a manifest.
- **A collision of two nonces is unlikely enough.** For two different inputs, 96 bits of HMAC collide with a chance of about n² in 2⁹⁷ after n encryptions under one key. For up to 2³² encryptions, that stays below the 2⁻³² that the National Institute of Standards and Technology (NIST) allows.

**What the holder of the stored copies learns.** A registry, a worker's cache, or anybody with a copy of them sees equal chunks only at the same place, in the same disk of the same workspace. From that, they can learn:

- which chunks changed between two generations, so which parts of the disk the work touched and how much,
- the size of each compressed chunk, so how full each part of the disk is, and where it's empty,
- when a chunk returns to an earlier content, such as after a revert,
- the size of the disk, from the number of chunks, and the times of the suspends.

They can't learn the content, or compare chunks of two workspaces or of two places. Both keys come from the data key, so nobody without it can test a guess about the content either. With random nonces, the copies would also hide which parts changed, but each suspend would send the whole disk.

- **Small independent chunks are also faster.** Packing was 3 to 10 times as fast as with one stream, because all CPUs can work on it.
- **Workspace images aren't encrypted.** They only have what a build made from the repository, and are as private as the registry.

### The key

- **Each workspace has a data key of 256 bits.** The server makes it with the workspace. Both disks use that one key throughout their generations.
- **The server keeps it encrypted,** with a key of its own in its [secret store](../secrets/stores.md): the system's keychain, or encrypted files on a Linux server.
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
5. In the guest, the generation in `hydrated.json` has to be the one that the host names.

A chunk from another disk or workspace, a missing chunk, a changed order, or a shorter disk fails at one of these steps. A copy that fails counts as missing. The worker then tries the server's registry, and after that the resume fails.

### Cleaning up

- **A new generation replaces the old one,** once it's stored. Blobs that the new manifest still lists stay.
- **After packing, the worker deletes the plain files.** If it crashes before that, the next worker packs them again.
- **The cache deletes the disks that nobody used for the longest time first.** It never deletes a disk of a suspended workspace that exists only there, or one that a workload is using.
- **The stored disks stay until somebody deletes the workspace** (proposed). A limit can come later, once there are numbers on their sizes.

## When something fails

| Failure | Result |
| --- | --- |
| The worker stops while packing | The plain files are still there, and the next worker continues |
| A stored copy fails a check | The worker tries the server's registry. If that copy fails too, the resume fails, and the workspace stays `suspended` |
| The host's disk breaks after a suspend and before any resume, and no registry has a copy | The workspace is `lost` |
| Somebody deleted the workspace image under a suspended workspace | The workspace can't resume. The registry keeps each image that a workspace started from, to prevent that |
| The server can't open [its keychain](../../faults/keychain-locked.md) | Suspends and resumes wait. The disks stay on the host |

## Later

- **Plain disks in the cache for a quicker resume.** A worker could keep the unpacked disks of a suspended workspace, and copy them for a resume on the same host. It saves 1 to 3 seconds for a typical workspace. Only on a volume with encryption that can share blocks, and off by default.

## Tests that have to pass

- Save a disk, and then swap, leave out, reorder, or cut its chunks, or offer an older generation. The resume fails each time.
- Suspend a workspace, change one file, and suspend it again. The second suspend stores only the changed blobs.
- Resume a workspace on another hypervisor, and on another host with the same CPU architecture.
- Delete a workspace, and then try to unpack a copy that a registry still has. It fails, because the server has deleted the key.
- A worker that handles keys has no core dumps, and refuses a host with unencrypted swap, unless its configuration accepts that.
