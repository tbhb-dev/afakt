---
type: Architecture
title: Kept files and saved memory
description: What the kept disks and the saved memory change for security, the files that each boot takes fresh, and rights that a change adds.
x-afakt-id: 01mb1ab0g4e87t4qbb7fstmhfc
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, workloads, security, architecture]
sidebar: {order: 1.9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Kept files and saved memory

**The virtual machine is the boundary, and everything in it counts as hostile already.** afakt assumes that from the first boot, even without root. A kept disk doesn't change much about it. Whoever controls the guest could do the same before the boot as after it.

afakt enforces what counts outside the virtual machine:

| Limit | Who enforces it |
| --- | --- |
| Which model account the workload can use | The gateway for models |
| Which sites get a credential, and which requests | The proxy that adds it. afakt doesn't put the secret into the workload |
| Which addresses the workload reaches | The host's network, once it filters them |
| Which rights the agent has at the server | The server, by the identity of the boot |
| What leaves as a patch, a result, or output | The supervisor and the server, which treat it as input that nobody checked |

The host never mounts a disk that a guest wrote, and each disk goes to one virtual machine at a time.

## Restrictions inside the guest

`allowedCommands`, `deniedTools`, and `repositorySettings` work inside the guest. **They're guidance for the agent, and no security boundary.** They stop mistakes. A hostile agent can get around them, perhaps with files that an earlier instance left behind for it. That isn't a fault. For the same reason, the server accepts them together with root, the `Privileged` preset, or the Docker add-on.

afakt still refuses a restriction that no test has shown for the harness, as [a requirement](../../../../../../requirements/server/unshown-restriction.yaml) says. A setting that does nothing would mislead whoever set it.

## Files that a boot takes fresh

An instance needs the harness and the settings of its own spec, and not the ones from an earlier boot. On the kept disks, an old version would outlast an update. At each boot, afakt gets the following from elsewhere:

| Files | Source |
| --- | --- |
| `af`, the harness, and everything else under `/opt` | The image's read-only disk |
| The folders for system settings, `/etc/claude-code`, `/etc/afakt/claude`, and `/etc/codex` | Folders in memory, which the guest agent fills from the launch's stored files |
| afakt's entries that a harness reads from the home folder, such as `config.toml` and `auth.json` of Codex, the files of `agy` under `.gemini`, and `.claude.json` | Stored content and the image. The guest agent replaces each file before the harness starts |
| Files of a launcher, and read-only volumes that the server fills | Stored content |
| `~/.pki/nssdb`, which has the certificate authority of the boot | The guest agent |
| `/.afakt`, `passwd`, `group`, `hosts`, `resolv.conf`, and the certificates | Memory |

Everything else in the home folder stays from one instance to the next, with the conversations, plugins, hooks, and shell startup files that the agent has put there.

## Saved memory

The memory of a suspended instance is a new copy of whatever the workload had in its memory, on the worker's disk.

- **It's encrypted with a key for this one file.** The server makes the key for the suspension and keeps it. The worker forgets its copy once the file is complete, and gets the key again only for a resume. Deleting the key makes a leftover file useless.
- **It never leaves its worker,** and nothing reads it but the hypervisor.
- **afakt doesn't put a credential of a site or a model provider into it,** and doesn't write their values to the files of a suspension. It can't promise that the memory has none. A site can repeat a credential in an answer, or give the guest a [short-lived one of its own](../../../rfcs/0009-credential-brokering/security.md#limits-of-the-protection).
- **It has no key or token of the workload's identity,** as [RFC-0023](../../../rfcs/0023-spiffe-identities/lifecycle.md#resume-from-saved-memory) has it. The encrypted file does have the key of the workload's certificate authority, which programs in the guest still accept. Until the guest [only checks a certificate](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps), in step 5 of that RFC, the key of this boot's connection is there too.
- **A revoked right doesn't come back.** Every check outside the virtual machine happens again after a resume.
- **The hypervisor reads a file that a hostile guest has filled.** It ran the same guest before. The worker first checks the file against the digest from the save, and refuses it after any change.

## Added rights

A conversation can gain rights. **Those rights apply to whatever an earlier launch left on its disks,** including a script, a hook, or a build file that planted something for later. Every program in the instance can also use a new entry in `credentials`. afakt accepts that, and doesn't try to clean the disks. To give rights only to files that nobody has touched, start a new conversation.

## Between workloads

- **Another task or conversation never gets the home folder or root filesystem.** It gets only `/workspace`, from a [snapshot](snapshots.md), and afakt treats those files as input that nobody checked.
- **A one-off workload from a snapshot gets everything that the source left on its disks,** including programs and settings. Each credential in the new spec works for those programs too, so its entry has to limit it to what a hostile source may do. Whoever takes a snapshot needs the same right as for `exec` in the source. The snapshot keeps the source's owner, so starting a one-off workload from it needs that right too, even after somebody has deleted the source.
- **The output of a failed hook goes to the maker as a message.** The hook runs code from the maker's commit, so a hostile maker can write that message itself. It gains nothing from it, because only the same maker reads it.
- **A new account gets the earlier conversation.** If the server picks another [LLM profile](../agents/tasks-and-conversations.md#llm-profiles), that account's provider receives what the agent did under the first one. Both accounts are on the profile's list, so whoever writes the list decides who may see the conversation. For work that has to stay with one account, the list has only that one.
- **A person's `exec` in a conversation's workload leaves files** that the agent's next launch sees. The record of the command says who ran it.
- **The worker checks a stored copy** against the server's record before it attaches a disk.
