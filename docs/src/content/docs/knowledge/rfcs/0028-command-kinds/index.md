---
type: RFC
title: Shared rules for each kind of command
description: Proposes shared behavior, arguments, options, output, and exit statuses for recurring command kinds across the afakt command-line tools.
x-afakt-id: 01mb7wfezze05adc90vs8wq96d
x-afakt-label: RFC-0028
x-afakt-rfc-status: draft
x-afakt-relations:
  depends-on:
    - ../0003-workload-commands/index.md
    - ../0026-agent-commands/index.md
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T05:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T05:50:00Z"
tags: [cli, design-system, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Shared rules for each kind of command

## Problem

The operator and agent sessions in Claude Code, Codex, and Antigravity use the same commands in different resource groups. Today, callers have to learn each group's defaults. For example, worker and workload lists page differently, a busy worker's removal preview succeeds when the deletion would fail, and agent and workload logs have different bounds. The [command-line evidence](../../engineering/architecture/08-crosscutting-concepts.md#evidence-for-shared-command-kinds) records the source and help inspection that found these differences.

## Proposal

Adopt one caller contract per recurring command kind across `af`, the operator's and agents' everyday program, and `afakt`, the administration program.

Under the [contracts by kind](kinds.md), a list reads one page and logs return a bounded slice. Attached execution passes the child streams through. For details that apply across command kinds, see [shared options and output](shared.md), including cursor paging and the constraints on later streaming. A script can capture the ID from a write in plain text or request one versioned JSON result. A failing preview reports the exit status the write would return from the same state. The preview has no side effects.

Keep Docker's workload execution verbs and reserve detach behavior for workloads. Apply the approved [agent](../../../../../rules/design/ux-cli-agent.yaml), [human](../../../../../rules/design/ux-cli-human.yaml), and [exit status](../../../../../rules/engineering/errors-and-exit-codes.yaml) rules. Replace changed spellings and flags in the same change under the [changes rule](../../../../../rules/engineering/changes.yaml). Sign-in and attribution follow [RFC 0027](../0027-af-sign-in-and-attribution/index.md).

## Decisions to make

This proposal builds on the approved [workload commands](../0003-workload-commands/index.md) and [agent commands](../0026-agent-commands/index.md). Both already have operator approval. See the changes to their commands on the shared options page. [RFC 0030](../0030-output-streaming/reading.md#af-workload-logs) also allows an unbounded human log read by default and uses `nextOffset`. The proposed shared contract bounds that read and uses `next_offset`.

| Question | Proposed recommendation | Strongest reason against |
| --- | --- | --- |
| What should the `list` limit be? | Default to 30 rather than 20, with a cap of 100. The cap bounds output, and pages of 30 can reduce follow-up requests. | A default of 20 uses less of the agent's context and fits smaller terminals. |
| What should writes print for agents? | Keep short plain text by default, including a bare ID where available. Require one versioned result on explicit `--json`, including previews. | JSON by default would give agents one parser for reads and writes. |
| Should agent detection recognize Antigravity? | Add `ANTIGRAVITY_AGENT` to the automatic detection rule so those sessions get agent output without passing a flag. | An inherited marker could select agent defaults in an interactive shell. |
| Which verb deletes a worker? | Rename `afakt worker remove` to `afakt worker delete` with no alias. | `remove` can signal that the operator detaches a remote worker. |
| Which casing should JSON use? | Use `snake_case` for the command-line envelope and preserve `camelCase` inside API objects. | One convention throughout would make JSON paths easier to predict. |
| Can callers supply an idempotency key? | Generate a key per invocation and allow `--idempotency-key` on `create` and async `run` for retries across invocations. | A caller can reuse a key for a different intent. Internal keys avoid that burden. |
| Which writes need `--dry-run`? | Require it on deletes and writes that require confirmation. Let other creates and updates offer it when the server can run real pre-write checks. | Uniform previews would let agents plan writes without learning each command's capabilities. |
| Which verb inspects configuration? | Use `afakt config view` for the future command. | `show` is familiar for displaying configuration. |
| Should checks share a hook flag convention? | Use one convention. The draft leaves the spelling open. | Existing harness entry points use different forms. |
| How should the project check new commands? | Record written rules and use automated checks for command shape and behavior. | Tests require upkeep and only cover the cases they exercise. |

The evidence records existing differences from source and help inspection, so page sizes, output modes, harness detection, and command names still lack trials in ordinary sessions. Recovery is also unverified in practice, including retries across invocations, server previews, and gaps in streaming output.
