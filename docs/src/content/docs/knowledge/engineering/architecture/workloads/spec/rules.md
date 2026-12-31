---
type: Architecture
title: Rules and limits of the workload spec
description: The rules that a workload spec has to follow, the limits of the document, and the order in which afakt checks them.
x-afakt-id: 01mb13ta9ze7zsxr3y3tsennf9
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T14:38:37Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Rules and limits, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rules and limits of the workload spec

These rules and limits apply to the [fields](fields.md) of every spec.

## Rules

- **afakt refuses unknown fields.** A field appears in the schema together with the code that obeys it. Accepting a `security` setting that nothing applies would be worse than an error.
- **Units are part of the value,** as in `4h`, `1h30m`, or `8GiB`. A duration uses `ms`, `s`, `m`, and `h`, and a size uses `B`, `KiB`, `MiB`, `GiB`, and `TiB`. Numbers are whole: `1536MiB` works and `1.5GiB` doesn't.
- **An empty `command` differs from a missing one.** Empty removes the command of the image, and missing keeps it.
- **A path starts with `/` or `~/`,** and has no `..` part. `~/` stands for the home folder of the container's user.
- **A mount refers to an entry in `volumes`, or to the [`workspace` volume](../../workspaces/volume.md#the-volume).** Paths are unique among the mounts of a container, and names are unique among the volumes.
- **An init container can't be the default container.**
- **afakt resolves a tag to a digest when it creates the workload,** and again when somebody changes `image`. A restart or a new instance never picks up a newer image. An `image` volume always needs a digest.
- **The containers and their images don't change within an instance.** An image arrives as a disk that the host attaches, because the guest can't pull one. The exceptions are `editor` and `debug-ID`, which afakt adds on request. A spec can't use those names. A later instance gets a new image or container, as [Effect of a change](../instances.md#effect-of-a-change) says.

These rules come with the [design of the lasting workload](../instances.md), and `main` doesn't have them yet:

- **A spec has `fromSnapshot` or `workspace`,** never both.
- **Each workload in `input.workloads` has stored output.** No two entries have the [same folder](../input-output.md#input).
- **No other volume has the name `workspace`,** and no volume or mount is at or below `/mnt/workload`.
- **Only the server sets `status`, `id`, `generation`, `owner`, and `parent`.**
- **After the creation, a spec changes only as [Effect of a change](../instances.md#effect-of-a-change) allows.**

The entries of `credentials` have rules of their own, from [the design of brokering](../../../../rfcs/0009-credential-brokering/rules.md), and `main` doesn't check most of them yet:

- **Each entry has a `name`, one kind, and perhaps a `placeholder`.** The name is unique in the list. It has lowercase letters, digits, and hyphens, starts with a letter, and is up to 63 characters long.
- **The secrets belong to the same project,** and whoever creates the workload needs the right to use each one. The server checks that again each time it gives a value out. An agent never gets that right.
- **The instance keeps the ID of each secret.** After somebody deletes a secret, a new one with the same name doesn't count for it.
- **Each kind accepts only its [types of secret](../../../../rfcs/0009-credential-brokering/rules.md#secret-types),** and the secret fixes which host names may get its value. An entry can narrow that, and never widen it.
- **Entries may [overlap](../../../../rfcs/0009-credential-brokering/rules.md#overlaps) only with the same secret,** and then the first one in the list counts. With different secrets, afakt doesn't create the workload, and the error shows both entries.
- **A [placeholder](../../../../rfcs/0009-credential-brokering/rules.md#placeholders) has `generate` or `value`,** and not both. `generate` needs a secret type that can make one. A name in `envNames` can't be one that the spec sets or that another entry has. afakt's own names, such as `SSL_CERT_FILE`, are out too. A `gitSigning` or `gitPush` entry has no placeholder.
- **A workload has at most one `gitSigning` entry.**

[Tasks and conversations](../../agents/tasks-and-conversations.md#names-below-the-types) has the rules for the objects of agents.

## Limits

| What | Limit |
| --- | --- |
| The document | 256 KiB, 16 levels of nesting, and 4,096 values |
| Entries in a list | 128. For add-ons, 16, and for `credentials`, 32 |
| Virtual CPUs | 1 to 1,024 |
| Memory | Up to 1 TiB |
| A duration | More than zero, and up to 365 days, unless a field has a lower limit |
| A path | 4,096 characters |
| An argument, a variable | 65,536 and 32,768 characters |
| An image reference | 512 characters |

These numbers only bound the document. Policy sets the real ones for containers, CPUs, and memory.

afakt checks the size first. Then it checks for excess nesting or values, duplicate names in an object, and invalid UTF-8. The schema comes next, and then the preceding rules. A document that breaks the schema doesn't get to the rules, so a second try can show new problems. afakt reports up to 64 of them at once, each with its place in the document:

```text
/containers/0/mounts/0/volume: names no volume
```
