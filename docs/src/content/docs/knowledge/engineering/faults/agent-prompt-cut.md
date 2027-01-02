---
type: Fault
title: The agent gets only part of its prompt
description: agy cuts a long message and still reports success, so an agent can answer a task that it got only in part.
x-afakt-id: 01mb111nktfdb8hshj5rhr4afp
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T13:50:13Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/domain/agent/launch_test.go#TestLaunchAgy"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/domain/agent/launch.go
    names: [Validate]
  - file: internal/domain/agent/settings.go
    names: [promptLimit]
  - file: internal/app/agent/agy.go
    names: [agyInput]
---

# The agent gets only part of its prompt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

An agent's program cuts a long prompt and goes on with the rest, without an error. afakt has seen this only with `agy`.

## Effect

The answer covers only part of the task, and the launch can end as `succeeded`. An audit can then miss what the lost part asked for. Severity is 3, because someone can repeat the run with a shorter prompt, once they notice.

## Cause

`agy` cuts a message at about 191,500 bytes, and still ends with `SUCCESS` and exit code 0. A trial of `agy` 1.6.5 on x86-64 Linux, outside a workload, showed this on 2026-12-29. Prompts of 186,000 and 190,000 bytes came back whole, and one of 202,533 bytes lost 10,946. Reproduced on top of `df136f820` with afakt's command for `agy`, outside a workload: a prompt of 188,416 bytes reached the model up to its last line, and one of 210,000 bytes lost 18,411. The length of the input line doesn't count. The first of these two prompts made a line of 376,739 bytes. afakt's image has `agy` 1.6.4, which nobody has tried with a long prompt. Another version can cut at another length. Probability is 2, a guess.

## Prevention

For `agy`, afakt accepts a prompt of at most 184 KiB (188,416 bytes).

## Detection

A request with a longer prompt gets status 413 with `the prompt is over 256 KiB, or 184 KiB for agy`, and no agent starts. If `agy` cuts a shorter prompt, afakt doesn't notice. A person can only see it in an answer that skips the end of the task.

## Handling

### What afakt does

The server refuses a prompt over the limit, and the worker checks it again. afakt doesn't compare what `agy` got with what the caller sent.

### What to do

Shorten the prompt. To give an agent more material, commit it to a repository and name that commit in `repository`. Then ask the agent in the prompt to read the files.

If an answer of `agy` skips the end of a task under the limit, move the material into the repository in the same way, and send the request again.

### Not built yet

Nobody has decided how afakt finds out that a new version of `agy` cuts at another length.
