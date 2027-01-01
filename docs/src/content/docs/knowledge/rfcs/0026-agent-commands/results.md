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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T06:50:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T07:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T08:10:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T09:57:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, workloads]
sidebar: {label: Results and changes, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Results and changes

A caller learns of the end of a run in one step, and reads its output, result, and changes separately. This page is the approved design, on top of the planned designs that it links.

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

**One command for the result and the files.** `result` also covers what an `agent output` command would do. `--output-dir DIR` writes the stored files of the output folder to a new folder, and `--workspace-dir DIR` those of a workspace without a repository. `af` unpacks them by the [fixed rules for a person](../../engineering/architecture/workspaces/trust.md#unpacking-for-a-person), and reports the number of entries that it left out. Also, `run` turns on the output folder for every run, and a caller doesn't have to ask for it.

- **A run that isn't over** doesn't print anything on standard output, and fails with `launch-running`, as on `main`. That includes the time between two launches. The ID of a launch that another one continues gives that old launch, with `continuedBy`.
- **Any outcome but `Succeeded`** prints what there is, and then one error line with the outcome, the reason, whether output is missing, and whether the workload may still run.
- **Plain text** prints the answer on standard output, and the harness's errors on standard error.
- **Exit statuses:** `0` only for `Succeeded`, `1` for anything else, `2` for an interrupt, and `4` for missing credentials.

### Reliance on a result

A `Succeeded` launch tells how it ended, and not whether the agent did its task. If a program can check the work, `run --results-schema FILE` sets the folder's [`resultsSchema`](../../engineering/architecture/workloads/input-output.md#output) and requires the output. A run that ends without a matching `results.json` then fails. Even so, [nobody trusts what comes out](../../engineering/architecture/workloads/input-output.md#nobody-trusts-what-comes-out): a result is a claim, and its text can try to mislead the next agent.

## `af agent diff`

Reads the patch that the server keeps for a launch: the changes in the workspace at its end.

```sh
af agent diff --stat agent_01mb7f0000e008000000000000
af agent diff agent_launch_01mb7f0000e008000000000001 | git apply --check
```

It reads only that stored patch. That works without the workload and its worker. An agent ID means the newest launch, and a launch ID picks one. The launches of an agent share a workspace and its start commit, so a later patch has the earlier changes too.

- **Options** are `--stat`, `--name-only`, and `--json`. `af` works out the first two from the stored patch. `--from REV` and `-c NAME` belong to [`workload diff`](../../engineering/architecture/workloads/command-execution.md#changes), which compares on the workload's disks, and `agent diff` doesn't have them.
- **Output** is the patch, byte for byte, also for an agent, because a patch isn't a structured read. For an empty patch, `af` doesn't print anything. `af` never prints a part of a patch, because [a part can still apply](../../engineering/architecture/workspaces/contents.md#the-patch-in-the-first-part), and so it has no default bound. A large patch can fill an agent's context, so look with `--stat` first. On a terminal, control characters show as text, as for [`logs`](commands.md#af-agent-logs).
- **With `--json`,** standard output gets one object:

```json
{"schema_version":"v1","launch":{"agentID":"agent_01mb7f0000e008000000000000","launchID":"agent_launch_01mb7f0000e008000000000001"},"patch":{"size":4812,"sha256":"DIGEST","text":"diff --git …"}}
```

A patch that isn't valid UTF-8 comes as `base64` in place of `text`. With `--stat` or `--name-only`, `patch` has `files` in place of both. Each one has its `path`, and an `oldPath` after a rename. `--stat` adds the `added` and `deleted` lines, which are `null` for a binary file.

### When there's no patch to print

| Case | Error code | What the message and hint give |
| --- | --- | --- |
| The patch is pending: the server has neither a patch nor the reason why there's none. That's so for a run that isn't over, and until the worker has delivered | `patch-pending` | The hint is `af agent wait ID` for a run that isn't over, and otherwise the same `diff` again |
| The patch is missing: the launch has ended, and there's no whole one | `patch-missing` | The reason, such as the size limit or a broken transfer. While the workload exists, its disks still have the files |
| The workspace started without a repository | `no-repository` | The hint is `af agent result ID --workspace-dir DIR` |
| The server has no record of the ID | `launch-not-found` | As for `wait` |

For an agent ID, a run that isn't over is pending also between two launches. The ID of an ended launch still gives that launch's patch.

**After somebody deletes the workload,** a stored patch still prints, with the same options, for as long as the launch's output. A missing patch stays `patch-missing`, and the delete also takes the files. A delete doesn't lose a pending patch, because the [worker keeps it](../../../../../requirements/worker/patch-until-stored.yaml) until the server has it.

Each of these cases leaves standard output empty. With `--json`, standard error gets one object:

```json
{"code":"patch-missing","message":"The launch agent_launch_01mb7f0000e008000000000001 has no patch, because it was over 8 MiB.","hint":"af agent result agent_launch_01mb7f0000e008000000000001","exit_code":1}
```

Exit statuses: `0` with a patch, also an empty one, `1` for each case above and for `server-unreachable`, `2` for an interrupt, and `4` for missing credentials.

## The patch

[The patch in the first part](../../engineering/architecture/workspaces/contents.md#the-patch-in-the-first-part) says who makes it and when. The guest agent makes it at the end of each instance that started from a commit. A stop or a deadline doesn't change that. Its limits are 8 MiB and one minute. On `main`, the guest can make one, and the supervisor doesn't ask for it yet.

It goes from the start commit to the files on disk. A file counts as committed if the commit that the workspace's `HEAD` names at the end has it:

- **It has each committed file as it's on disk,** also one that the agent added by force although an ignore rule matches it.
- **An uncommitted file is in it unless an ignore rule matches it.**
- **It also has each committed removal.** A copy that's still on disk counts as an uncommitted file. The patch deletes a file that a commit removed if a rule matches its copy, and otherwise has the copy.

The code on `main` leaves out committed files that a rule matches, and a removal with an ignored copy. [The steps of the patch](../../engineering/architecture/workspaces/contents.md#the-patch) have both.

**The agent's commits are in it only as changed files, and not as commits.** Work that isn't in the files, such as a commit on another branch, isn't in it. Nested repositories stay out. Whoever applies a patch does so on their own copy of the start commit, and treats it as a change from a stranger.

### Uncommitted edits at a time limit

**The caller gets one patch with everything in the files, committed or not, and afakt doesn't add a commit of its own.** A time limit gives the same patch as any other end. Because a caller can't tell the committed part from the rest, it treats the whole patch as unfinished work.
