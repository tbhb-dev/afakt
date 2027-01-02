---
type: RFC Page
title: Rules by kind
description: Shared behavior, invariants, arguments, options, output, and exit statuses for each recurring kind of command across the afakt command-line tools.
x-afakt-id: 01mb7wff03fearrf9ztc7v6ws9
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T05:50:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T05:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [cli, design-system, agents]
sidebar: {label: Rules by kind, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rules by kind

Each kind below uses the proposed defaults and status classes in [Shared options and output](shared.md).

## Read

- **`list`** reads one page in newest-first order. Registries use alphabetical order by name. Accept filters and `--after`, with no positional arguments except local `af kb query` filters. JSON contains a plural array, optional `total`, and `next_after` when more records remain. An agent list can also return an events `cursor`. Text uses a table or unwrapped rows in plain mode. An empty list succeeds with `[]` in JSON or empty standard output in text. Put continuation and empty-list hints on standard error. Drop ID-only `-q`.
- **`view ID`** or **`view NAME`** shows one record as fields in text or an object keyed by the singular resource name in JSON. Leave secret values to `secret reveal` and keep full logs, patches, and prompts out of the result. An explicit flag can reveal a non-secret field such as a workload command. Use `view` for the future config command.

## Write

- **`create`** validates inputs and creates one resource. Use up to two distinct positional values and require `--` before a guest command. Take secret inputs through a hidden terminal prompt or standard input. Print the new ID or name alone in agent or plain mode, or an object keyed by the singular resource name in JSON. Return after creation.
- **`update ID`** changes one existing record. Use named flags for fields and distinct arguments for other values. Narrow verbs such as `rotate` or `cordon` name a specific transition. A satisfied transition succeeds. Use explicit syntax to clear a field, such as `--expires never`. A missing resource fails. Use revision checks where supported. Return an acknowledgment or the resource in JSON.
- **`delete ID`** removes the record matching the argument and what belongs only to that record. **`prune`** selects a set by filters and takes no positional ID. List blockers on refusal and name `--force` when available. Use `--limit` with default 30 only to bound dependent items in refusals or previews. Use `--yes` for confirmation when deletion goes beyond the resource in the argument. Require `--dry-run` for both verbs. JSON reports the ID, `deleted`, and `dry_run`, with the proposed operations on a passing preview.
- **`stop ID`** returns after the server accepts the request. An already-ended target succeeds and says so. Callers can still inspect the record and read its stored output. JSON returns the ID, state, and `already_ended`. Stop tuning such as `--timeout` or `--signal` requires support from the group's API.

## Run

- **Attached workload execution** uses `run`, `exec`, `shell`, and `attach` as specified by [RFC 0003](../0003-workload-commands/index.md). Pass the child streams and status through, with afakt diagnostics on standard error. Reserve `-i` and `-t` for interactive input and terminal allocation, `--rm` for `run`, and `--take` and `--no-replay` for `attach`. Exit `125` for afakt failures, `126` for a program that can't run, and `127` for a missing program or workspace. Interruption or detaching from an interactive `shell` or `exec -it` returns `2`. Use `128 + signal` for a signaled child. A local timer doesn't stop the child.
- **`agent run`** takes its inputs through flags and returns the launch ID on acceptance, with a `wait` hint on standard error. JSON returns the launch and hint. A client exit or interrupt after acceptance leaves the run going. An interrupt before acceptance returns `2`. An unconfirmed start returns `1`.

## Observe

- **`logs ID`** returns one bounded slice. Offer `--stream stdout|stderr|both` for workloads with split streams. In text mode route split workload streams to the corresponding output streams. JSON includes the ID, `offset`, `next_offset`, `more`, `missing`, and text, with stream information when split. Report gaps without joining bytes across them, and give an offset or tail hint when truncated.
- **`events`** reads a bounded batch in committed server order, strictly after the supplied cursor, and returns `events`, `cursor`, and `more`. Accept resource filters and no positional arguments. In text mode print one event per line and put any continuation hint on standard error. Empty reads succeed. Expired cursors fail with a `list --json` hint.
- **`wait ID...`** reads current state first, then waits for all targets or the first to end with `--any`. Accept 1 to 100 IDs, optional `--timeout`, and group-specific conditions such as `workload wait --for ready`. The client waits without a deadline unless the caller passes `--timeout`. Retry transient disconnects with backoff. JSON reports a bounded state summary and `timed_out`. Every ended target must have succeeded for exit `0`. An unsuccessful outcome or a deadline expiry returns `1` with the state summary and a diagnostic. A timeout or interrupt leaves the targets alone.
- **`result ID`** shows a run's outcome and answer, including artifact metadata. An unsuccessful outcome returns `1` with a partial result and a diagnostic. A running task returns `launch-running`. Unpack files only on explicit `--output-dir` or `--workspace-dir`. **`diff ID`** prints a unified patch by default, with `--stat` and `--name-only` summaries. It accepts `--from` for a revision and `-c` for a container where applicable. An empty patch succeeds.

## Check

A `check` validates without changing files, Git state, or server records. It takes optional paths and writes a bounded report. Use `--all` to lift the local report cap. Error findings return `1` with a `findings` diagnostic. The installer check retains exit `100` when a newer release exists. A harness hook still follows its own documented protocol.
