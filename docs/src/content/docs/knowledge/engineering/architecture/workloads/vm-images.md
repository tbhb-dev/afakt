---
type: Architecture
title: VM images
description: What a virtual machine boots from, and how afakt builds, signs, tests, publishes, and updates it.
x-afakt-id: 01mag7azsbf1rar0amw9aae3c3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      surface: sdk-cli
      session: sha-256-64:40fe36395eecdd5b
      at: "2026-12-24T13:20:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 8}
x-afakt-paths:
  - internal/adapter/outbound/vmimage/
  - internal/adapter/outbound/imagecache/
  - internal/modules/workloads/internal/adapters/vmimage/
  - internal/modules/workloads/internal/adapters/imagecache/
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/image-space-limit.yaml
    - ../../../../../../requirements/command-line-tool/vmimage-command/vmimage-delete-used.yaml
    - ../../../../../../requirements/command-line-tool/vmimage-command/vmimage-list.yaml
    - ../../../../../../requirements/command-line-tool/vmimage-command/vmimage-prune.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/choose-vm-image.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/create-offline.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/image-digest.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/image-signature.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/no-vm-image-that-fits.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/offline-flag.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/pinned-vm-image.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/stalled-download.yaml
    - ../../../../../../constraints/landlock-versions.yaml
    - ../../../../../../constraints/linux-one-vsock-driver.yaml
    - ../../../../../../constraints/macos-disk-while-running.yaml
    - ../../../../../../constraints/windows-vm-file-access.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM images

A **VM image** is everything that a workload's virtual machine needs to boot. It includes a Linux kernel, an initial RAM disk (initrd), and a read-only disk with the guest's programs. afakt builds these files itself to give each workload a known starting point on every kind of host.

It isn't a container image. A [container image](container-images.md) has the tools for the work, and anybody can make one. The VM image is the layer below it. Only afakt publishes it, and a spec can't ask for another one.

- **It decides what the guest can do.** Networking, [Landlock](container-hardening.md), and [process identity](process-identity.md) all need features that a ready-made kernel often doesn't have.
- **It has to be the right one.** Somebody who can change the kernel or the base controls all containers of each workload that boots from it. To prevent that, afakt signs the images and the host checks them.
- **It changes on its own schedule.** An installed afakt keeps the image that its tests used, whatever comes out later. A fix in the kernel gets to a person's machine with an update of afakt.

[Workload model](model.md) defines the other terms on this page.

![CI builds the files without keys or network. A separate step signs the kernel modules. CI boots the result and publishes a signed set to the registry. A host downloads the set into its cache, and checks the signature and the digests. For each workload, afakt-workload takes the kernel and the initrd from the cache and adds the workload's own archive. The virtual machine also gets the base as a read-only disk.](./vm-images.d2)

## Parts

| File | Contents | Size |
| --- | --- | --- |
| `kernel` | Linux, built by afakt | Not limited yet |
| `initrd` | BusyBox, `kmod`, the kernel modules, and `/init` (the script for finding and mounting disks) | Not limited yet |
| `base.erofs` | Alpine Linux with containerd, `runc`, Git, and s6 | At most 100 MB on both CPU types. A test build had 79.1 MB on arm64 and 82.1 MB on amd64 |
| `docker.erofs` | The disk of the Docker [add-on](add-ons.md) | 93.7 MB on arm64, 100.7 MB on amd64 |
| The toolbox's disk (proposed) | The programs for [`afakt workload debug`](command-execution.md#debug-containers) | Not measured |
| Disk templates | Empty ext4 file systems. See [VM disks](vm-disks.md) | Nearly nothing, compressed |

**The image leaves out the guest agent on purpose.** It also leaves out the launcher and `catatonit`, which go into containers. The host supplies these programs. See [Files from the host](#files-from-the-host).

### Sources of a guest's files

The VM image is only one of the sources. The others change at other times, and come from other parts of afakt:

| What | Comes from | Changes when |
| --- | --- | --- |
| Kernel, initrd, base with s6 and containerd, add-ons, the toolbox, disk templates | The VM image | afakt publishes a new one |
| `afakt-guest-agent`, `afakt-launch`, `catatonit` | The installed afakt | Somebody updates afakt |
| The files of a container, with the agents | A [container image](container-images.md) | The spec refers to another one |
| A [toolchain snapshot](container-filesystem.md#image-volumes) | The worker, which builds it from the project's lock file | The lock file changes |
| System disks | Copies of a template | Each instance gets a new one |
| Scratch, workspace, home, volume, and output disks | Copies of templates at first, and then the workload | They [stay with the workload](instances.md#what-survives) until it's deleted |

### Targets

A **target** is a kind of host. There's one kernel for each:

| Target | Hypervisor | Kernel file | Disks | Socket | Console |
| --- | --- | --- | --- | --- | --- |
| `vz-arm64` | [Apple's Virtualization framework](macos-vmm.md) | `Image` | `virtio`, found by serial | `virtio` | `hvc0` |
| `virtio-amd64` | [Cloud Hypervisor](linux-vmm.md) | `vmlinux`, uncompressed, with a `PVH` entry | `virtio`, found by serial | `virtio` | `ttyS0` |
| `hyperv-amd64` | [Hyper-V](windows-vmm.md) | `vmlinux`, uncompressed | SCSI, found by position | `hv_sock` | `ttyS0` |

- **Each amd64 target has its own kernel.** Linux lets one driver carry connections from a guest to its host. With the drivers for `virtio` and Hyper-V both built in, the `virtio` driver takes that place, and `hv_sock` can't register. In a test, a setting on the kernel's command line got around that. With two kernels, nobody can forget the setting, and neither kernel has drivers that it doesn't need.
- **The base is the same file for both amd64 targets.** The initrd isn't, because modules belong to one kernel.
- **afakt only has targets that it can test.** For that reason, there's none for Linux or Windows on arm64. No available runner in CI can boot them.
- **On macOS, a disk that arrives after the boot is a USB device.** `vz-arm64` needs the drivers for that, which it doesn't have yet. See [VM disks](vm-disks.md).
- **For any other kind of host,** `create` reports that afakt has no VM image.

## Kernel

afakt builds its own kernel from [kernel.org](https://www.kernel.org/), version 7.3.11, for two reasons:

- **afakt's own kernel needs version 10 or later of Landlock's interface, the ABI.** Tasks start from [version 6 on](container-hardening.md#kernel-versions), but with gaps. Older versions can't control UDP or sockets with a path, such as Docker's. Debian's 6.12 has ABI 6, and 6.18 has ABI 7, so the ready-made kernels that were an option don't fit.
- **The networking and the process identity need options** that ready-made small kernels leave out, such as BPF Type Format (BTF), the BPF security module, and the `dummy` interface.

The price is that afakt has to follow the security fixes of the stable series itself. See [Schedule](#schedule).

### Configuration

The build starts with everything off (`allnoconfig`), and turns on what's listed. The files are in `images/kernel`:

| File | Contents |
| --- | --- |
| `common.config` | Options for all targets. A comment above each one gives the reason |
| `amd64.config` | Options for both amd64 targets |
| `TARGET.config` | Options for one target: its bus, disks, socket, console, and clock |
| `PACK.config`, `PACK.modules` | Options and modules of one [pack](#modules) |

These options put the designs on other pages into effect. A change to one is a change to that design:

| Area | Setting | Reason |
| --- | --- | --- |
| Containers | Namespaces, cgroup v2, and `SECCOMP_FILTER` | What `runc` needs for a container |
| Connection to the host | `VIRTIO_VSOCKETS` or `HYPERV_VSOCKETS`, never both | See [Targets](#targets) |
| Cloud Hypervisor | `PVH` and `HOTPLUG_PCI_ACPI`, in `virtio-amd64` | It only starts a kernel with a `PVH` entry, and it announces new disks through ACPI |
| Security modules | `landlock,yama,bpf` | [Container hardening](container-hardening.md) |
| Terminals | `LEGACY_TIOCSTI` off | A program can't type into its terminal on behalf of the user |
| Multipath TCP | `MPTCP` off | Its sockets got around Landlock's rules for TCP on Linux 6.12 |
| Raw packets | `PACKET` off | These sockets got around the capture of traffic. Docker works without them |
| BPF | On, but not for users without rights | [Process identity](process-identity.md) |
| Type information | `DEBUG_INFO_BTF` on | One BPF program fits every kernel. See [BPF Type Format](https://docs.kernel.org/bpf/btf.html) |
| Network | `nftables` with TPROXY, `dummy`, `TUN`, and policy routing | [Network egress](network-egress.md) |
| File systems | EROFS with LZ4, ext4, and overlay | [VM disks](vm-disks.md) |
| Device mapper | `DM_VERITY` and `DM_INIT` built in | [Integrity while it runs](#integrity-while-it-runs) |
| Modules | Only signed ones, and no unloading | [Modules](#modules) |
| Kernel faults | `PANIC_ON_OOPS` on | Print the crash trace and end the boot with `panic=1` |
| CPU bugs | All countermeasures on | `allnoconfig` would turn them off |
| Large pages | `TRANSPARENT_HUGEPAGE` off | They raise the memory that an idle guest uses |

**A test compares the finished configuration with the request.** Linux drops an option without an error if something that it depends on is missing.

**Windows has one exception.** A workload with a GPU there uses the kernel of Microsoft's Windows Subsystem for Linux, because the driver `dxgkrnl` isn't in the kernel from kernel.org. That kernel has Landlock ABI 7. It isn't in the set until afakt supports GPUs (proposed).

### Modules

The guest kernel doesn't have Filesystem in Userspace (FUSE). A container doesn't get the device `/dev/fuse` and can't mount such file systems ([Devices and terminals](container-hardening.md#devices-and-terminals)). Features that only some workloads use are modules in these packs, and a workload without a pack doesn't load any:

| Pack | Modules | Targets |
| --- | --- | --- |
| `docker` | Bridges, `veth`, NAT, connection tracking, and what `dockerd` loads for its rules | All |
| `gpu` | `virtio_gpu` | `vz-arm64` |
| `kvm` | KVM, for virtual machines in the guest | The amd64 ones |

- **The `docker` pack isn't only for Docker.** Containers of a test suite need bridges too.
- **The kernel or the pack has to have everything that `dockerd` loads.** In a test on another kernel, version 29.10 loaded these modules at its start: `bridge`, `llc`, `stp`, `nf_conntrack`, `nf_defrag_ipv4`, `nf_defrag_ipv6`, `nf_nat`, `nf_tables`, `nfnetlink`, `nft_chain_nat`, `nft_compat`, `x_tables`, `xt_MASQUERADE`, `xt_addrtype`, `xt_conntrack`, `xt_set`, `ip_set`, `xfrm_algo`, `xfrm_user`, and two for CRC32C checksums.
- **The KVM modules load only if the virtual CPU offers the feature.** [VM hardening](vm-hardening.md) says why the host shouldn't offer it.
- **Each boot verifies every pack and then loads the packs that the host names.** If the host omits the option, the guest loads every pack. An unknown pack or a list that mixes `none` with a pack stops the boot.
- **The guest sets [`kernel.modules_disabled`](https://docs.kernel.org/admin-guide/sysctl/kernel.html) to 1 after processing the pack selection.** After that, nobody can load another module until the machine ends, not even root. `/init` checks that the kernel denies a module insertion from `/dev/null` with `EPERM`.
- **The kernel only accepts signed modules,** through [`MODULE_SIG_FORCE`](https://docs.kernel.org/admin-guide/module-signing.html). It has one certificate built in, `images/kernel/production.pem`. It refuses a module without a signature, with another key's signature, or with changed bytes.

## Base

The base is a small Alpine Linux. No workload sees it, because [containers](container-filesystem.md) have files of their own.

| Program | Task |
| --- | --- |
| containerd and `runc` | Run the containers |
| s6, s6-rc, s6-linux-init | Start and supervise the guest's services. See [VM init](vm-init.md) |
| Git | Runs the Git operations of the [VM control API](vm-control-api.md) |
| `e2fsprogs`, `iproute2`, BusyBox | Disks, network, and small tools |
| `ca-certificates-bundle` | The usual certificate authorities |

- **It's an [EROFS](https://docs.kernel.org/filesystems/erofs.html) file,** compressed with LZ4. The guest can't write to it. Changes go to the [system disk](vm-disks.md).
- **Files belong to root, with one exception.** The logger's folder has to belong to the logger's user.
- **The base lacks an SSH server and a package manager.** It also has no password. People get in through [`afakt workload debug`](command-execution.md).

## Initial RAM disk

`/init` prepares everything before s6 takes over. If a step fails, it prints the reason on the console and ends. The kernel then stops the machine, and the start fails.

| Step | What `/init` does |
| --- | --- |
| 1 | Mounts `/proc`, `/sys`, and `/dev` |
| 2 | Checks the packs against `SHA256SUMS` before loading the modules. Then locks the kernel |
| 3 | Finds each disk from the kernel's command line. It compares the ID, the size, and whether the disk is read-only |
| 4 | Mounts the base |
| 5 | Prepares the [writable disks](vm-disks.md), and puts the system disk over the base as an overlay |
| 6 | Copies the files that the host added to `/run/afakt`, which is in memory |
| 7 | Switches to the new root, and starts s6 as PID 1 |

[VM init](vm-init.md) continues from there.

The command line gives `/init` the following information in advance:

| Parameter | Meaning |
| --- | --- |
| `console=NAME` | The console of the target |
| `panic=1` | Restart one second after a kernel panic. The hypervisor turns a restart into an end |
| `afakt.ID=BYTES` | The size of the disk with this ID |
| `afakt.scratch.blank=1` | The host didn't find data on the scratch disk. Without this, the guest reads the whole disk before it formats it |
| `afakt.packs=NAME,NAME` | The packs of kernel modules to load. Without this, the guest loads every pack |
| `afakt.packs=none` | Verify all pack checksums and lock the kernel against module insertion without loading a pack. Use `none` on its own |
| `afakt.luns=ID,ID` | Hyper-V only: the IDs in the order of their positions |
| `afakt.ID.template=UUID` | The disk is a fresh copy of this template (proposed) |
| `afakt.ID.verity=HASH,SALT,BLOCKS` | How to check this disk while it runs (proposed). See [Integrity while it runs](#integrity-while-it-runs) |

### Files from the host

Some files are different for each boot, or belong to the installed version of afakt. `afakt-workload` puts them into an archive of its own, and appends it to the initrd:

| File | Reason |
| --- | --- |
| `afakt-guest-agent` | It has to fit the program on the host that it talks to |
| The [launcher](container-init.md#the-launcher), `afakt-launch` (proposed) | It has to fit the guest agent, which writes its arguments |
| [`catatonit`](container-init.md#process-1) (proposed) | It changes together with the launcher, because both are in the same folder of each container |
| The files for the guest-proxy connection. See [VM control API](vm-control-api.md) | They belong to one boot |
| The certificate and key for `dns.afakt.internal` (proposed) | The guest agent answers encrypted name lookups with it |
| The certificate of the workload's own [certificate authority](identity.md) | Each boot has another one |

- **`afakt-workload` contains all three programs** (proposed). An update of afakt then brings the three programs together, and they always match.
- **The VM image is the same for everybody.** It has no secret, and nothing in it belongs to one deployment.
- **Linux [reads a series of archives](https://docs.kernel.org/driver-api/early-userspace/buffer-format.html) in a row.** Both have the `newc` format of `cpio`. In tests, a compressed archive followed by a plain one failed when the second didn't start at an aligned position. For that reason, the initrd is uncompressed, and filled with zeros up to a 512-byte boundary.
- **The signed bytes remain intact.** The host writes a new file for each boot: the signed initrd first, and then its own archive. It creates that file with mode `0600`, and deletes it when the machine is running.

## Integrity while it runs

At download, the host checks each file. Today, each start also makes its own copy of the VM image and checks the whole image, the base included. That means reading 80 MB each time. Later, the host checks only the kernel and initrd again before each boot. For the base, [`dm-verity`](https://docs.kernel.org/admin-guide/device-mapper/verity.html) does it instead: the guest's kernel checks each block when it reads it (proposed).

1. The build calculates a tree of hashes for the base, and appends it to the same file, behind the file system (proposed). This lets the guest use the same disk for the file system and the tree. The root of the tree is one hash, and it's in the signed configuration.
2. On the kernel's command line, the host passes the root hash, the salt, and the number of blocks before the tree.
3. The guest's kernel compares each block with the tree. If one is wrong, the machine stops (proposed).

An add-on disk works the same way. On Windows, the 512 bytes that Hyper-V needs come after the tree, and the hashes don't cover them.

**This protects against damaged or changed files in the host's cache.** It doesn't protect the guest from its own root user, who can replace programs in memory.

**It comes after the first releases** (proposed). Until then, the check at each start and the read-only disk have to be enough. The kernel already has what's needed built in, and the files have their trees from the first set. Tests still need to measure the time it costs and determine whether [`dm-mod.create`](https://docs.kernel.org/admin-guide/device-mapper/dm-init.html) can find the disk on Hyper-V, where the order of the devices isn't fixed.

## Image set

The images for all targets come out together, as one **image set** with one version and one signature. It's an [OCI index](https://specs.opencontainers.org/image-spec/image-index/), the same format that container images for different CPU types use (proposed):

```text
index                                        signed, its digest is the identity
├── manifest for vz-arm64                    config, kernel, initrd, base, docker, toolbox
├── manifest for virtio-amd64                config, kernel, initrd, base, docker, toolbox
├── manifest for hyperv-amd64                config, kernel, initrd, base, docker, toolbox
└── manifest for the disk templates          one layer for each size
```

- **Each manifest has the artifact type `application/vnd.afakt.guest.v1`.** The one for the templates has `application/vnd.afakt.templates.v1`.
- **The annotation `afakt.target` names the target.** The CPU type alone isn't enough, because two targets have amd64.
- **Each file is a layer with its own media type,** such as `application/vnd.afakt.guest.kernel.v1`. Both amd64 manifests refer to the same base, and a registry keeps it once.
- **The layers aren't compressed again.** The digest in the manifest is then also the digest of the file that boots. The build compresses only the templates, with `zstd`, because they're nearly all zeros.
- **The configuration of the templates' manifest** has a list with one entry for each size: `bytes`, the `uuid` of the file system, and the `digest` of the unpacked file. The host checks the unpacked file against it, and puts the UUID on the kernel's command line.

The configuration of a manifest tells the host what it needs to know before it boots:

```json
{
  "schema": "afakt.guest/v1",
  "version": "v0.1.0-dev.1234_0a1b2c3d4e5f",
  "commit": "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567",
  "target": "vz-arm64",
  "contract": 1,
  "kernel": {
    "release": "7.3.11-afakt-vz-arm64",
    "format": "Image",
    "landlock_abi": 10
  },
  "command_line": "console=hvc0 panic=1",
  "programs": {"containerd": "2.3.9", "runc": "1.6.1", "s6": "2.15.1.1"},
  "addons": ["docker"],
  "files": {
    "kernel": {"digest": "sha256:…", "size": 0},
    "initrd": {"digest": "sha256:…", "size": 0},
    "base.erofs": {"digest": "sha256:…", "size": 0}
  },
  "verity": {
    "base.erofs": {"root_hash": "…", "salt": "…", "blocks": 0}
  }
}
```

| Field | Meaning |
| --- | --- |
| `schema` | The version of this format. The host refuses one that it doesn't know |
| `contract` | See [Contract](#contract-with-the-guest-agent) |
| `kernel.format` | `Image` or `vmlinux` |
| `kernel.landlock_abi` | The lowest ABI that the boot test accepts |
| `command_line` | The fixed part. The host adds the disks |
| `files` | Digest and size in bytes of each file. They have to be the same as in the manifest |
| `verity` | For each disk, the root hash, the salt, and the number of blocks of 4 KiB before the tree |

### Version

- **The digest of the index is the identity.** Each instance records it, together with the digest of each file. `view` shows both.
- **The version is for people.** It's `v0.1.0-dev.COUNT_COMMIT`: the number of commits on `main`, and the short hash of the commit. A higher count is newer.
- **Only the tag `latest` moves.** It refers to the newest set.
- **The version is independent of afakt's.** A new release of afakt can use the same set as the one before. A new set doesn't need a new release, but a person's machine only gets it with one.

### Contract with the guest agent

The guest agent and the image come from different places, and need to agree on the items below. The **contract** identifies that agreement by number (proposed). It covers

- the path of the guest agent, its environment variables, and the command `bpf-pin`, which the [services](vm-init.md) use,
- the modules and kernel options that the guest agent relies on,
- the main versions of containerd and `runc`,
- the names on the kernel's command line and the folders in `/run/afakt`.

The rules:

- **The number goes up when the guest agent of today would no longer work.** A new module doesn't change it.
- **An afakt supports one contract.** `afakt-workload` compares the number before the boot, and refuses other sets with both numbers in the message. It has no code for older ones.
- **After an update of afakt with a new contract, the sets on the machine don't fit anymore.** The next `create` downloads the one that the new afakt names.
- **Machines that are running go on,** because their supervisor and their guest are both from before the update. If the server refuses such a supervisor, the instance has to end. The next one gets the current set.
- **CI boots the newest set with the newest guest agent,** before either side comes out.

## Build

Everything is a Bazel target in `images/kernel` and `images/vm-base`. A step gets its inputs by hash, and has no network (proposed).

| Input | Fixed by |
| --- | --- |
| The kernel's source | SHA-256, and the [signature](https://www.kernel.org/signature.html) of the kernel's maintainer with a key from the repository |
| The compiler, LLVM | Version and SHA-256 |
| Alpine's packages | A list with the address and the SHA-256 of each one. afakt keeps a copy of the files, because Alpine doesn't keep old versions |
| The container in which the build runs | Digest |

These are the targets for the finished parts (names proposed, except the kernels):

| Target | Result |
| --- | --- |
| `//images/kernel:TARGET` | The kernel, and its packs without signatures |
| `//images/kernel:TARGET_config_test` | Fails if a requested option is missing |
| `//images/vm-base:apk_lock` | The list of packages |
| `//images/vm-base:initrd_TARGET` | The initrd |
| `//images/vm-base:base_ARCH` | The base, with its tree of hashes |
| `//images/vm-base:docker_ARCH` | The disk of the add-on, with its tree |
| `//images/vm-base:size_test_ARCH` | Fails above 100 MB for the base |
| `//images/vm-base:repro_test` | Builds twice, and compares |
| `//images/vm-base:boot_test_TARGET` | See [Tests](#tests) |
| `//images/vm-base:sbom` | The list of all software, in the [SPDX](https://spdx.dev/use/specifications/) format |
| `//images/vm-base:set`, `:publish` | The index, and its upload |

### Same source, same bytes

Before module signing, separate builds of the same commit give identical files. Anybody can then check that a published image comes from the public source. The [kernel's guide](https://docs.kernel.org/kbuild/reproducible-builds.html) explains most of these settings:

- The build uses fixed values for the time, the user, and the host name in the kernel.
- The paths of the build folder don't get into the files.
- The build sorts the archives and sets each time in them to [`SOURCE_DATE_EPOCH`](https://reproducible-builds.org/docs/source-date-epoch/).
- `mkfs.erofs` gets a fixed time and a fixed ID (`-T0 -U`). The tree of hashes gets a fixed salt.

**The signatures of the modules are different each time,** because the algorithm uses random numbers. Compare the unsigned files.

## Signatures

There are two, with different tasks:

| | Kernel modules | Image set |
| --- | --- | --- |
| Checked by | The guest's kernel, at each boot | The host, after the download |
| Protects | The kernel, from root in the guest | The host and its workloads, from a wrong image |
| Key | One that lasts, [`ML-DSA-65`](https://csrc.nist.gov/pubs/fips/204/final) | None that lasts. [`cosign`](https://docs.sigstore.dev/cosign/signing/overview/) gets a short-lived one for the identity of the workflow |
| Tool | `sign-file` from the kernel's source, with OpenSSL 4 | `cosign` |

**`ML-DSA`** is an algorithm that a quantum computer can't break, as far as anybody knows. The certificate is part of the kernel, and replacing it takes time, so this protection matters there. `cosign` uses ECDSA, which lacks it. Its signatures only have to hold until the next set.

**OpenSSL has to be version 4.** Version 3.5 adds signed attributes to the signature, and Linux 7.3 refuses those for `ML-DSA`. The kernel has an option that accepts them. afakt leaves it off.

### The key for the modules

- **The build never has it.** The kernel only contains the certificate. A step of its own signs the finished modules.
- **It's on one machine.** Only one account can read it, and that account does nothing else. The job can request signatures for its own files through that account without seeing the key.
- **It signs only for a push to `main`.** A branch or a merge queue can't use it. Tests there use a throwaway key and a kernel with that key's certificate.
- **Each use is in a log.**
- **Afterward, another machine checks each module** against the certificate in the finished kernel. If one is wrong, nothing comes out.

**To replace the key,** make a new one, put its certificate into `production.pem`, and publish a new set. Nothing else has to change, because a kernel and its modules always come together. Workloads that are running keep the old kernel.

### Publish

A program that runs during a build can request every token that its job may have. So the steps are separate jobs, and hand over files with their digests:

| Job | May | Does |
| --- | --- | --- |
| Build | Read the source | Builds all files, without signatures |
| Sign modules | Use the key, through the account | Signs the modules |
| Test | Read | Boots each target with the signed modules |
| Publish | Write to the registry, and get an [identity token](https://docs.github.com/en/actions/concepts/security/openid-connect) | Checks the modules and uploads the set. Then signs the digest of the index and moves `latest` at the end |

- **The publish job doesn't run code from the build.** It only runs on `main`.
- **The set comes with a signed list of software** and a signed statement of the [origin of the build](https://slsa.dev/spec/v1.1/provenance).
- **`latest` never moves back.** If an older job ends late, the tag stays on the newer version. The answer to a bad set is another one with a higher number, even if its contents are those of an older one.
- **The registry is GitHub's, `ghcr.io`,** and the images are public. A host can get them without an account.
- **Each set stays in the registry for 30 days unless its package is too big, and one that a version of afakt boots always stays.** The 30 days start with the commit of the set's newest version, or with the upload if that was later. They start again when `main` publishes the same set as a new version. If that commit is unknown, the set stays. A set also stays while the branch of an open pull request pins it, unless the pull request comes from a fork. The sets that stay in a package also [take at most 20 GB](../../../../../../rules/engineering/releases-and-versioning.yaml). Over that, the oldest sets go first, even before their 30 days are up, but never a pinned set, and never the newest one of today's images or the newest `next` image for the size alone. The signature, the list of software, and the origin stay as long as their set. CI can't know which sets a server uses, but its workers have copies in their caches. A job that's due every hour deletes what goes from one package, with the signatures, up to 300 versions. Each run takes the next package.

## Tests

A set can come out only after each of its targets has booted. The tests run the finished files, not a special build.

| Test | Checks |
| --- | --- |
| Kernel | It boots with 2 CPUs and 256 MiB. Its configuration has the required options. A disk that arrives while it runs has the right serial and contents. The host receives a connection over the socket. The machine ends with code 0 after `poweroff`, and ends on `reboot` too |
| Landlock | The kernel reports [ABI](https://docs.kernel.org/userspace-api/landlock.html) 10 or later. The configuration can't show that, because it depends on the kernel's version |
| Modules | All packs load. A module without a signature, with another key's, or with changed bytes doesn't. After the lock, not even a good one does |
| Base | The guest agent answers, a container runs, and a stop saves the disks |
| Docker | With the add-on attached, `dockerd` starts, and runs a container |
| Disks | The kernel mounts a sample of the [ext4 disks](vm-disks.md#making-a-disk) |
| Guest agent | The newest guest agent starts on this image. A change to the guest agent runs the same test on the newest set. [VM init](vm-init.md#tests) lists what it checks |

| Target | Where it boots |
| --- | --- |
| `virtio-amd64` | On a public runner with KVM, with Cloud Hypervisor. The kernel test also uses [Firecracker](https://firecracker-microvm.github.io/) as a second opinion, only about the kernel, because afakt has no driver for Firecracker |
| `vz-arm64` | On a Mac of the project, after the merge. Public Mac runners can't start virtual machines |
| `hyperv-amd64` | On a public Windows runner, or on a Windows machine of the project if that doesn't work |

**A missing hypervisor is a failure, and never a skipped test.** Otherwise, a runner without `/dev/kvm` would let every kernel through.

The kernel test for `virtio-amd64` runs at each change to `images/kernel` and to the versions of the hypervisors, on both of them. It's one of the Bazel tests that CI picks for a change. Bazel downloads both hypervisors in a fixed version and compares each hash with one in the repository.

| Step | Cloud Hypervisor | Firecracker |
| --- | --- | --- |
| Boot with BusyBox | `/init` reads the kernel's configuration, and compares the options in question | The same |
| Disk at boot | It's on the PCI bus and has the serial that the host set | It's on the PCI bus. The host can't set the serial there |
| Landlock | The version is high enough | The same |
| Socket | A connection from the guest gets to the host, and the answer comes back | The same |
| Disk while it runs | It appears with its serial and the right bytes, and disappears again | It appears with the right bytes, and disappears again |
| End | One boot ends with `poweroff`, another with `reboot`. Both times, the hypervisor exits with code 0 | `reboot` |

This test doesn't cover the confinement of the hypervisor process. [Virtual machines on Linux](linux-vmm.md) has the tests for that.

## On the host

### Download and check

The [worker](model.md) gets the images and keeps them in a folder of its own. There's no registry on the host.

1. Get the digest of the set from the server. That's the digest built into the server's version of afakt, unless the request names another set with `--vm-image` or `--vm-image-file`.
2. Download the index and the signature. Check the digest, and then the signature with [`cosign`'s rules](https://docs.sigstore.dev/cosign/verifying/verify/).
3. Pick the manifest for the target. Check its digest, the schema, and the contract.
4. Download the missing files. Check the size and the digest of each one.
5. Rename each file to its final name. After the renames, record the set as complete.

The signature must come from this identity alone. afakt has both values built in, and never takes them from the download:

| | Value |
| --- | --- |
| Identity | `https://github.com/tbhb-dev/afakt/.github/workflows/base-images.yml@refs/heads/main` |
| Issuer | `https://token.actions.githubusercontent.com` |

- **The signature covers the index, and the digests cover the rest.** Everything in the set is then as good as signed.
- **A signature doesn't say that a set is the newest.** Somebody who controls the registry could move `latest` to an older one, with its bugs. That doesn't affect workloads, because the server specifies a digest.

| Limit | Value |
| --- | --- |
| Index, manifest, or configuration | 4 MiB |
| Time without any data | 30 seconds. Then the download fails, and the next try continues where it stopped |
| Size of a file | Must match the size in the manifest |
| Template after unpacking | Must match `bytes` in the configuration |

### Cache

| Path in the cache | Contents |
| --- | --- |
| `blobs/HASH` | Each file, by digest. [Container images](container-images.md) use the same folder |
| `partial/HASH` | Unfinished downloads |
| `partial/HASH.lock` | A lock for each download. Cleanup removes it |
| `guest/HASH.json` | One for each complete set. Records its version and arrival time as well as the file digests |
| `templates/` | Unpacked templates, one for each size |
| `vhd/HASH.vhd` | Proposed, only on Windows: the read-only disks with the 512 bytes that Hyper-V needs, by the digest of the original |

- **The cache has a size limit.** Its [cleanup](container-images.md#cache) keeps the VM image of each workload, and deletes unfinished downloads that nobody is writing, after a day or when the cache is over its limit.
- **The folder has mode `0700`, and the files have `0400`.** Replace a file, and never change it.
- **On Windows, each virtual machine gets a copy** of the kernel and initrd, and of the disks. The [grant for a file](windows-vmm.md) always includes writing there, so a guest that broke out could change the kernel for others.
- **Elsewhere, all workloads share the files.** The hypervisor process can only read them.

### Before each boot

1. `afakt-workload` reads the record of the set and compares the contract with its own.
2. Then it hashes the kernel and initrd again, and compares the result with the record. Until [`dm-verity`](#integrity-while-it-runs) checks the base, it hashes the base too.
3. After that, it writes the initrd for this workload.
4. Last, it starts the hypervisor with the command line from the configuration and the list of disks.

**If something doesn't match, nothing boots.** The worker deletes the file and downloads it once more. If that fails too, the start fails. It never boots an image that hasn't passed. Nobody has measured how long the two hashes take on each hypervisor.

## Which set a workload gets

**The server gives each worker the digest built into the server's version of afakt.** That digest is part of the program, from `internal/adapter/outbound/vmimage/images.txt`. A newer set arrives with a newer afakt, and doesn't change anything before that.

An explicit choice with `--vm-image` or `--vm-image-file` wins. Using both options is an error.

| Situation | Result |
| --- | --- |
| The set is already on the worker | The worker doesn't ask the registry for it |
| No connection, and the set isn't on the worker | An error |
| The registry no longer has the set, and it isn't on the worker | An error that says to install a newer afakt |
| `--offline` | The worker doesn't use the network at all, and takes the set if it's there |
| A set from `--vm-image` or `--vm-image-file` has another contract | An error with both numbers. See [Contract](#contract-with-the-guest-agent) |
| A download with a wrong digest or signature | **An error, and never a reason to take another set.** Otherwise, somebody could force an old set by breaking the download |
| `--vm-image VERSION` | This version or digest, with the same checks |
| `--vm-image-file PATH` | A set from a file, for people who work on the image itself. It's a tar archive with an [OCI layout](https://specs.opencontainers.org/image-spec/image-layout/) (proposed). afakt checks it for damage but not for a signature, and says so. The workload gets a copy |

**After an update of the server, workers move to the new digest in these steps** (proposed):

| Step | What happens | It goes on when |
| --- | --- | --- |
| 1. Prepare | Each worker downloads and checks the set in the background, and boots it once without a workload. It then reports `ready`, or `failed` with the reason | One worker is ready |
| 2. Try | That worker uses the set for new instances | 20 launches have ended without a fault of the guest |
| 3. Switch | All workers that are ready use it for new instances | |

- **A worker that isn't ready stays on its set** and keeps working.
- **The server refuses a set with another contract than its own.** That way, the server, its workers, and the set change together. A worker still on the old version reports `failed` with both numbers, and takes no new instances until then (proposed).
- **A workload has no set of its own.** Each new instance gets a new system disk and takes the current set. A [resume from memory](instances.md#idle-conversations) continues the same instance, with its set. The lasting disks are plain ext4 and don't depend on the set. A container's root filesystem depends on the digest of its image.
- **Going back is a switch to the digest before.** Each worker still has it, so there's no download and nothing to convert. That works within one contract. Instances on the bad set stay until they end, and the next instance of each workload takes the set from before. The server can list them by digest.

### On a person's machine

The same rule applies when a person runs the server and a worker on their own machine. With `--offline`, the worker doesn't use the network at all, and takes the set if it's already in the cache.

`afakt vm-image` manages the sets on the machine. It's about what the virtual machine boots, and doesn't show container images:

| Command | Effect |
| --- | --- |
| `afakt vm-image list` | Version, digest, size, and the workloads with an instance that uses each set |
| `afakt vm-image view VERSION` | The configuration and the files of one set |
| `afakt vm-image pull [VERSION]` | Downloads and checks a set, by default the one that the installed afakt boots |
| `afakt vm-image delete VERSION` | Deletes a set. It refuses if an instance that hasn't ended uses it, and names the workload |
| `afakt vm-image prune` | Deletes all sets that no such instance uses, except the one that the installed afakt boots (proposed) |

After an update of afakt, `create` takes the set of the new version. The old ones stay on a person's machine unless the person removes them with these commands.

### Cleanup

A worker keeps four kinds of sets, and deletes the others:

- the current one,
- the one before it, for a rollback,
- one in the preparation or trial stage,
- each one that an instance on the host uses, until that instance ends, also a `Suspended` one.

A file goes when no set and no container image needs it. Downloads, cleanup, and starts take the same lock, so a cleanup can't delete a file that a start is about to use.

## Schedule

| Reason for a new set | When |
| --- | --- |
| A change in `images/kernel` or `images/vm-base` | At the push to `main` |
| A new version in the kernel's stable series | Within a week (proposed) |
| A security problem that a guest can use to break out, or a container to become root | The same day (proposed) |
| New packages from Alpine | Once a week (proposed) |

A job looks for new versions and opens a pull request with the new hashes. The tests decide about the rest.

**Only new instances use a fix.** On a person's machine, they get it after an update of afakt. An instance that has run for weeks still has the old kernel. `view` shows the version. To update it, the instance has to end.

## When something fails

| Situation | Result |
| --- | --- |
| A boot test fails | Don't publish any target. `latest` stays |
| The machine with the module key is down | No new set. Everything that's published still works |
| The registry is down | Workers use what they have. |
| The signature is wrong or missing | The set isn't used. The worker stays on its set, and reports `failed` |
| A damaged file in the cache | Found before the boot, and later by `dm-verity` for the base (proposed). The worker downloads it again |
| The contract doesn't fit | `afakt-workload` refuses, with both numbers |
| `/init` can't find a disk, or the disk is wrong | The machine stops, and the start fails. The reason is in the console's log |
| A set boots but has a fault | The server goes back to the digest before |
| Somebody steals the module key | They still need root in a guest, and the lock is already on by then. Replace the key with a new set |
| Somebody takes over the publishing workflow | They can publish a set with a valid signature. The review of changes to the workflow has to prevent that. Each signature is in a public log, so it can't happen unseen |
| Renovate's job can't find or verify a pair of images | It proposes no VM image and never falls back to an older one. An open proposal stays. Until the job succeeds again, Renovate also leaves its other outdated pull requests and branches |
| A pinned digest has no valid signature for its version | CI refuses the change to the pins |
| A newly pinned arm64 image doesn't boot | `vz boot test` fails on `main`. Revert the change to the pins |

## In the first iteration

- **Each target is one archive,** `ARCH.tar`, with the kernel, initrd, base, and `SHA256SUMS`. They're in three repositories, `afakt-vm-base-arm64`, `afakt-vm-base-amd64`, and `afakt-vm-base-hyperv-amd64`. Each has its own version, and there's no common index, configuration, or contract.
- **The images with the new guest programs share the packages of today's images.** `base-images.yml` builds, signs, and publishes `next-arm64`, `next-amd64`, and `next-hyperv-amd64` into `afakt-vm-base-arm64`, `afakt-vm-base-amd64`, and `afakt-vm-base-hyperv-amd64` with version tags `next-VERSION` and the moving tag `next`. `latest`, Renovate, and `ci/release/vm-images.sh newest` never select a `next` tag. `ci/release/vm-images.sh newest-next` prints the newest verified `next` pair for arm64 and amd64. The image for Hyper-V isn't part of that pair, and `ci/release/vm-images.sh newest-next-hyperv` prints its newest verified `next` version and digest, for a person to pin. The cleanup treats `next-VERSION` tags like version tags, and keeps the newest of today's images and the newest `next` image in each package.
- **Each start checks the whole archive.** `afakt` copies it from the cache and compares the copy with its digest. After unpacking it, `afakt` compares each file with `SHA256SUMS`. It fetches a damaged archive again.
- **CI doesn't boot the image for Hyper-V.** Its kernel has a configuration test. Today's programs don't download the image.
- **CI builds the images for arm64 and amd64 before a merge** when a change affects what they contain. It only boots the amd64 kernel there. It builds the image for Hyper-V only after the merge, on `main`.
- **CI signs the archives, but the host doesn't check the signature.** It checks the digests. Today, a host trusts GitHub's registry and the connection to it. The check comes before other people install afakt (proposed).
- **Without a connection, `create` only works with a cached image that `--image` names by digest.** With a tag, it fails even if the VM image is in the cache, because it asks the registry which container image the tag names. tbhb-dev/afakt#645 changes that and adds `--offline`, tbhb-dev/afakt#644 the two options, and tbhb-dev/afakt#641 the commands for the images on the machine. The commands start out as `afakt vmimage`, and get the name `afakt vm-image` right after that. Until then, only the [cleanup](container-images.md#cache) removes images, once the cache is over its limit. Each has about 89 MB.
- **To boot an image of your own on a Mac,** set `AFAKT_STORAGE_ASSETS` to a folder with the unpacked archive, `scratch`, `workspace.ext4`, `oci/`, and `digest`. The file `digest` contains the digest of the container image in `oci/`. `images/vm-base/supervisor-test.sh` fills such a folder, with the image that afakt boots. `images/vm-base/test-amd64.sh` builds an image from the checkout on Linux, and boots it with the test of the [Linux driver](linux-vmm.md#in-the-first-iteration).
- **The `runc` binary comes from its project's own release,** because Alpine's is too old. [Container processes](container-init.md#versions) has the version that afakt needs. The build checks it against a SHA-256. The package database of the base records its version and licenses.
- **afakt builds containerd itself,** both the daemon and the shim, from the Go module that the guest's client uses. One update of `go.mod` changes all three. [Container processes](container-init.md#in-the-first-iteration) has the parts that afakt leaves out. In the base, `/usr/share/afakt/containerd.tsv` records each program's version, license, and SHA-256.
- **The launcher and `catatonit` are part of the image too.** `catatonit` is Alpine's package. Both are in the initrd, and `/init` copies them to `/usr/lib/afakt/container/bin`, which a container sees as `/.afakt/bin`. `exec` and `shell` start each command through the launcher. In a container without a command, the guest starts `catatonit`.
- **The guest's program is part of the image.** The build puts `afakt-guest-init` into the initrd, so each change to it needs a new image. It moves to the host with the split into a guest agent.
- **Each build of afakt boots only one image,** which `internal/adapter/outbound/vmimage/images.txt` names by digest. Its guest has to know the [protocol](vm-control-api.md#in-the-first-iteration) of that build. Otherwise, the start fails after a minute, with an error that says that the image may not belong to this afakt.
- **The pins for arm64 and amd64 are one version,** which a comment in `images.txt` names. Before a change to the pins merges, CI checks that `base-images.yml` on `main` signed both digests at the commit of that version. `ci/release/vm-images.sh check` does the same by hand.
- **The image for Hyper-V has a pin and a version of its own,** in `internal/adapter/outbound/vmimage/hyperv/images.txt` for today's programs, which no host boots by this pin. The new programs have their own, `internal/modules/workloads/internal/adapters/vmimage/hyperv/images.txt`, with the digest of a `next` build. On Windows, they pick that image, and on Linux and macOS the one for the processor. Windows on Arm has no image. afakt can't run workloads on Windows yet, so no host boots it. A person changes these pins, and Renovate doesn't. Before a change merges, CI checks the signature in the same way, with `ci/release/vm-images.sh check-hyperv`.
- **Renovate proposes newer pins once or twice a day,** in its runs before 12:00 UTC. A separate job, which can only read, picks the pair. That's the newest version in both repositories, up to their `latest` tags, with two valid signatures. The pull request waits for a person. CI boots the amd64 image before the merge. The arm64 archive boots on a Mac only afterwards, in `vz boot test`.
- **The host adds the certificates that the guest needs to the initrd,** in a copy in the workload's folder. The build compresses the original. A guest without these files powers off.
- **s6 only runs in the initrd,** to load the modules. In the base, it comes after networking.
- **At this stage, the image lacks the Docker disk and disk templates.** It also lacks a tree of hashes. The guest formats its scratch disk at each boot.
- **The build fixes the package versions, without fixing their hashes.** The build gets them from Alpine's servers, so it can fail when Alpine removes an old version. The tools of the build, such as `mkfs.erofs`, have no fixed version at all.
- **Repeated builds of a commit differ,** because the initrd keeps the time of each file and the build doesn't set the ID of the base.
- **The kernel doesn't have all modules that `dockerd` loaded in the test.** `ip_set`, `xt_set`, `xfrm_algo`, and `xfrm_user` are missing in the configuration and in the pack.

## Open questions

- **Which program contains the guest agent?** Recommendation: `afakt-workload`. It starts the machine and talks to the guest agent, so both always have the same version. In the image, each change to the guest agent would need a new set. In `afakt`, a supervisor that keeps running during an update could start a guest with a guest agent that's too new for it.
- **Does `dockerd` start without `ip_set`, `xt_set`, `xfrm_algo`, and `xfrm_user`?** Nobody has tried. Recommendation: test it with the first Docker disk. If it doesn't, add them to the `docker` pack.
- **Is a set one index for all targets?** Recommendation: yes. One version and one signature then cover all the files that went through tests together. The price is that a problem with one target holds back the others.
- **When does the check of the signature on the host become mandatory?** Recommendation: with the change to the new format, and before afakt has users outside the project.
- **When does `dm-verity` come?** Recommendation: after the server can roll out sets. The root hash is in the configuration from the first set, so nothing has to change in the format.
- **Does a fix for a serious problem replace machines that are running?** Recommendation: no. afakt shows which workloads the problem affects, and a person decides, because a new machine ends their processes.
