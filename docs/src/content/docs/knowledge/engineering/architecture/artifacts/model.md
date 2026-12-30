---
type: Architecture
title: Artifacts and versions
description: The parts and versions of an artifact, what happens with two writers at once, the limits, and how long afakt keeps each part.
x-afakt-id: 01mb1byvtef3tsmbymgjc1dtx0
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T17:10:00Z"
tags: [afakt, artifacts, architecture]
sidebar: {order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/artifact-version-unchanged.yaml
    - ../../../../../../requirements/server/artifact-newer-version.yaml
    - ../../../../../../requirements/server/artifact-over-limit.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Artifacts and versions

An artifact is one record in one project. It has a title and any number of versions. This page describes its parts, and what happens when two agents change it at once. The whole page is a proposal.

## Parts of an artifact

| Field | Contents |
| --- | --- |
| `id` | `artifact_` and 26 characters. The last 16 are random, and afakt never uses an ID twice |
| `project` | The project that it's in. That never changes |
| `title` | Up to 200 characters, without line breaks. It can change, and it doesn't have to be unique |
| `owner` | The agent that created it. After a [promotion](access.md#promotion), it's the project. An artifact that a person creates belongs to the project from the start |
| `createdBy`, `createdAt` | The first maker. That stays after a promotion |
| `newestVersion` | A number, from 1 on |
| `kind` | `page`, `document`, `image`, `data`, or `other`. It follows from the entry file of the newest version, and nobody sets it. Lists use it for an icon and a filter |
| `revision` | Grows with every change to the record, for `ETag` and `If-Match` |

[Agent tasks and agent conversations](../agents/tasks-and-conversations.md) are separate records. The owner of an artifact can be either.

## Versions

**A [version](../../../terms/artifact-version.md) is a set of files with one entry file.** The entry is the file that opens first. [Nothing in a version ever changes](../../../../../../requirements/server/artifact-version-unchanged.yaml), neither its files nor its list of them.

| Field | Contents |
| --- | --- |
| `number` | 1, 2, 3, and so on, for each artifact |
| `entry` | The path of the entry file |
| `files` | The list of files. Each entry has the path, the SHA-256 digest, the size, and the media type |
| `base` | The version that this one builds on. The first has none |
| `note` | One line about the change, up to 200 characters, if the maker gave one |
| `restricted` | Whether the viewer [shows only text and images](serving.md#artifacts-of-an-agent-that-cant-send-anything-out). It comes from the maker's network rules at the publish |
| `madeBy` | The agent and its launch from the server's own records, or the person |
| `createdAt` | The time on the server |

- **Each version is complete.** An upload always has every file, also those that didn't change. They don't take more room, because [the store](storage.md#names-in-the-store) has each content once in a project.
- **The same files again don't make a version.** If the files, the entry, and the base are those of the newest version, the server returns that one. For that reason, a client can repeat an upload after a lost answer.
- **Any file is fine.** HTML is the interesting one, because it can have scripts. Markdown, images, tables, and archives work too.

### Entry file

`--entry` names it. Without that, it's the only file, or else `index.html`, or else `index.md`. If none of these exists, the server refuses the publish with `entry-missing`.

### Paths

A path is relative, with `/` between its parts, and has up to 512 bytes of UTF-8. The server refuses a version with one of these, and names the path:

- an empty part, `.` or `..`, a backslash, or a control character,
- two paths that differ only by upper and lower case, because a Mac couldn't keep both,
- a path that starts with `_afakt/`, which [serving](serving.md#paths) needs for itself.

Links in the workspace don't become links in a version. The command follows none of them, and says which ones it left out.

### Media types

**The server picks the media type from the end of the file's name,** by a fixed list. The agent can't choose it, and the content doesn't matter. An unknown ending gets `application/octet-stream`, which a browser only downloads.

## Two writers

**A publish says which version it builds on,** and the server [refuses it](../../../../../../requirements/server/artifact-newer-version.yaml) if that isn't the newest one. Without that, the second of two agents would undo the work of the first, and nobody would notice.

The refusal is `version-outdated`. It says what to do next:

```text
version-outdated: version 3 is the newest, and you built on version 2.
Get it with: af artifact download artifact_01mb1byvtef3tsmbymgjc1dtx0 --to newest
Put your change into it, and upload it with --base 3.
```

The JSON form has `newestVersion`, `madeBy`, and `createdAt` as fields. The agent merges, because only it knows what it wanted to change. afakt never merges files. It doesn't lock an artifact either, because an agent that crashes would leave the lock behind.

**The check and the new version are one transaction.** If ten uploads arrive with `--base 2`, one becomes version 3.

**`restore` brings back an older version.** It makes a new version with the files of the old one, without an upload. Version 5 can then have the same files as version 2. History only ever grows.

## Limits

Each number is a proposal and a setting of the server, under `[artifacts]`:

| Setting | Default | [Over it](../../../../../../requirements/server/artifact-over-limit.yaml) |
| --- | --- | --- |
| `max_file_size` | 64 MiB | `too-large`, with the path |
| `max_version_size` | 256 MiB | `too-large`. That's also the size of the [largest archive](../workspaces/contents.md#the-archive-of-the-files) from a workload |
| `max_version_files` | 1,000 | `too-many-files` |
| `max_project_size` | 10 GiB, each content counted once | `project-full`, and deleting something helps |
| `max_agent_artifacts` | 100 for each agent | `too-many-artifacts` |
| `max_publishes` | 60 an hour for each agent | `429` with `Retry-After` |
| `keep_versions` | 50 for each artifact | The upload works, and [the oldest version loses its files](#how-long-afakt-keeps-them) |

The server counts the bytes while they arrive, and stops at the limit. It doesn't rely on a size that the client announces. A folder store also refuses a publish that would leave less than 1 GiB free on the disk.

## How long afakt keeps them

| What | How long |
| --- | --- |
| An artifact of an agent | As long as the agent, unless somebody [promotes it](access.md#promotion) or deletes it earlier |
| A promoted artifact | Until a person deletes it |
| The newest 50 versions of an artifact | As long as the artifact |
| Older versions | Their files go. The version's record stays, with its maker and its digests, and the viewer gets `410` for it |
| Files that no version has | [7 more days](storage.md#removing-unused-files) |
| The ID of a deleted artifact | Forever, so that the viewer gets `410` and not somebody else's page |

An agent has no end of its own, so an artifact doesn't go because of its age. The size of a project is the limit instead.

## Words

A release has files that people call artifacts too, and so does a registry. To keep them apart:

| Term | Meaning |
| --- | --- |
| [Artifact](../../../terms/artifact.md), alone | What this design describes |
| [Release artifact](../../../terms/release-artifact.md) | A file of a release. Only the pages about releases may leave out the first word |
| Open Container Initiative (OCI) artifact | A file in a registry, always with the word OCI in front |
| [Artifact version](../../../terms/artifact-version.md) | One version of an artifact. A release has a version too, so pages that have both write the whole term |
| Publish | What an agent does with an artifact. The noun [publication](../../../terms/publication.md) belongs to releases |
