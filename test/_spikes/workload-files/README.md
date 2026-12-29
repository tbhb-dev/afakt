<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trial: disk copies and output recovery on Cloud Hypervisor

This trial ran on December 29, 2026 with Cloud Hypervisor v55.0 on Linux 7.0 and `ext4`, as an ordinary user, with the guest image that `main` pins. It didn't use an agent, sign-in, or real service.

## Results

| Question | Answer | Experiment |
| --- | --- | --- |
| Can afakt copy a running machine's lasting disks as one set? | **Yes, with a freeze.** A byte copy keeps the machine frozen for 9 to 47 s. | `step1 freeze`: 28 of 28 copies were consistent. The controls failed: 0 of 10 without the freeze, and 0 of 8 with only a pause. |
| Can two machines start from one copy? | **Yes.** You have to renew parts of their identity. | `step2` |
| Can afakt read the output off a running machine? | **Yes, with a fault.** A file with a large hole fails the whole collection, and so do thousands of hard links. | `step3` |
| Can afakt read the output after a crash? | **Yes.** Each file that a program flushed with `fsync` had the right content. A renamed file can be missing if the program didn't flush its folder. | `crash`: 34 kills, 16 with the disk almost full |
| Does a hostile disk end in a clear answer? | **Yes, with a forced check** (`e2fsck -f`). The host never mounted a disk. | `hostile`: each run ended within 14 s. |

## Measurements

The lasting disks held 10.2 to 10.9 GiB of data. Other work ran on the host, and disk times changed with the amount of data that it still had to write.

| What | Result |
| --- | --- |
| Frozen for a sparse copy of each disk, with writers running | 8.6 to 47 s, median 26 (28 copies) |
| The copy alone, after a host sync, with no machine running | 9 to 45 s, median 25 (12 runs) |
| Frozen for a new empty layer on each disk (23 switches after the first one) | **0.43 to 0.86 s,** median 0.71 |
| Frozen for the first such switch, right after the host copied the disks | 8.8 s |
| Freeze to first command in two new machines, with new layers | 1.4 to 2.2 s |
| The same, with one sparse copy, and a layer for each machine | 22 to 47 s |
| The same, with a sparse copy for each machine | 69 to 114 s |
| Output of 1 MB: program end to received, and to unpacked in a second machine | 0.01 s and 1.0 s |
| Output of 100 MB | 0.30 s and 1.6 s |
| Output of 1 GB in one file | 2.5 s and 5.6 s |
| Output of 50,000 files (103 MB) | 0.91 s and 3.4 s |
| Kill to files received, for 10 MB to 1 GB, while other runs used the host | median 5.0 s, 0.9 to 16 |

Unpacked times include 0.6 to 1.0 s to start the second machine. Output times are medians of three runs.

## Disk copies on a Linux worker

**Add new layers, and don't copy the bytes.** From boot, the guest mounts each lasting disk through a `dm-linear` device, which the kernel on `main` provides. To copy:

1. Make an empty `qcow2` layer for each disk.
2. Freeze the file systems, with a time limit in the guest, and suspend the `dm` devices.
3. Remove each disk from the machine, add the new layer with the old disk as its backing file, and point the `dm` device at it.
4. Thaw. The old disks are now the copy, and each new machine gets an empty layer on top of them.

This works without root or a restart, and it runs with the launcher and sandbox on `main`. In the `layers` experiment, 24 of 24 such copies were consistent while the writers ran. Take care of these limits:

- **Limit the chain.** Cloud Hypervisor 55 refused an eleventh layer, and a new machine's own layer counts. Merging 8 layers (0.8 GiB) took 11 to 13 s beside the running machine. The machine then froze for 0.56 to 0.84 s to move to the flat disk.
- **Keep a way back.** By the time an add fails, the worker has removed the old disk. Adding the old disk again worked, and the writers went on.
- **Expect slower sequential reads.** For data in a backing file, they fell from 6 GB/s to between 1.2 and 2.1 GB/s. The runs didn't show a clear change in random reads, boot, or `git status`. Write times varied too much to compare.
- **Set the format of each disk.** A guest writes its raw disk, so always declare that disk as raw. Only a layer that afakt made can refer to a backing file.

A sparse copy doesn't switch disks, but each write waits for the whole copy. A layer without the guest's `dm` device needs a restart of the machine, because Cloud Hypervisor has no call that replaces a disk's file. `ext4` can't share data between copies, and the kernel on `main` lacks `dm-snapshot`.

## Frozen file systems

- A write waits in uninterruptible sleep and then succeeds. `SIGKILL` doesn't end the process until the thaw. Reads and `sync` work.
- A program's own time limit can fail to fire. An SQLite writer with a busy timeout of 1 s had no answer after 8 s.
- A freeze stays after its process exits. A guest limit of 3 s thawed after 3.0 s, and a lost session thawed it at once. With neither one, the guest didn't thaw during the 40 s of the test.
- Killing the supervisor stand-in ended the hypervisor in 110 ms.

## Starting from a copy

containerd started on the copied data. Both kinds of container came back with their changes after a new start. The kinds were a root folder, as `main` makes it, and a containerd snapshot. A change in one machine didn't show in the other machine, the source, or the copy. One machine pushed the source's commit to a stand-in bare repository on the host while the other machine ran `git fsck`.

**Renew these after a start from a copy:**

- The machine ID and the SSH host keys, which were the same in each machine.
- A daemon's PID file. Its number referred to a different process or to no process.
- A lock file such as `.git/index.lock`, which made `git add` fail.

File system UUIDs and container IDs are also the same in each machine, so code outside the guest must not treat a container ID as unique.

## Advice for the build

- Put the thaw's time limit in the guest, thaw when the session ends, and make the thaw's answer say whether the freeze held. If it didn't, throw the copy away.
- Leave named pipes, sockets, device files, and links out of the archive. Open each file without following links. A hard link goes into the archive again for each of its names.
- Check file sizes before sending. A file that claims 100 GB otherwise fails the whole collection at the receiver's limit, and so did 1,000 names of one 10 MiB file.
- Pause the containers while reading. Without the pause, one file arrived as a mix of up to 9 versions. With it, the file had 2, as it does at each single instant.
- A 1 GiB disk can't take a 1 GB file from a user who isn't root, because a fresh `ext4` leaves them 949 MB. On a full disk, a small file that the program wrote last arrived empty.
- Repair with `e2fsck -f -p`, and fail on exit status 4 or higher. Without `-f`, the check passed damaged disks. In 12 of 38 runs, only part of the files then arrived, and the sender's count of unreadable entries was the one sign.
- `e2fsck -f -p` refuses most damage, so no files arrive. `e2fsck -fy` gets files back and drops what it can't repair, so mark such output as damaged.
- Flush the file and its folder. In 9 of 34 crashes, the last file that a program renamed without flushing the folder was missing.

## Open questions

The trial didn't cover these:

- Other hypervisors, XFS on a real disk, or saved memory.
- A real agent, sign-in, GitHub push, or signature.
- Docker's data, which the guest image on `main` doesn't have.
- **A power loss of the host.** When a hypervisor exits, the host still has the written data in its cache, so the runs can't show that `fsync` reaches the disk.
- A `vhost-user` block server, or a snapshot and restore of the machine, as other ways to switch layers.
- Larger disks, heavier writes, and a full host disk.

## Setup

- The image was `ghcr.io/tbhb-dev/afakt-vm-base-amd64@sha256:be582c82f61c7eb622c65b279e72951c5b3069f593e9f3868a6ea50c57b6b748`, with a verified signature: kernel `165642a3…` (7.3.11), base `eed15346…`, initrd `6900a545…`, containerd 2.3.9, and runc 1.6.1.
- The host ran `cloud-hypervisor` `ce7133bf…`, `ch-remote` `2a77651c…`, and `afakt-workload` built at `a3206fd42`. The builds used Go 1.27.5 and the vendored modules, and `mke2fs` 1.47.2 formatted the disks.
- The trial differs from afakt in its own `/init` and guest program, and it used the base image as the container's image. It added `id=`, `quiet`, and `afakt.packs=none` to the driver's arguments, and ran in a transient user scope with a memory limit.
- The trial's programs and raw results aren't part of this repository.
