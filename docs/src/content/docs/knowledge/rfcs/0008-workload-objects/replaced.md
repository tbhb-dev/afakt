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
sidebar: {label: Dropped and replaced, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dropped and replaced

afakt has no code for old behavior. Each part goes in one step, and this list is for review before anybody builds it.

| Part of today's design | What happens | Reason |
| --- | --- | --- |
| `/input`, `/context`, and `/output` as fixed folders of each workload, with their mounts, variables, Landlock paths, and `run_files` | Dropped. The agents layer can mount ordinary volumes instead, and the second RFC says which | The operator decided that these folders are no special cases for workloads |
| `carry_over` | Dropped | The disks keep the conversation and the harness's notes. A new task or conversation gives a fresh start |
| A new home folder for each launch | Replaced by [fresh read-only files](security.md) and a trial for each harness | The home folder is one of the volumes that come back |
| `other_llm_profiles` | Dropped | Somebody changes a conversation's profile instead, and a task needs only one |
| A message's choice of `harness`, `llm_profile`, `model`, `effort`, `carry_over` | Replaced by a change of the conversation's profile. Root stays a choice of a message | One way to change what a conversation runs |
| `start` for people, and `start --hold` and `start -c` | Dropped | Only the server creates instances. A launcher's hold stays |
| `stop` for people, and `stop -c` | Replaced by cancel for a task, interrupt for a conversation, and `delete` or `kill` for a one-off workload | A stop-and-start sandbox isn't wanted |
| `restart` for people, and `restart -c` | Dropped | A restart policy still restarts a container that fails |
| `pause` and `unpause` for people | Dropped. A quarantine still pauses the machine | afakt never suspends a turn |
| The field `type` with `empty`, `job`, `app`, and `temporal-worker` | Replaced by fields: `hold`, `command`, `restart_policy`, and `security`. `Job` comes later as a type | Each value only set defaults |
| `--type`, and `type=` filters for `prune` and `list` | Dropped with the field | |
| The workload state `exited`, and `created` | Replaced by instance phases and workload phases | A boot ends, and the workload lasts |
| `exec` and `shell` after a command has ended, after a `start` | Replaced by a refusal | There's no `start` |
| Lease generation | Replaced by the instance number | |
| Disk generation of a workspace | Replaced by `disks_version` | It counts the set |
| `ParkWorkload` | Dropped | The workload stores its disks |
| Workspace suspend and resume, and the auto-suspend delay | Replaced by a conversation's idle stop and the workload's stored copies | |
| `StartAgain` for launchers | Replaced by an operation for a new instance of the caller's own workload | |
| The row of a start | Replaced by `WorkloadInstance` | |
| A lease that terminates a workload | Replaced by a lease that ends an instance | A conversation must keep its files |
| Partial specs under the name *template* | Renamed to workload defaults | [Template](workloads.md#the-template) now means something else |
| `POST /agents` and the `Agent` object | Replaced by `AgentTask` and `AgentConversation` | |
| *A launch of another user, level, or provider gets a new workload* | Replaced by a new instance, except that [a new provider](workloads.md#provider-user-and-security-level) needs an answer first | afakt keeps the files |
| *Rights only shrink* and *a provider list only shrinks* | Replaced for conversations by recorded changes of the profile | The operator decided that a conversation can gain rights |
| *`max` never rises* | Replaced for conversations | The same |
| A warm machine for a resumed workspace | Later | Nobody has tried to attach a kept root filesystem to a machine that already runs |
| `work_key` for a task | Later | It comes with work management |
| A person's own sandbox that stops and starts | Dropped | The operator doesn't want it |
| Secrets as environment variables or files | Not designed | The operator doesn't want them |

**RFC 0003 doesn't lose any command.** It covers `exec`, `shell`, `run`, and `create --repo`, which all stay for one-off workloads. Where it stops a workload after a disconnect of `run`, the instance ends, and the workload is `finished`.
