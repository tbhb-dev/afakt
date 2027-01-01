---
type: RFC Page
title: Results and changes
description: What agent result and agent diff give a caller, and who makes the patch and when.
x-afakt-id: 01mb7fhf6bedc9t5t0qav58akm
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T04:58:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:00:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, workloads]
sidebar: {label: Results and changes, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Results and changes

A caller learns of the end of a run in one step, and reads its output, result, and changes separately. This page is a proposal on top of the planned designs that it links.

## `af agent result`

Reads how a launch ended, and what it handed back. Reading doesn't change the launch.

```sh
af agent result agent_launch_01mb7f0000e008000000000001
af agent result agent_launch_01mb7f0000e008000000000001 --output-dir ./collected
```

```json
{"schema_version":"v1","launch":{"agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001","worker":"worker-example","workloadID":"workload_01mb7f0000e008000000000003","outcome":"Succeeded","reason":"","exitCode":0,"answer":"Fixed the test.","stderr":"","output":{"phase":"Succeeded","reason":"","message":"","results":{"tests":"pass"},"image":{"digest":"sha256:DIGEST","size":18841},"skippedFiles":0},"patch":{"size":4812,"sha256":"DIGEST"}}}
```

The fields come from a workload's [input and output](../../engineering/architecture/workloads/input-output.md):

| Field | Source |
| --- | --- |
| `answer` | The agent's final message, [up to 256 KiB](../../engineering/architecture/agents/spec/fields.md#the-result) |
| `output.results` | `/mnt/workload/output/results.json`, one JSON object of up to 64 KiB |
| `output.message` | The start of `/mnt/workload/output/failure`, if the agent wrote one |
| `output.image` | The size and digest of the stored files of the folder |
| `output.phase` and `output.reason` | The same `phase` and `reason` as in [`status.output`](../../engineering/architecture/workloads/input-output.md#output). A task has the same object at `status.result.output` |
| `patch`, `workspaceFiles` | The size and digest of the [patch](#af-agent-diff), or of the archive of the files for a workspace without a repository |

**One command for the result and the files.** Proposed: `result` also covers what an `agent output` command would do. `--output-dir DIR` writes the stored files of the output folder to a new folder, and `--workspace-dir DIR` those of a workspace without a repository. `af` unpacks them by the [fixed rules for a person](../../engineering/architecture/workspaces/trust.md#unpacking-for-a-person), and reports the number of entries that it left out. Also proposed: `run` turns on the output folder for every run, and a caller doesn't have to ask for it.

- **After [messages](messages.md),** `answer` is that of the last turn. The patch and the stored files include the work of earlier turns, and afakt checks the results schema once, after the last one. A file from an earlier turn can still be there.
- **A run that isn't over** doesn't print anything on standard output, and fails with `launch-running`, as on `main`.
- **Any outcome but `Succeeded`** prints what there is, and then one error line with the outcome, the reason, whether output is missing, and whether the workload may still run.
- **Plain text** prints the answer on standard output, and the harness's errors on standard error.
- **Exit statuses:** `0` only for `Succeeded`, `1` for anything else, `2` for an interrupt, and `4` for missing credentials.

### Reliance on a result

A `Succeeded` launch tells how it ended, and not whether the agent did its task. If a program can check the work, `run --results-schema FILE` sets the folder's [`resultsSchema`](../../engineering/architecture/workloads/input-output.md#output) and requires the output. A run that ends without a matching `results.json` then fails. Even so, [nobody trusts what comes out](../../engineering/architecture/workloads/input-output.md#nobody-trusts-what-comes-out): a result is a claim, and its text can try to mislead the next agent.

## `af agent diff`

The short way to a workload's diff by an agent ID.

```sh
af agent diff --stat agent_01mb7f0000e008000000000000
af agent diff agent_launch_01mb7f0000e008000000000001 | git apply --check
```

It has one patch format, and the options of [`workload diff`](../../engineering/architecture/workloads/command-execution.md#changes): `--stat`, `--name-only`, `--from REV`, and `-c NAME`. RFC 0003 doesn't specify that command yet. Compared with it, an agent brings these differences:

| Case | `agent diff` |
| --- | --- |
| An agent has more than one launch | An agent ID means the newest one, and a launch ID picks one. The launches share a workspace and its start commit, so a later patch has earlier changes too |
| The launch waits in the queue | Fails, because it doesn't have a workload yet |
| The launch runs | Shows what `workload diff` shows |
| The launch has ended | Reads the stored patch, which the server keeps after somebody deletes the workload, for as long as the launch's output |
| `--from` or `-c` without the workload | Fails, because both need it |
| No repository, or no whole patch | Fails with the reason, and points to `result --workspace-dir` where that has the files |

### Origin of the patch

[The patch in the first part](../../engineering/architecture/workspaces/contents.md#the-patch-in-the-first-part) defines it. The input and output page [collects the output folder](../../engineering/architecture/workloads/input-output.md#when-afakt-collects-it) at the end too, and doesn't mention the patch. When the supervisor asks, the guest agent makes the patch at the end of each instance that started from a commit, including an end after a stop or a deadline. Its limits are 8 MiB and one minute, and on `main` the supervisor doesn't ask for it yet.

### Content of the patch

It goes from the start commit to the files on disk, and covers committed and uncommitted changes alike. **The agent's commits are in it only as changed files, and not as commits.** Work that isn't in the files, such as a commit on another branch, isn't in it. A new file that an ignore rule excludes isn't in it, even if the agent committed it, and neither are nested repositories. A trial of the patch's Git steps shows the first two cases. Whoever applies a patch does so on their own copy of the start commit.

## Uncommitted edits at a time limit

**Open.** An agent runs out of time while some of its edits aren't committed. What does the caller get?

The planned design already has an answer. A time limit gives the same patch as any other end, which mixes both kinds of change, and the guest agent doesn't commit.

**Recommendation:** keep that. Nobody but the agent adds commits to its history, and one patch has everything in the files. Because a caller can't tell the committed part from the rest, it treats the whole patch as unfinished work.

The other choice has afakt commit the edits before it makes the patch, or hand them over apart from the commits. Then the guest writes to the agent's repository, or a second patch needs limits of its own. Either way, both the [patch design](../../engineering/architecture/workspaces/contents.md#the-patch) and [the way that a build pushes its commit](../../engineering/architecture/workloads/snapshots.md#the-build-workflow) change.

With both choices, a patch over the limit, or one that doesn't arrive in time, disappears with the workload if somebody deletes it.
