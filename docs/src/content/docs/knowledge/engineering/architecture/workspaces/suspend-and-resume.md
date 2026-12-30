---
type: Architecture
title: The stored format of disks
description: How afakt cuts, compresses, and encrypts the stored copies of a workload's disks, what their holder learns, the checks before a disk is attached, and what can fail.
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

# The stored format of disks

A workload's disks leave their virtual machine as encrypted copies, which the worker and the server keep. [Stored copies](../workloads/storage.md#stored-copies) says which disks have one and when the worker makes it. The stages of an [idle conversation](../workloads/instances.md#idle-conversations) say when the worker saves a machine's memory too. This page has the format of the copies.

## The stored format

This whole format is a proposal. Before people keep files in stored copies, the format must be final. afakt reads only one format, and changing it makes the saved disks unreadable.

![The worker cuts a disk into chunks of 4 MiB. It compresses and then encrypts each chunk with the data key of the disk. Groups of 16 chunks become one blob. A manifest lists the digest of each chunk, their number, and the size of the disk. It's encrypted with the version of the disk. The blobs and the manifest go to the worker's cache and the server's registry. The server's record has the digest of the manifest.](./stored-format.d2)

| Part | Value |
| --- | --- |
| Chunk | 4 MiB of the disk. The worker stores each chunk, holes included, so nobody can turn a part into zeros by leaving it out |
| Compression | [`zstd`](https://datatracker.ietf.org/doc/html/rfc8878), each chunk by itself |
| Encryption | AES-256 in [Galois/Counter Mode](https://csrc.nist.gov/pubs/sp/800/38/d/final) (GCM), each chunk by itself |
| Keys | The [HMAC-based key derivation function](https://www.rfc-editor.org/rfc/rfc5869) makes the key for AES-GCM and the key `k` for the nonces from the data key. Neither serves any other purpose |
| Nonce | The first 12 bytes of `HMAC-SHA256(k, ...)` over the associated data and the compressed chunk |
| Associated data | Disk ID, role, and number of the chunk |
| Blob | 16 chunks, so 64 MiB of the disk |
| Manifest (one per disk per version) | The digest of each chunk, the number of chunks, and the size of the disk. Encrypted in the same way, with the disk ID, the version, and the role as associated data. Its nonce covers the version too |
| Storage | One [OCI artifact](https://github.com/opencontainers/image-spec/blob/147f9c13cedb47a0c4d9a11a222961073d585877/manifest.md) for each disk, in the repository `workspace-disks/DISK_ID`. Its tag has the role and the version, such as `home-g7`, because a tag points to one manifest |
| Record in the database | The version and the digest of each manifest |

- **The same content gives the same encrypted chunk.** When afakt stores a disk again, it stores and sends only what changed. In a test, one working session changed 81 to 145 of 2,560 chunks. With blobs of 64 MiB, that's 162 to 286 MB instead of 1.5 GB.
- **A nonce repeats only for the same message.** It covers the plaintext and the whole associated data. Encryptions with the same nonce then have the same input, and give the same result. The [constraint on GCM](../../../../../../constraints/aes-gcm-unique-nonce.yaml) is about a repeated nonce for other input. Without the version, the nonce of a manifest would repeat in a later version with equal content. The associated data would differ, and that's enough to forge a manifest.
- **A collision of two nonces is unlikely enough.** For two different inputs, 96 bits of HMAC collide with a chance of about n² in 2⁹⁷ after n encryptions under one key. For up to 2³² encryptions, that stays below the 2⁻³² that the National Institute of Standards and Technology (NIST) allows.

**What the holder of the stored copies learns.** A registry, a worker's cache, or anybody with a copy of them sees equal chunks only at the same place, in the same disk. From that, they can learn:

- which chunks changed between two versions, so which parts of the disk the work touched and how much,
- the size of each compressed chunk, so how full each part of the disk is, and where it's empty,
- when a chunk returns to an earlier content, such as after a revert,
- the size of the disk, from the number of chunks, and the times of the saves.

They can't learn the content, or compare chunks of two disks or of two places. Both keys come from the data key, so nobody without it can test a guess about the content either. With random nonces, the copies would also hide which parts changed, but each save would send the whole disk.

- **Small independent chunks are also faster.** Packing was 3 to 10 times as fast as with one stream, because all CPUs can work on it.
- **Workspace images aren't encrypted.** They only have what a build made from the repository, and are as private as the registry.

### The key

- **Each lasting disk has a data key of 256 bits.** The server makes it with the disk, which uses that one key throughout its versions.
- **The server keeps it encrypted,** with a key of its own in its [secret store](../secrets/stores.md): the system's keychain, or encrypted files on a Linux server.
- **A worker requests it for packing or unpacking.** It keeps the key in memory for that job only, and never puts it in a file, an argument, or the environment.
- **Deleting a workload deletes the keys of its disks.** All copies of these disks are then unreadable, also those that a registry still has.

That last point only holds if no copy of the key got onto a disk. A Go program can't erase all copies in its memory. To reduce that risk, a worker that handles keys turns off core dumps, and refuses to start on a host with unencrypted swap, unless its configuration accepts that (proposed).

**Encryption by the host's own disk doesn't replace this.** [FileVault](https://support.apple.com/guide/security/volume-encryption-with-filevault-sec4c6dc1b6e/web) protects the files on that host, but not the copy in a registry. It also doesn't notice when somebody swaps a disk for an older one.

**The disks of a running workload have no encryption from afakt.** The host's user account protects them, and the encryption of the host's disk if it's on. The hypervisor needs the plain contents in any case.

### Checks before attaching a disk

1. The worker compares the digest of the artifact and of the manifest with the server's record.
2. Next, it decrypts the manifest with the version from the record. An older manifest fails here.
3. Each chunk has to match the manifest before the worker decrypts and unpacks it into a new file.
4. It checks the number of chunks and the size of the disk.
5. In the guest, the version in `hydrated.json` has to be the one that the host names.

A chunk from another disk, a missing chunk, a changed order, or a shorter disk fails at one of these steps. A copy that fails counts as missing. The worker then tries the server's registry, and after that the start of the instance fails.

### Cleaning up

- **A new version replaces the old one,** once it's stored. Blobs that the new manifest still lists stay.
- **[Deletion by age](../workloads/storage.md#deletion-by-age)** says how long the copies stay, and which ones a worker without room deletes first.

## Measurements

- **[`fstrim`](../workloads/vm-init.md#shutdown) before a save matters,** because deleted files then don't take up space in the copy. In a test on Linux, it took 36 ms and cut the saved disks from 108.3 to 7.6 MB.
- **Unpacking takes most of the time of a start from a stored copy:** 1.4 to 3.2 seconds for a typical workspace with 4.6 GiB. The encryption adds up to 0.4 seconds.

## When something fails

| Failure | Result |
| --- | --- |
| The worker stops while packing | The plain files are still there, and the next worker continues |
| A stored copy fails a check | The worker tries the server's registry. If that copy fails too, the instance doesn't start |
| The server can't open [its keychain](../../faults/keychain-locked.md) | Saves of disks and starts from stored copies wait. The disks stay on the host |

## Later

- **Plain disks in the cache for a quicker start.** A worker could keep the unpacked disks of a workload, and copy them for its next instance on the same host. It saves 1 to 3 seconds for a typical workspace. Only on a volume with encryption that can share blocks, and off by default.

## Tests that have to pass

- Save a disk, and then swap, leave out, reorder, or cut its chunks, or offer an older version. The start of an instance fails each time.
- Store the disks of a workload, change one file, and store them again. The second time stores only the changed blobs.
- Start the next instance from stored copies on another hypervisor, and on another host with the same CPU architecture.
- Delete a workload, and then try to unpack a copy that a registry still has. It fails, because the server has deleted the key.
- A worker that handles keys has no core dumps, and refuses a host with unencrypted swap, unless its configuration accepts that.
