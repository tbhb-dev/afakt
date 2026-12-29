---
type: RFC Page
title: What changes after approval
description: The architecture pages, requirements, and terms that have to change once the RFC is approved.
x-afakt-id: 01mb1ab3k0fmttvsh2k2688ts8
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, workspaces]
sidebar: {label: After approval, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What changes after approval

This RFC doesn't change architecture pages, requirements, or terms. Those follow once the operator approves it. The manual describes `main`, and changes with the code.

## Architecture pages

All paths are under `engineering/architecture/`, with their diagrams.

| Pages | What changes |
| --- | --- |
| `workloads/model.md`, `lifecycle.md` | Workload and instance, phases, counters, a lease for each instance, and `lost` for instances. Workload types and `start` and `stop` for people go away |
| `workloads/spec/index.md`, `fields.md`, `rules.md`, `templates.md` | `WorkloadSpec` without `type`, what a change of each field does, and workload defaults |
| `workloads/spec/volumes.md`, `resources.md`, `container-filesystem.md`, `vm-disks.md` | Disks and root filesystems come back, and the home folder belongs to the workload |
| `workloads/container-filesystem.md`, `container-init.md`, `command-execution.md`, and `agents/spec/` | `/input`, `/context`, and `/output` go, with their variables. The second RFC says how files leave a workload |
| `workloads/spec/fields.md`, `network-credentials.md` | The field `credentials`, once its RFC is there |
| `workloads/container-hardening.md`, `container-init.md`, `container-images.md`, `security-presets.md` | [The fresh mounts](security.md) and the refusals for restrictions |
| `workloads/scheduling.md`, `launchers.md`, `workflows/` | An instance replaces the start row, and `StartAgain` and exclusive use change |
| `workloads/supervision.md`, `vm-init.md`, `vm-control-api.md`, `identity.md`, `command-execution.md`, `network-credentials.md`, `network-ingress.md`, `containment.md`, `vm-images.md` | Instance numbers in place of lease generations, hydration modes, saving as one set, and refusals for a finished workload |
| `workspaces/index.md`, `contents.md`, `suspend-and-resume.md`, `trust.md`, `lifecycle.d2` | [The table on storage](storage.md#changes-to-the-workspace-designs) |
| `agents/index.md`, `execution.md`, `identity.md` | Tasks and conversations, the workload's owner, one principal for each instance, and rights that can change |
| `agents/spec/`, all pages | `AgentProfileSpec`, the routes, launches, and no later launches with `carry_over` |
| `agents/workflows/agent-dispatcher.md` | Tasks and conversations, and continuations |
| `05-building-block-view.md`, `06-runtime-view.md`, `08-crosscutting-concepts.md`, `09-architecture-decisions.md`, `10-quality-requirements.md`, `11-risks-and-technical-debt.md` | The words for workload states, launches, and fencing tokens, and the new risks |
| `work-management/workflows/`, `audit/claims.md`, `alarms/faults-without-alarm.md` | Names of the routes, phases, and faults |

Fault pages with `start`, `stop`, suspend, resume, or a lost workload follow the pages above. The [minimal supervisor environment](../../engineering/security/controls/minimal-supervisor-environment.md) control may need the same words.

## Requirements

| Requirement | What changes |
| --- | --- |
| `server/interrupted-turn` | afakt doesn't send the turn's message again. A task may get one new message about the interruption |
| `server/later-launch-keeps-restrictions` | The profile in force, not the agent's spec |
| `server/other-agent-new-workload` | Only another task or conversation, or a one-off workload, gets a new workload. User, level, and account need a new instance |
| `server/suspend-unused-workspace` | An idle conversation's instance ends, and the server stores the disks |
| `server/one-resume` | One open instance for each workload, and one holder for each workspace |
| `server/delete-busy-workspace` | The server refuses a delete while a workload uses the workspace, or while a copy is under way |
| `server/delete-workspace-key`, `server/keep-workspace-images` | The key of the disk, and images of free and held workspaces |
| `server/request-without-launch`, `launch-of-a-stream` | The boot is an instance, and the case of `start --hold` goes |
| `server/stop-all-work` | Ends instances |
| `server/agent-goes-on`, `retried-launch` | A continuation is a new launch of the task |
| `worker/fresh-harness-files` | Replaced: each file that enforces a restriction comes fresh and read-only from outside the kept disks, and no file on a kept disk removes a restriction |
| `worker/resume-with-files`, `disks-until-saved`, `check-stored-copy`, `encrypt-before-leaving` | The workload's disks, each with its key, and the set |
| `worker/ended-workload-is-lost` | The instance is `lost` |
| `worker/second-start` | A new instance. Empty disks only for new disks |
| `workload/not-root` | Root for one launch gives a new instance. `max` can rise in a conversation |
| `ended-workload-files` | No `start`. A finished workload keeps its files, and a conversation's next instance has them |
| `server/run-files-limit`, `server/drafts-in-result`, `workload/run-files-read-only`, `worker/files-of-this-launch` | Volumes of the agents layer in place of `/input`, `/context`, and `/output`, as the second RFC has them |
| `supervisor/time-limit` | The lease ends the instance, and the disks stay |
| `supervisor/patch-at-end`, `files-at-end`, `no-part-of-a-patch`, `no-part-of-the-files` | The end of an instance |
| `command-line-tool/workload-commands/start-command/start-keeps-files`, `stop-workload` | Removed with `start` and `stop` |
| `command-line-tool/workload-commands/stop-everything`, `view-command/view-end-reason`, `list-command/list-workloads` | Instances and phases |

afakt needs new requirements for these:

- Only the server creates an instance, and it refuses writes from an older one.
- A workload with an owner refuses changes from anybody else.
- The next instance has the root filesystem and each volume on a disk.
- A disk never has a second writer.
- People can read the output of an earlier instance until somebody deletes the workload.
- A removed credential stops working under the running instance.
- A task continues once after a crash, and a conversation waits.
- Only the operator or the creator changes a conversation's profile, and grants no more than they have.

## Terms

| Term | What changes |
| --- | --- |
| `workload`, `workspace` | New definitions |
| `agent`, `agent-launch`, `agent-launch-continuation`, `agent-spec`, `agent-profile`, and `agent-session` | Tasks and conversations, and a launch in one instance |
| `launch-binding`, `fencing-token` | Instances |
| `workspace-suspension`, `workspace-resume`, `auto-suspend-delay`, `hydration` | The workload's storage and an idle conversation |
| `warm-pool`, `workload-runner`, `workload-dispatcher` | One instance |
| `carry-over` | Removed |
| New | `workload instance`, `workload template`, `workload defaults`, `agent task`, `agent conversation`, `disks version` |
