---
type: Security Design
title: afakt security controls
sidebar:
  label: Overview
  order: 0
description: The controls on local workloads, each linked to the threats it answers and the tests that check it.
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
---

# afakt security controls

Each row describes a control that `afakt workload --local` applies on a Mac. It links the control to the [host guarantees](../threat-model/04-trust-boundaries.md#host-guarantees) (G1 and up) it upholds, and to the [threats](../threat-model/06-threat-register.md) (R1 and up) it answers. Only the host side counts. The last section lists the settings inside the guest.

The Tested column says whether an automated test checks the control. **Real guest** means that CI also tests it on a Mac with a running virtual machine, after a merge to `main`.

## Isolation

| ID | Control | Upholds | Answers | Tested |
| --- | --- | --- | --- | --- |
| C1 | **One virtual machine for each workload,** in its own Apple process that macOS sandboxes | G4 | R2 | No |
| C2 | **A short device list.** The virtual machine has three disks, a socket device, and a source of random numbers. It has no network interface, shared folder, console, or display | G1 | R2 | No |
| C3 | **Disks that a guest writes stay with that guest.** The system disk is read-only. The other two are copies made for this workload and removed with it. The host never mounts them | G3, G4 | R2 | No |

## Guest connection

| ID | Control | Upholds | Answers | Tested |
| --- | --- | --- | --- | --- |
| C4 | **The supervisor answers one kind of guest request:** for a part of the container image, named by its SHA-256 digest. It doesn't open connections for the guest | G1 | R1 | No |
| C5 | **One connection for each boot.** The supervisor closes the guest's port after the first connection, or after a minute without one | | R1 | In part: with a stand-in for the guest. The test with a real guest shows that the supervisor keeps working when a guest tries to connect again |
| C6 | **Limits on what the guest sends.** A frame has at most 64 KiB, checked before the host allocates memory. The guest gets 16 open requests at a time. It has one second to send the first message of each, and a request for an image part has at most 16 KiB. A frame with an unknown field ends its stream | | R1 | In part: the frame size and the one-second limit |

## Host processes

| ID | Control | Upholds | Answers | Tested |
| --- | --- | --- | --- | --- |
| C7 | **A control key for each workload.** It has 32 random bytes, in a folder that's private to the user. Each connection to the control socket has one second to send it, and the supervisor compares it in constant time. At most 64 connections can wait at once | | R5 | Yes, real guest |
| C8 | **The supervisor starts with almost no environment.** It gets the home folder and the temporary folder, and none of the user's other variables. It doesn't download anything or start other programs | G2 | R1 | Yes |
| C9 | **A stop doesn't need the guest.** The supervisor stops the virtual machine itself. If it doesn't answer within a second, `afakt` ends the supervisor, after checking that the process is still the one that it started | G5 | R7 | Yes, real guest |

## Images

| ID | Control | Upholds | Answers | Tested |
| --- | --- | --- | --- | --- |
| C10 | **Digests on each image.** `afakt` resolves the tag once and fetches by digest from then on. It checks the manifest, the archive, and each file in the archive before the boot. It checks a cached archive again each time, and deletes it if the check fails. A file named `digest` in the image folder turns these checks off, for tests that prepare their own images | | R4 | In part: the archive with the kernel and system disk |

## Limits

| ID | Control | Upholds | Answers | Tested |
| --- | --- | --- | --- | --- |
| C11 | **A fixed size for each virtual machine.** It gets 4 processors and 6 GiB of memory. Its two writable disks have 2 GiB each | | R6 | No |

## Inside the guest

These settings slow an attacker down. A guest's root can undo them, so no guarantee rests on them.

- Commands run as an ordinary user, with user ID 1000.
- The kernel refuses new modules after the boot, and each boot checks that it does.
- The scratch disk has to be empty at each boot.
