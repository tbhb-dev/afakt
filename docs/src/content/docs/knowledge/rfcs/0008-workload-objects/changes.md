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
sidebar: {label: After approval, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What changes after approval

This RFC doesn't change architecture pages, requirements, or terms. Those follow once the operator approves it. The manual describes `main`, and changes with the code.

## Architecture pages

All paths are under `engineering/architecture/`, with their diagrams.

| Pages | What changes |
| --- | --- |
| `workloads/model.md`, `lifecycle.md` | Workload and instance, phases, counters, a lease for each instance, and `Lost` for instances. Workload types and `start` for people go away, and `stop` stays for one-off workloads |
| `workloads/spec/index.md`, `fields.md`, `rules.md`, `templates.md` | `WorkloadSpec` without `type`, and what a change of each field does. `templates.md` goes |
| `workloads/spec/volumes.md`, `resources.md`, `container-filesystem.md`, `vm-disks.md` | Disks and root filesystems come back, and the home folder belongs to the workload |
| `workloads/container-filesystem.md`, `container-init.md`, `command-execution.md`, and `agents/spec/` | [`input` and `output`](input-output.md) replace the fixed folders `/input` and `/output` and their variables, and `/context` goes. An agent has no declared drafts anymore |
| `workloads/spec/fields.md`, `network-credentials.md` | The field `credentials`, once its RFC is there |
| `workloads/container-hardening.md`, `container-init.md`, `container-images.md`, `security-presets.md` | [The files that a boot takes fresh](security.md#files-that-a-boot-takes-fresh) |
| `workloads/linux-vmm.md`, `macos-vmm.md`, `windows-vmm.md`, `supervision.md`, `vm-control-api.md` | Saving and restoring memory, and freezing the guest's file systems |
| `workloads/add-ons.md`, `security-presets.md` | `resolved_addons` and `resolved_security` go. The instance's `status` [has those facts](workloads.md#spec-and-status) |
| `workloads/launchers.md` | What `Wait` returns has the output, and `run_files` goes |
| `workloads/scheduling.md`, `launchers.md`, `workflows/` | An instance replaces the start row, and `StartAgain` and exclusive use change |
| `workloads/supervision.md`, `vm-init.md`, `vm-control-api.md`, `identity.md`, `command-execution.md`, `network-credentials.md`, `network-ingress.md`, `containment.md`, `vm-images.md` | Instance numbers in place of lease generations, hydration modes, saving as one set, and refusals for a finished workload |
| `workspaces/index.md`, `contents.md`, `suspend-and-resume.md`, `trust.md`, `lifecycle.d2` | [Workspaces](workspaces.md) and [the table on storage](storage.md#changes-to-the-workspace-designs) replace them. Images wait for the design of prebuilt workspaces |
| `agents/index.md`, `execution.md`, `identity.md` | No resolved version of a spec anymore. Tasks and conversations, the workload's owner, one principal for each instance, and rights that can change |
| `agents/spec/`, all pages | `AgentProfileSpec`, the routes, launches, and `continuationPolicy` for a task and for a conversation. In `later-launches.md`, a reviewer starts from a snapshot instead of taking over a workspace |
| `agents/workflows/agent-dispatcher.md` | Tasks and conversations, and continuations |
| `05-building-block-view.md`, `06-runtime-view.md`, `08-crosscutting-concepts.md`, `09-architecture-decisions.md`, `10-quality-requirements.md`, `11-risks-and-technical-debt.md` | The words for workload states, launches, and fencing tokens, and the new risks |
| `work-management/workflows/build/`, `work-management/pulls.md` | The [stages](snapshots.md#the-build-workflow) in place of `committing` and `pushing`, and no more open question about checks before the push |
| `work-management/workflows/`, `audit/claims.md`, `alarms/faults-without-alarm.md` | Names of the routes, phases, and faults |

Fault pages with `start`, `stop`, suspend, resume, or a lost workload follow the pages above. New ones cover a conversation that won't load under another account, saved memory that a worker can't restore, a missing key for it, an incomplete set of disks, a harness that can't read its conversation, a task that has used up its continuations, a snapshot whose copy or upload fails, a worker that's lost before it has stored one, a hook that fails or changes files, a refused push, an output that failed or got lost, an output that waits for the server, an input whose digest the server no longer has, and an input that a guest refuses. The [minimal supervisor environment](../../engineering/security/controls/minimal-supervisor-environment.md) control may need the same words.

## Requirements

| Requirement | What changes |
| --- | --- |
| `server/accepted-launch` | The answer to a new task still has the launch's ID beside the agent's. For a conversation, the answer to its first message has it |
| `server/interrupted-turn` | afakt doesn't send the turn's message again. A task may get one new message about the interruption |
| `server/later-launch-keeps-restrictions` | The profile in force, not the agent's spec |
| `server/other-agent-new-workload` | Only another task or conversation, or a one-off workload, gets a new workload. User, level, and account need a new instance |
| `server/suspend-unused-workspace` | An idle conversation goes through its stages |
| `server/one-resume` | One open instance for each workload |
| `server/delete-busy-workspace` | Removed. A workspace goes with its workload, and never alone |
| `server/delete-workspace-key`, `server/keep-workspace-images` | The key of each disk goes with the workload. Images wait for the design of prebuilt workspaces |
| `run-rm` | No earlier workspace that it could keep |
| `command-line-tool/workload-commands/same-as-server` | No exception for the workspace after a delete or a prune, because both ways now delete it |
| `command-line-tool/workload-commands/delete-command/delete-keeps-workspace` | Removed. The delete takes the workspace too, and can take a snapshot first |
| `command-line-tool/workload-commands/copy-repository-in`, `create-command/failed-repository-copy`, `server/no-git-without-repository`, `server/repository-from-the-record`, `workload/workspace-writable` | The [sources of a workspace](workspaces.md#sources), and its owner |
| `server/request-without-launch`, `launch-of-a-stream` | The boot is an instance, and the case of `start --hold` goes |
| `server/stop-all-work` | Ends instances |
| `server/account-at-its-limit` | Launches wait only if no other account on the agent's list is free, or if the task or conversation names this one |
| `server/agent-goes-on`, `retried-launch` | After a limit, the work goes on with another account of the list at once, and only waits if none is free. A continuation is a new launch of the task. It has the same conversation, unless the caller chose another `continuationPolicy` |
| `worker/fresh-harness-files` | Replaced: afakt's own files for the harness are new at each boot, and the rest of the home folder stays |
| `worker/resume-with-files`, `disks-until-saved`, `check-stored-copy`, `encrypt-before-leaving` | The workload's disks, each with its key, and the set |
| `worker/ended-workload-is-lost` | The instance is `Lost` |
| `worker/second-start` | A new instance. Empty disks only for new disks |
| `workload/not-root` | Root for one launch gives a new instance. `max` can rise in a conversation |
| `ended-workload-files` | No `start`. A finished workload keeps its files until their time runs out, and a conversation's next instance has them |
| `server/run-files-limit`, `server/drafts-in-result`, `server/invalid-draft`, `workload/run-files-read-only`, `worker/files-of-this-launch` | The [new folders, limits, and results](input-output.md) in place of `/input`, `/output`, and declared drafts. The second RFC has the part about `/context` |
| `supervisor/time-limit` | The time counts for each instance, without the time that it's suspended. The disks stay |
| `supervisor/patch-at-end`, `files-at-end`, `no-part-of-a-patch`, `no-part-of-the-files` | The end of an instance |
| `command-line-tool/workload-commands/start-command/start-keeps-files` | Removed with `start` |
| `command-line-tool/workload-commands/stop-workload` | Unchanged, for one-off workloads |
| `command-line-tool/workload-commands/stop-everything`, `view-command/view-end-reason`, `list-command/list-workloads` | Instances and phases |

afakt needs new requirements for these:

- Only the server creates an instance, and it refuses writes from an older one.
- A workload with an owner refuses changes from anybody else.
- The next instance has the root filesystem and each volume on a disk.
- A disk never has a second writer.
- People can read the output of an earlier instance until its time runs out.
- A conversation goes on from saved memory, or from its disks if that fails.
- Saved memory works once, and never with disks that changed since.
- afakt deletes files by age, and never those that a workload still needs.
- An interrupted task goes on with its conversation, or starts over, as `continuationPolicy` says.
- A changed harness gets what every harness before it left behind, as `continuationPolicy` says.
- A conversation goes on under another account, with its transcript in a file if the harness or the provider refuses to load it.
- A removed credential stops working under the running instance.
- A task continues once after a crash, and a conversation waits.
- A snapshot never changes, and has the files of one moment on every disk.
- A workload for an agent gets only `/workspace` from a snapshot.
- A reviewer gets a copy of the maker's workspace.
- The first instance fills a workspace, and later ones leave its files alone.
- After an interrupted clone, the next attempt starts with an empty disk.
- A delete with a snapshot waits until the server has stored it.
- A turn never passes with the results of the turn before, and each message has the output of its own turn.
- The worker keeps an output until the server has confirmed it.
- Results that don't fit their schema fail the output, and the caller learns why.
- An input has the files of one digest, also after a second try.
- The host never unpacks the files of an output, and never mounts their disk.
- Only the operator or the creator changes a conversation's profile, and grants no more than they have.

## Terms

| Term | What changes |
| --- | --- |
| `workload`, `workspace` | New definitions |
| `agent`, `agent-launch`, `agent-launch-continuation`, `agent-spec`, `agent-profile`, and `agent-session` | Tasks and conversations, and a launch in one instance |
| `launch-binding`, `fencing-token` | Instances |
| `workspace-suspension`, `workspace-resume`, `auto-suspend-delay`, `hydration` | The workload's storage and an idle conversation |
| `warm-pool`, `workload-runner`, `workload-dispatcher` | One instance |
| `carry-over` | Becomes `continuation policy`, for an interrupted task and for a conversation whose harness restarts |
| New | `workload instance`, `workload template`, `agent task`, `agent conversation`, `disks version`, `saved memory`, `retention`, `workload snapshot`, `workload input`, `workload output` |
