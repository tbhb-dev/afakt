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
- **A mount refers to an entry in `volumes`.** Paths are unique among the mounts of a container, and names are unique among the volumes.
- **An init container can't be the default container.**
- **Only the main container of an `empty` workload has `hold`.** There it's always true. The spec can leave it out, but can't set it to false. [`start --hold`](../lifecycle.md#start) keeps any workload open for one boot, and doesn't change the spec.
- **afakt resolves a tag to a digest once,** when it creates the workload. A restart never picks up a newer image. An `image` volume always needs a digest.
- **Containers are final at creation.** An image arrives as a disk that the host attaches, because the guest can't pull one. The exceptions are `editor` and `debug-ID`, which afakt adds on request. A spec can't use those names. A later `start` can have another command (proposed), but no other image.

## Limits

| What | Limit |
| --- | --- |
| The document | 256 KiB, 16 levels of nesting, and 4,096 values |
| Entries in a list | 128. For add-ons, 16 |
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
