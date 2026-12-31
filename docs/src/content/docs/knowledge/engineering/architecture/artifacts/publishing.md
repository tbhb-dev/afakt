---
type: Architecture
title: Publishing artifacts
description: How an agent's files get to the server, the operations with their input, result, and errors, and the files that a task names.
x-afakt-id: 01mb1byvtwfxw8epjqfy85ewr7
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
sidebar: {order: 3}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/artifact-from-task.yaml
    - ../../../../../../requirements/server/artifact-newer-version.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publishing artifacts

A file in a workload becomes an artifact in one of two ways. The agent publishes it while it works, or the task names it and afakt publishes it at the end. Both give the same kind of record. This page is for people and agents who build them. The whole page is a proposal.

## Ways for the content

afakt's server for the Model Context Protocol (MCP) runs in `afakt-server`, outside the workload. A tool that gets the path of a file can't open it there. How do the bytes get out?

| | A command for the content, tools for the rest (recommended) | Tools only | A tool that reads through the guest |
| --- | --- | --- | --- |
| How | `af artifact upload` in the workload sends the files to the server's API | The agent writes the content into the tool's arguments | The agent gives a path. The server gets the file from the guest agent with [`fs.read`](../workloads/vm-control-api.md#files-and-repository-operations) |
| Cost in tokens | Only the command | The whole content, once more as output. For a page of 100 KB, that's about 30,000 tokens (estimated) | Only the path |
| Images and other binary files | Yes | Only as text that's a third longer | Yes |
| Size | [afakt's limits](model.md#limits) | Whatever the model can write in one answer | afakt's limits |
| Works without shell commands | No. Where the hook runs, the harness needs an entry for the command in its [list of allowed commands](../agents/spec/allowed-commands.md) | Yes | Yes |
| Needs | `af` in the image, and `api.afakt.internal` | The MCP server | The MCP server, and a new request from the server into a running workload |
| Can fail halfway | The command sees it, and can try again | The harness sees an error of the tool | The call has to wait for the transfer. In trials, Codex and `agy` stopped long calls after 285 and 165 seconds until [their time limit was longer](../agents/spec/rendering.md#tools-from-the-gateway) |

**Recommendation: the command.** It fits what agents do anyway, and a script or a test can call it too. The command works without a credential, because the connection already says [which workload sends the request](../agents/identity.md#attribution-of-a-request).

**An agent without shell commands** can still publish through files that [its task names](#files-that-a-task-names). Later, it gets the third way as a tool, `artifacts_publish`. That one needs a new request from the server into a running workload.

**The recommended way works with each harness.** In a test in a workload, Claude Code, Codex, and `agy` each completed tool calls through `mcp.afakt.internal`. Codex had a session with version `2025-06-18` of the protocol, and the other two used `2026-07-28` without one. The tools below work in both. For the command, a harness needs its shell tool, which each of the three has.

## The way of an upload

1. `af` reads the folder and checks [the paths](model.md#paths). It doesn't follow links, but says which ones it left out.
2. One request goes to `https://api.afakt.internal/api/v1/artifacts` or `…/artifacts/ID/versions`. It starts with a JSON part, which has the title, the entry, and the base. After that, each file is a part with its path.
3. Over the supervisor's connection, the [proxy](../workloads/network-egress.md#internal-names) passes the request on.
4. From the connection, the server knows the launch and its agent. Then it [publishes the version](storage.md#publishing-a-version).

The body isn't an archive, so nobody on the host has to unpack one from a guest. **A program in the guest can also send any other request, without `af`.** The server checks each path and size again.

The proxy refuses `api.afakt.internal` until the API can tell which launch sends a request. Until then, only a person publishes, over the server's Unix socket.

## Operations

Each exists once, as a use case of the server. A route, a command, and a tool only translate it.

| Operation | Input | Result | Its own errors |
| --- | --- | --- | --- |
| `create` | Files, `title`, optional `entry` and `note` | ID, version 1, address | `EntryMissing`, `PathInvalid`, `TooLarge`, `TooManyFiles`, `TooManyArtifacts`, `ProjectFull` |
| `upload` | Files, artifact, `base`, optional `entry` and `note` | The new version, address | The same without `TooManyArtifacts`, and [`VersionOutdated`](model.md#two-writers) |
| `list` | Optional owner, `kind`, and whether it's promoted | Artifacts, the newest change first, in pages | None |
| `view` | Artifact, optional version | The record, its versions, and the list of files | `VersionExpired` |
| `download` | Artifact, and optionally a version or a path | The files | `VersionExpired` |
| `edit` | Artifact, `title`, `revision` | The record | `RevisionMismatch` |
| `delete` | Artifact, `revision`, and `purge` for a person | Nothing | `RevisionMismatch` |
| `restore` | Artifact, an older version, `base` | The new version | `VersionOutdated`, `VersionExpired` |
| `promote` | Artifact, `revision` | The record | `AlreadyPromoted`, `RevisionMismatch` |

Any of them can also fail with `NotFound`, `NotAllowed`, `StoreUnavailable`, `StoreFull`, or `AuditUnavailable`. An artifact of [another project](access.md#who-may-do-what) is `NotFound`. The commands and tools also take an address in place of an ID, because a person may paste one into a prompt.

| Operation | `af`, for an agent | Tool, for an agent | `afakt`, for a person |
| --- | --- | --- | --- |
| `create`, `upload`, `download` | `af artifact create`, `upload`, `download` | None, but a [description](#instructions-for-the-agent) has the commands | The same words after `afakt artifact` |
| `list` | `af artifact list` | `artifacts_list` | `afakt artifact list` |
| `view` | `af artifact view` | `artifacts_view` | `afakt artifact view` |
| `edit` | `af artifact edit` | `artifacts_edit` | `afakt artifact edit` |
| `delete` | `af artifact delete` | `artifacts_delete` | `afakt artifact delete` |
| `restore`, `promote` | None | None | `afakt artifact restore`, `promote` |

- **More tools aren't necessary at first.** Each tool's description takes room in every conversation, also in one that never publishes anything.
- **`download` writes into a new folder,** and never over a file that's there. For a person, [the rules for unpacking](../workspaces/trust.md#unpacking-for-a-person) hold too.
- **`create` sends a key** that's new for each call of the command. A repeated request then finds the first artifact.
- **`afakt artifact open`** isn't an operation. It [opens the browser](serving.md#signing-in), signed in for one artifact.

### An example

```console
$ af artifact create report --title "Slow tests"
artifact_01mb1byvtef3tsmbymgjc1dtx0 version 1
http://01mb1byvtef3tsmbymgjc1dtx0.artifacts.localhost:8083/

$ af artifact download artifact_01mb1byvtef3tsmbymgjc1dtx0 --to report
version 1, 3 files

$ af artifact upload report --artifact artifact_01mb1byvtef3tsmbymgjc1dtx0 --base 1 --note "Correct the second table"
artifact_01mb1byvtef3tsmbymgjc1dtx0 version 2
```

With `--json`, the same data comes as one object.

## Instructions for the agent

An agent can only use what it knows about:

- **One sentence in its instructions.** afakt adds it if the agent may publish, by the harness's own way for [instructions](../agents/spec/rendering.md#instructions): "To show a person a page, an image, or a file, run `af artifact create PATH --title TITLE`, and put the address into your answer."
- **The descriptions of the tools.** The one of `artifacts_list` has the commands for the content.

`af artifact create --help` has the rest, for the moment when an agent needs it. A page can't load anything from outside, so its libraries have to be in the folder. Links to other sites need `target="_blank"`.

An agent without the right gets neither the sentence nor the tools that write. If it runs the command anyway, the error `NotAllowed` points to the setting in its profile.

## Files that a task names

A task's result is an answer in text or data, and its code is the workspace's patch. Everything else goes into the workload's output, the folder `/mnt/workload/output`. [A workload's input and output](../workloads/input-output.md) describes it, with the field `output` of a workload's spec. **A task can name files in there that become artifacts.** The others stay in the output, for a later step.

For that, the spec of a task has a list, `artifacts`:

| Key | Meaning | Left out |
| --- | --- | --- |
| `name` | The entry's name in the result, once in each task | Refused |
| `path` | A file or a folder, below the output folder | Refused |
| `title` | The title of a new artifact | The `name` |
| `entry` | The [entry file](model.md#entry-file) of a folder | The usual choice |
| `updates` | The ID of an artifact that gets a new version | A new artifact |
| `required` | Whether the task fails without it | `true` |

The agents layer turns the output on for such a task, and tells the agent about the folder. The result has `artifacts` too, and gives for each name the artifact and the version, or the reason why there's none.

**The server never opens the archive of an output,** because a guest wrote it. For that reason, a small workload publishes the files:

1. The agent's workload ends, and the server has its output.
2. The agents layer starts another workload for the same launch. The task owns it, beside the one that the agent ran in. It has that output as its `input`, but no model, repository, or credentials. It reaches only `api.afakt.internal`.
3. For each path, it runs `af artifact create`, or `af artifact upload` for an artifact in `updates`. From here on, it's [an ordinary upload](#the-way-of-an-upload) and has the same limits. The version's `madeBy` is the agent and its launch.
4. The launch ends after that, and its result has the artifacts.

**The server accepts from this workload only the entries that the task names:** one new artifact for each, or one version of the artifact in `updates`. That holds whatever `artifacts.write` says, because the task's author asked for these files. The agent's other rights don't apply here, since the files come from a guest that could be hostile.

This costs the start of one more virtual machine, but only for a task with `artifacts`. In exchange, the workloads layer doesn't have to know artifacts, and an upload is the only way into the store. Links and special files don't come along, because the output leaves them out.

These cases need a rule:

| Case | What happens |
| --- | --- |
| A required path is missing or too large | The launch is `Failed` with `OutputMissing` or `OutputTooLarge`. The other paths still become artifacts |
| The launch fails, or runs out of time | afakt still publishes what's in the output, and the result says that the launch failed |
| The output is `Failed` with `OutputLost` | There's nothing to publish, and the result says so |
| The workload that publishes fails | The output is still in the server, so afakt starts it once more. After that, the launch is `Failed`, and a person can still get the files from the output |
| The agent has already published the same files in this launch | The result names that version, and no second artifact appears |
| `updates` names an artifact that got another version since the launch started | The files become a new artifact of the agent. The result has `VersionOutdated`, and the work isn't lost |
| `updates` names an artifact that the agent may not change | The server refuses the task at its creation |

**In a conversation, the agent publishes while it works.** Each turn has an output too, but nothing in there becomes an artifact by itself.

If the caller needs data to act on, that belongs into the answer, which a task can check with a JSON Schema. An artifact is for people, and afakt never checks what's in it.

## Needs from afakt's MCP server

That server gets a design of its own. For artifacts, it has to provide:

- the launch and its agent for each call, from the server's records and never from an argument,
- a list of tools that depends on the agent's rights, fixed for a launch,
- one form for errors with a code and fields, so that `VersionOutdated` can say which version is the newest,
- the same use cases as the API, with the same check of rights and the same audit record.
