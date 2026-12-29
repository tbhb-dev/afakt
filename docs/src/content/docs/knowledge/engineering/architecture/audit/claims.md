---
type: Architecture
title: Claims of a workload
description: Which claims of a guest the host can check from outside, and what such a check shows. Also what looking into a virtual machine can prove.
x-afakt-id: 01maygx3s2fgqakqxjdn7kvm68
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T14:29:37Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T14:29:37Z"
tags: [afakt, audit, architecture]
sidebar: {label: Claims, order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/supervisor/check-claimed-program.yaml
    - ../../../../../../requirements/supervisor/claims-allow-nothing.yaml
    - ../../../../../../constraints/macos-no-guest-memory.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Claims of a workload

A guest reports what the host can't see, such as the program behind a connection. This page says which of these claims the host can check without asking the guest, and what a check shows. It's for people who read the log after an incident, and for people and agents who build the checks. The whole page is a proposal.

**The host can check what it made itself, such as the disk with an image. It can't check what runs inside a guest.** That's enough to find some lies, but never to prove that a claim is true.

A checked claim still never allows anything. [Rules about a process](../workloads/network-policies.md#rules-about-a-process) may only refuse.

## Facts without the guest

These aren't claims, because the host does or sees them itself:

- the workload, because each has a connection of its own,
- its name lookups, and the address, bytes, and times of each of its connections,
- the kernel, the image, and the read-only disks that it started with,
- which commands afakt sent into it, and when an answer came,
- the commits that afakt pushed.

They say what the workload did, and not which of its programs did it.

## Claim by claim

| Claim | Can the host check it? | How | What the check shows |
| --- | --- | --- | --- |
| Hash of the program (`process.sha256`) | Partly | Look for it in the [list of files](#list-of-files) of the workload's read-only disks | A match shows that such a file is on one of these disks. It doesn't show that this program opened the connection. Without a match, either the claim is wrong or the program came later, for example from a build |
| Path of the program (`process.path`) | Partly | Compare the path and the hash together with the same list | The image has this file at this path. Nobody outside the guest knows whether it's still there, or ran at all. With another hash, [it depends on the place](#a-wrong-claim) |
| Programs that started it (`process.ancestors`) | No | Only the guest's kernel knows this | |
| Container (`process.container`) | Partly | Compare it with the containers that afakt has asked for | A container with this name should be there. Containers from Docker inside the workload aren't in the host's records |
| `process.verified` | No | The guest compared two of its own answers | |
| Program that listens on a port (`listener.process`) | Partly | Connect to the port. For the program's hash, the same as before | Something answers there, and not what |
| Exit code of a command (`process.exit_code`) | No | The host sees only that an answer came, and when | |
| What happened to a connection inside the guest (`connection.result`) | No | The host sees the bytes and the time at its own end | |
| Version of the `afakt` command, and variables of an agent (`client.version`, `client.agent`) | No | These come from a computer outside, and not from a guest. A program of the same user can run the real command | |

**For a script, the hash is that of its interpreter,** such as `python3`. Then a match says nothing about the script.

**Text that an agent writes is never a claim in the log,** for example that all tests pass. It's content, and [never gets in](record.md#what-never-gets-in).

## Ways to check

| Method | Name in the record | When | Costs |
| --- | --- | --- | --- |
| Compare with the server's and the supervisor's own records | `own-records` | For each claim, before its record | Nearly nothing |
| Compare with the list of files of a disk | `file-list` | The same | Nobody has measured the list yet |
| Read a [copy of the disks](#a-copy-of-the-disks) in another virtual machine | `disk-copy` | Only in an investigation, when an operator asks for it | A pause, and space for the copy |
| Read the [memory](#memory) of the machine | | Never by itself | |

### List of files

The host makes the disk of each image itself. While the small virtual machine [unpacks the layers](../workloads/container-images.md#unpacking), it also writes down the path and the SHA-256 of each file that may run. The list belongs to the image's digest, and stays in the cache beside the disk. afakt's own [VM images](../workloads/vm-images.md) and add-ons get their list when somebody builds them.

- **The supervisor gets the lists of its workload at the start,** with the disks.
- **The list says what's in an image, and not whether that's good.** A hostile program in an image is in its list too.
- **An honest program often isn't in it.** `go test` builds a new one each time, and package managers download others. A hash that isn't in the list is normal in such a workload.

### A copy of the disks

Files that the workload's programs wrote are on its writable disks. The host never reads those itself, because a hostile file system [could attack it](../workloads/vm-hardening.md). Another virtual machine does it, without a network and only for this:

1. The supervisor pauses the workload and copies its writable disks. A [quarantine](../workloads/containment.md#forensic-data) does this anyway.
2. With the copies as read-only disks, the other machine looks for the path and calculates the hash.
3. afakt destroys this machine, and writes a [record of its own](#in-the-record) about the check.

Such a check has limits:

- **A match only shows that the file was on the disk at the time of the copy.** Nobody knows whether the file ran, or since when it existed.
- **Without a match, little is certain.** The program can have deleted itself, or existed only in memory. Data that the guest hadn't written to the disk yet is missing too.
- **The disk can attack the machine that reads it.** For that reason, the machine's answer isn't a fact either, and the record states that this machine was the checker. The change that builds this machine also adds the boundary around it to the [threat model](../../security/threat-model/04-trust-boundaries.md).

### Memory

**Could afakt look into the running machine from outside, and see which program has the connection?** Partly, and it wouldn't be a proof. Such tools read the guest's memory, and look for the kernel's lists of processes and sockets.

| System | Way to the memory |
| --- | --- |
| Linux, Cloud Hypervisor | A pause, and then a snapshot. It has [a file with the guest's memory](https://github.com/cloud-hypervisor/cloud-hypervisor/blob/96bd3afd6d618102dcd4ca4782276468bb62f3ab/docs/snapshot_restore.md) |
| Windows, Hyper-V | A pause, and then [a file with the state](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcssavecomputesystem). In [a test](../workloads/windows-vmm.md#rights-of-the-group), somebody found secrets in it |
| macOS | A pause, and then [a file](https://developer.apple.com/documentation/virtualization/vzvirtualmachine/savemachinestateto(url:completionhandler:)). Apple doesn't describe its format, and nobody has tried to read one for afakt |

Against it speaks:

- **An attacker with the guest's kernel controls what's in these lists.** [A paper about such attacks](https://doi.org/10.1109/SRDS.2010.39) shows a kernel that gives the tools outside false information. Without an attack, a guest doesn't lie. During one, these lists don't help.
- **A snapshot is one moment.** The program may have ended before it.
- **Each look stops the workload,** and copies gigabytes.
- **The copy has the workload's secrets in it.**
- **The host would have to read a lot of data from a guest,** with a large program that knows the kernel's structures. That's a new way to attack the host.

Recommendation: afakt doesn't do this to check a claim. A quarantine saves the memory, where it can. A person can look at it later, and what they find is a lead.

## In the record

Each claim in `afakt.claims` has these fields:

| Field | Meaning |
| --- | --- |
| `name` | What it's about, from the [first table](#claim-by-claim) |
| `value` | The value as the workload sent it, always as text |
| `source_name` | Who says so: `guest`, or `client` for the `afakt` command |
| `claim_checks` | One entry for each check. Without a check, it's missing |

Each check has these:

| Field | Meaning |
| --- | --- |
| `checker` | Who checked: `supervisor`, `server`, or `reader` for the machine that reads copies of disks |
| `method` | How, from [Ways to check](#ways-to-check) |
| `compared_with` | With what, such as the digest of the image, or the ID of a record |
| `result` | `matches`, `contradicts`, or `not-possible` |
| `time` | The moment that the check is about, if it isn't the record's. For a copy of a disk, that's when somebody made it |

An example:

```json
{
  "name": "process.sha256",
  "value": "5f0c3b7a9e2d4816c7b05a3f9d1e8264ab70c95e3d2f1b6884e7a0c9d3b5f162",
  "source_name": "guest",
  "claim_checks": [{
    "checker": "supervisor",
    "method": "file-list",
    "compared_with": "sha256:1d9a4c6e8f02b7358ae1c5d90f3b7246e8a1d5c3b9f07264ce8d1a3b5f7092e4",
    "result": "matches"
  }]
}
```

- **Without a match, a claim gets `contradicts` only if an honest guest could never send it,** judged by the host's own facts. Otherwise the result is `not-possible`, such as for a hash that isn't in the list.
- **No result says `true` or `verified`.** The guest's own `process.verified` means that the guest has checked something, and stays an ordinary claim.
- **Nobody changes a record later.** A later check has a pair of records of its own, [`workloads.examine`](actions.md#life-of-a-workload). Its `resources` have the ID of the first record, and its outcome has the claim with the check.

**Each view shows both,** such as `/usr/bin/gh (says the workload; its image has a file with this path and hash)`.

## A wrong claim

Another hash at a path of the image isn't always a contradiction. The supervisor knows the container's mounts, because it sets them:

| Where the path is | Result | Reason |
| --- | --- | --- |
| On a [read-only root](../workloads/container-filesystem.md#root-filesystem), and not below a writable mount | `contradicts` | No program in the container can replace this file |
| On a writable root, or below a writable mount, such as a home folder that starts with the image's files | `not-possible` | An honest upgrade changes the file |
| Anywhere, if the guest says that the program has mounts of its own, for example inside `bwrap` | `not-possible` | The program can see another file at this path |

A `contradicts` means that somebody controls the guest, or that afakt has a bug. Both need somebody's attention, so it raises [an alarm](writing.md#alarms). A rule may refuse the connection because of it.

afakt doesn't start a quarantine by itself then. As long as nobody knows how often afakt's own bugs cause this, that would stop honest workloads.

## What lost

- **A check inside the guest,** such as Linux's own [measurement of files](https://docs.kernel.org/security/IMA-templates.html). The result would come from the guest again.
- **Attestation by the processor.** It shows somebody outside which software a machine started with. The host already knows that, because it started the machine.
- **Reading the disks of a running workload.** Its file system changes while somebody reads it, so an answer could be wrong without any lie.

## Tests that have to pass

- A guest that claims the path and the hash of `gh`, while another program connects. The check says `matches`, and no rule allows the connection because of it.
- Another hash for a program of the image, on a read-only root. The result is `contradicts`, and an alarm comes. With a writable root, or with a writable mount over the path, it's `not-possible`, and there's no alarm.
- A program that the workload built itself. The result is `not-possible`, and there's no alarm.
- A container that afakt never asked for, once with Docker in the workload and once without. The results are `not-possible` and `contradicts`.
- A claim with a check inside it. The proxy refuses the request, because the guest can't send `claim_checks`.
- A disk with a broken file system. The machine that reads it ends, and the host is unaffected.

## Open questions

- **Which checks come first?** Recommendation: `own-records` and `file-list`, together with [process identity](../workloads/process-identity.md), because most claims to check come from there. `disk-copy` comes after the quarantine, which has to make the copies first.
- **How large is the list of files, and how long does it take?** Recommendation: measure it with afakt's own images before anybody builds it. If the list is too large for each supervisor, the server can keep it and answer.
