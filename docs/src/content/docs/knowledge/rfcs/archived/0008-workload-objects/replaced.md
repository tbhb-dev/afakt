---
type: RFC Page
title: Dropped and replaced
description: Each part of today's design that this RFC drops, replaces, or moves to later.
x-afakt-id: 01mb1ab210efaswwc1zwrj1c03
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents]
sidebar: {label: Dropped and replaced, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dropped and replaced

afakt has no code for old behavior. Each part goes in one step, and this list is for review before anybody builds it.

| Part of today's design | What happens | Reason |
| --- | --- | --- |
| `/input` and `/output` as fixed folders of each workload, with their variables and `run_files` | Replaced by [`input` and `output`](../../../engineering/architecture/workloads/input-output.md) in the spec, below `/mnt/workload` | The operator wants them as options, each with its own disk. Files that a caller uploads wait for the second RFC |
| `/context` as a fixed folder | Dropped. The second RFC says what agents get instead | The operator decided that it's no special case for workloads |
| Declared drafts of an agent, where each has a schema and a digest | Replaced by `resultsSchema` and the image of the output | One check for agents and all other workloads. Gone are a schema for every file, and the mark that says whether this launch changed it |
| A virtual machine that unpacks the archive of `/output` | Dropped | The guest of the next workload unpacks it |
| A lower limit for `/output` in an agent's profile | Replaced by `maxSizeBytes` in the template of the workload | One limit for agents and all other workloads |
| The mark `incomplete` on files that afakt read after a crash | Dropped | The turn is `Interrupted`, or the instance is `Lost`, and both already say it |
| `input` of a container | Renamed to `stdinContent` | It's what the main process reads from its standard input, and the workload now has an `input` |
| `carry_over` for each launch | Replaced by [`continuationPolicy`](../../../engineering/architecture/agents/tasks-and-conversations.md#continuation-policy) of a task or conversation | It matters after an interruption of a task, and after a change that restarts a conversation's harness |
| A new home folder for each launch | Dropped. afakt replaces [its own files](../../../engineering/architecture/workloads/kept-files.md#files-that-a-boot-takes-fresh) at each boot | The home folder is one of the volumes that come back, and the virtual machine is the boundary |
| Saving the harness's files after each turn | Dropped. The disks keep them, and the server has the transcript | One way to bring a conversation back |
| `other_llm_profiles` | Replaced by the list [`llmProfiles`](../../../engineering/architecture/agents/tasks-and-conversations.md#llm-profiles) of the agent's profile | The server picks from it, so that a limit of one account doesn't stop the work |
| A message's choice of `harness`, `llm_profile`, `model`, `effort`, `carry_over` | Replaced by a change of the conversation's profile. Root stays a choice of a message | One way to change what a conversation runs |
| `start` for people, and `start --hold` and `start -c` | Dropped | Only the server creates instances. A launcher's hold stays |
| `stop` for a task or conversation, and `stop -c` | Replaced by cancel for a task and interrupt for a conversation. `stop` of a one-off workload stays, and is final | A stop-and-start sandbox isn't wanted |
| `restart` for people, and `restart -c` | Dropped | A restart policy still restarts a container that fails |
| `pause` and `unpause` for people | Dropped. A quarantine still pauses the machine, and afakt suspends idle conversations by itself | afakt never suspends a turn |
| The field `type` with `empty`, `job`, `app`, and `temporal-worker` | Replaced by fields: `hold`, `command`, `restartPolicy`, and `security`, with [new defaults](../../../engineering/architecture/workloads/instances.md#the-template). `Job` comes later as a type | Each value only set defaults |
| `--type`, and `type=` filters for `prune` and `list` | Dropped with the field | |
| The workload state `exited`, and `created` | Replaced by instance phases and workload phases | A boot ends, and the workload lasts |
| `exec` and `shell` after a command has ended, after a `start` | Replaced by a refusal | There's no `start` |
| Lease generation | Replaced by the instance number | |
| The workspace as an object that remains after its workload, and `--discard` | Dropped. A [delete](../../../engineering/architecture/workspaces/volume.md#deletion) can take a snapshot first | A workspace is a volume of its workload |
| Copying a repository into a workload, as `main` does it | Replaced by [`git` and `folder`](../../../engineering/architecture/workspaces/volume.md#sources) in the spec | |
| Disk generation of a workspace | Replaced by `disksVersion` | It counts the set |
| `ParkWorkload` | Dropped | The workload stores its disks |
| Workspace suspend and resume, and the auto-suspend delay | Replaced by [the stages of an idle conversation](../../../engineering/architecture/workloads/instances.md#idle-conversations) and the workload's stored copies | |
| `StartAgain` for launchers | Replaced by an operation for a new instance of the caller's own workload | |
| The row of a start | Replaced by `WorkloadInstance` | |
| A lease that terminates a workload | Replaced by a lease that ends an instance | A conversation must keep its files |
| *The server makes the build's commit and pushes it*, and *an agent's work leaves only as a patch* | Replaced: the maker commits, and a [workload from its snapshot](../../../engineering/architecture/workloads/snapshots.md#the-build-workflow) pushes. The patch stays, to show the change | A signature belongs to a commit, and a patch doesn't have one |
| Named partial specs with versions, and `--template NAME` | Dropped | Each type exposes [the whole template](../../../engineering/architecture/workloads/instances.md#the-template) and sets its own defaults |
| `POST /agents`, and `Agent` as an object for callers | Replaced by `AgentTask` and `AgentConversation`. The `Agent` stays [inside the server](../../../engineering/architecture/agents/tasks-and-conversations.md#the-agent-behind-both) | |
| *A launch of another user, level, or provider gets a new workload* | Replaced by a [new instance](../../../engineering/architecture/workloads/instances.md#provider-user-and-security-level) | afakt keeps the files |
| *A workload keeps its hypervisor* | Replaced: an instance does | Stored disks work on another one |
| *The files of a finished workload stay until somebody deletes them* | Replaced by [deletion by age](../../../engineering/architecture/workloads/storage.md#deletion-by-age), once that's built | The operator wants it designed now |
| *Rights only shrink* and *a provider list only shrinks* | Replaced for conversations by recorded changes of the profile | The operator decided that a conversation can gain rights |
| *`max` never rises* | Replaced for conversations | The same |
| *A reviewer takes over the maker's workspace* | Replaced by a copy from a [snapshot](../../../engineering/architecture/workloads/snapshots.md#starting-from-one) | More than one reviewer can work at once, and the maker keeps its files |
| A warm machine for a resumed workspace | Later | Nobody has tried to attach a kept root filesystem to a machine that already runs |
| `work_key` for a task | Later | It comes with work management |
| A person's own sandbox that stops and starts | Dropped | The operator doesn't want it |
| Secrets as environment variables or files | Not designed | The operator doesn't want them |

**RFC 0003 doesn't lose any command.** It covers `exec`, `shell`, `run`, and `create --repo`, which all stay for one-off workloads. Where it stops a workload after a disconnect of `run`, the instance ends, and the workload is `Finished`.
