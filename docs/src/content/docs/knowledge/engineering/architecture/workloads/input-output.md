---
type: Architecture
title: Input and output
description: How a workload gets parameters and files, how it hands back results and files, and how a workflow passes them from one workload to the next.
x-afakt-id: 01mb1q9xgbfzbbj3wzx115qbzc
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
  describes:
    - ../../../../../../requirements/server/launch-without-result.yaml
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T20:19:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 1.8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Input and output

A workload works like a function. It can take parameters and files, and it can hand back results and files. The spec has `input` for the first and `output` for the second. Each is optional, and each gets a disk of its own.

## The unit of execution

**Whatever afakt runs without trusting it runs in a workload.** Agents are one case. A repository's hooks are another, and so is a push from files that an agent wrote. The machine that [unpacks a container image](container-images.md#unpacking) fits too. If a workflow or another part of the server needs a sandbox, it creates a workload instead of building a mechanism of its own, even for a job of two seconds that no person ever sees.

Code of the server that only checks data doesn't need one. Comparing JSON with a schema is an example, where a virtual machine would only cost time.

**There's one way to do it from a workflow:** [`ExecuteWorkload`](launchers.md#start-a-workload-and-wait-for-it), or `StartWorkload` and `Wait`. What they return now includes `status.output`, and through it the results and the digest of the files. A repeated step finds the same workload by its key, and doesn't start a second one.

## The folders

```yaml
spec:
  input:
    enabled: true
    parameters: {baseCommit: 2f1c9e0, checks: [lint, test]}
    workloads:
      - workload: workload_01mb1c2d3e4f5g6h7j8k9m0n1p
        name: maker
  output:
    enabled: true
    required: true
    maxSizeBytes: 1073741824
    resultsSchema:
      type: object
      required: [commit, tests]
```

| Path | Contents |
| --- | --- |
| `/mnt/workload/input/parameters.json` | `parameters` from the spec |
| `/mnt/workload/input/workloads/maker/` | Everything that the workload called `maker` here left in its output, with its `results.json` |
| `/mnt/workload/output/results.json` | Small results for a program to read |
| `/mnt/workload/output/failure` | Why the work failed, as text |
| `/mnt/workload/output/` | Any other files |

Every container in `containers` gets the folders that the spec enables. The input is read-only, and the run user can write to the output. Init containers and sidecars get neither. The server refuses a mount of another volume at or below `/mnt/workload`.

## Output

| Field | Meaning |
| --- | --- |
| `enabled` | Adds the disk and the folder |
| `required` | An empty folder counts as a failure. With a `resultsSchema`, so does a missing `results.json` |
| `maxSizeBytes` | The size of the disk, 1 GiB by default. Its file system takes a little of it, so a file of 1 GB doesn't fit. A full output doesn't take room from the project's files |
| `resultsSchema` | The JSON Schema for `results.json` |

`results.json` contains one JSON object of up to 64 KiB. If there's a file named `failure`, the output has failed, even if the file is empty. afakt keeps its first 1024 bytes, and never half of a character.

`status.output` of the workload has the newest output:

| Field | Meaning |
| --- | --- |
| `number` | Which output of the workload this is. It goes up with each turn |
| `phase` | `Pending` until the server has the output, then `Succeeded` or `Failed` |
| `reason` | Why it failed, as one of the words below |
| `message` | The text from `failure` |
| `results` | The object from `results.json` |
| `image` | The size and digest of the files |
| `skippedFiles` | The number of links, devices, named pipes, sockets, and files over the limit that afakt left out |

| `reason` | Cause |
| --- | --- |
| `FailureReported` | There's a `failure` file. This one counts before the others |
| `OutputMissing` | The spec has `required`, and the folder or a required `results.json` is missing or empty |
| `OutputInvalid` | `results.json` is over 64 KiB, has more than 256 fields at the top level, isn't a JSON object, or doesn't fit the schema |
| `OutputTooLarge` | The files are larger than the disk, which holes in a file make possible |
| `OutputDamaged` | After a crash, the file system of the output has damage, or the guest can't read some files |
| `OutputLost` | The worker lost the files before the server had them |

**The exit code stays a separate fact.** A command can end with 0 and still have a failed output, and the instance is `Succeeded` then. For an agent that ended without an error, a failed output fails the launch with that reason, because it can stop [without its work](../../../../../../requirements/server/launch-without-result.yaml). If the launch ended by a time limit, a `stop`, or an error, that remains the reason, and the output shows beside it.

### When afakt collects it

afakt collects the output once the main containers have ended, also after an error, a time limit, or a `stop`. For a conversation, that's **after every turn**, because its workload goes on.

1. The guest pauses the programs in the containers, so that no file changes.
2. It sends `results.json` and `failure`, and then one archive of all regular files and folders. It opens each of them without following a link, and leaves out a file that claims to be larger than the disk. A file with more than one hard link goes in once for each name.
3. The supervisor counts the bytes and stops at the limit.
4. The server stores the archive. It never opens it. It parses only `results.json`, after a check of its size.
5. The server writes the status and confirms the output to the worker. At this point, the next step can start, even if the virtual machine still exists.

**The worker keeps the disk until that confirmation.** While it can't reach the server, it tries again, and the output stays `Pending`. A delete of the workload waits for the confirmation too. **The wait can also end without files.** Either the worker reports that the disk is gone or that nobody can read it, or a person [ends the workload by force](scheduling.md#commands-for-workers). The server then sets `OutputLost`. A silent worker alone doesn't do that, because it can come back.

**`Wait` and `ExecuteWorkload` return once the output isn't `Pending` anymore.** Without `output` in the spec, they return at the end of the instance.

**After a crash,** the worker starts a small virtual machine without a network. It gets only the output disk. After a check of the file system, which repairs small damage, it sends the files the same way. If the damage is larger, or the guest can't read some of the files, the output is `Failed` with `OutputDamaged`. A file that a program wrote and didn't sync can be missing. That happens at once, because the next instance of a conversation may only come days later, with the next message. A workflow that waits for the interrupted turn gets its output without one. A new instance of the same workload waits for that. No other machine ever mounts an output disk.

**Before each turn, the guest deletes `results.json` and `failure`.** Otherwise, a turn that does nothing would pass with the results of the one before. The other files stay, so an agent can revise an earlier draft.

**Each turn has an output of its own.** When one starts, the server raises `number` and empties the rest of `status.output`, which is `Pending` again. Later, the server also records the output with the message that the turn answered. A workflow that sent the message waits for its output there. It can't take an older one for it.

`required` alone doesn't show that this turn did anything, because the files of an earlier one count too. A conversation needs a `resultsSchema` for that.

### Stored as an image

The server stores the archive as the only layer of an OCI image. It's an uncompressed `tar`, so both digests that the image needs for its layer are the digest of those bytes. The server computes that without opening the archive. A caller refers to the files by the image's digest, as with every other image in afakt.

afakt deletes the image [after a time of its own](storage.md#deletion-by-age), and never while an unfinished workload has it as input. `results` stays with the record of the workload.

## Input

| Field | Meaning |
| --- | --- |
| `enabled` | Adds the disk and the folder |
| `parameters` | A JSON object with the same limits as `results.json` |
| `workloads` | Up to 16 other workloads whose output this one gets |

An entry in `workloads` has the ID of the `workload`, and can have a `name` for the folder. Without one, the folder has the ID as its name. The server refuses a spec in which two entries have the same folder. A caller can give the `digest` of one output. Without it, the server picks the newest one at the creation and records it in the workload's `status.input`. A second try then gets the same files.

- **The caller needs the right to read that workload's output.** The server checks it at the creation.
- **A failed output works too,** because the step that repairs something needs it. While the newest output is `Pending`, or if there's none, the server refuses with `OutputNotReady`. That doesn't apply to an entry with a `digest`. If the server doesn't have the image of a digest, it refuses the spec with `InputNotFound`.
- **Nobody can change `input` later.** A conversation gets new material with its next message.
- **Never put a secret into `parameters`.** They're in the spec, which everybody with read access sees, and in the history of the workflow. [`credentials`](../../../rfcs/0009-credential-brokering/index.md) are for secrets.

**The new workload's own guest unpacks the archives.** Before the first container starts, the guest agent writes the files to the empty input disk. It accepts only regular files and folders below the target. With a link or a device in the archive, the instance fails with `InputInvalid`, because afakt's own guest leaves those out. This way, the host never unpacks an archive or mounts a disk that a guest wrote. It also saves the boot of a second machine.

**Each instance gets its input anew.** The guest uses the spec and the same digests again. The disk never moves to another worker, and no stored copy has it.

**Later:**

- `parametersSchema`. While the same caller writes the values and the schema, it checks little. It comes with something reusable that declares its parameters, such as a stored template.
- Files that a caller uploads. Until the RFC on volumes adds them, a caller has `parameters` with its 64 KiB, a repository, and the output of other workloads.

## For agents

- **The agents layer tells the agent about both folders,** with the schema, so a caller doesn't have to repeat it in each prompt. It also lets each harness write to the output, which lies outside the project's folder.
- **The final message stays the `answer`.** A task's `status.result.output` has the same fields as `status.output`. In a conversation, it's in `output` of the message.
- **The server checks `results.json` and no other file.** It doesn't say which files a launch changed.
- **A template can enable both,** as with [every other field](instances.md#the-template) of a workload.

## Nobody trusts what comes out

A guest wrote it. A result is a claim, also when it fits the schema.

- The server and the workflows treat it as data, and never run any of it. Commands show control characters as visible text.
- A `resultsSchema` can't load another schema from an address.
- One agent's output can try to mislead the next agent. A step that decides something, such as a review, needs evidence of its own.
- The input disk counts as hostile, like everything else in the virtual machine. A credential of the new workload has to allow only what a hostile source may do with it.

## Prior art

| System | What this takes from it |
| --- | --- |
| [Amazon SageMaker](https://docs.aws.amazon.com/sagemaker/latest/dg/your-algorithms-training-algo-output.html) | Fixed folders for input and output, and a file `failure` whose first 1024 characters become the reason |
| [Claude Managed Agents](https://platform.claude.com/docs/en/managed-agents/define-outcomes) | A folder for the output, and feedback to the agent for another try, with a limit on the number of tries |
| [Tekton](https://tekton.dev/docs/pipelines/tasks/) | Small results apart from files. There, a missing result fails only the step that reads it, and here it fails the output itself |
| [Argo Workflows](https://argo-workflows.readthedocs.io/en/latest/walk-through/artifacts/) | Files that go from one step to the next as an archive in central storage |
| [Kubernetes](https://kubernetes.io/docs/concepts/storage/volumes/#image) | Files from an image as a volume that nobody can write to |

The pages of these systems don't treat the machine with the files as hostile to the one that reads them. For that reason, afakt has its own way to collect the files in one guest and unpack them in another.
