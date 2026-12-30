---
type: RFC Page
title: What moves and what goes
description: Which fault and alarm fields survive, what the build checks, and which parts of the older designs wait.
x-afakt-id: 01mb3kh5v3fy4af0ravhx48606
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:53:02Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Changes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What moves and what goes

Today `//docs:fault_pages` feeds `//cmd/faultgen`. It writes Go names in `internal/support/faults/catalog.gen.go`. Astro reads the Markdown as docs. The records test reads [alarm definitions](../../engineering/architecture/alarms/definitions.md) from YAML in `docs/src/alarms/`. [afakt doesn't raise them yet](../../engineering/architecture/alarms/index.md#today).

## Keeping a name

**How does the build catch a rename?** Keep the file stem as the permanent name. For a new one, write the subject then the condition in lower case with dashes. Keep names unique within each kind. The fault and alarm `image-not-signed` already use the same words.

Keep a list of issued names with their kind and permanent `x-afakt-id` in the Go source of `afaktdev`. Start with today's pairs. A new definition adds a pair. The build matches each active pair to one definition and vice versa. CI compares it with the merge base. CI rejects a changed or missing pair or the return of a spent one. When a condition becomes impossible, mark the pair spent forever. Changing a title or moving a package is harmless. Review catches a disguised rename that retires one condition and adds the same thing under a fresh ID.

## What the build refuses

- A duplicate, changed, missing or spent name, or an `All` that misses or repeats a declaration.
- Missing text, a missing embed, invalid severity or priority, or a system outside the list. A test compares `shared.System` constants with `docs/src/systems/` both ways.
- An alarm without fault values or a [procedure](../../engineering/architecture/alarms/definitions.md#the-procedure), or a link to the wrong kind of page or a missing file.
- Under the [criticality proposal](index.md#proposed-criticality), a `Per` without a counter using that constant.
- At release, a `Critical` or `Catastrophic` fault without a passing test that causes it and checks the report and outcome. Find the assertion in the test and match the test to its run. A mention in a fixture doesn't count.

## Today's fields

The tables omit the common prefixes `x-afakt-`, `x-afakt-fault-` and `x-afakt-alarm-`. The reviewed merge approves a definition. Neither needs a status field.

| Both kinds | Proposal |
| --- | --- |
| `type`, `id`, `title`, `description` | The Go type gives the kind. Keep the ID with the name, the title in `Title` and the explanation in `Description`. |
| `generated`, `tags` | Drop authorship and topic fields. Git records authorship and the site groups by system and module. |
| `code`, `relations` | Derive source links. Write each relation once as below. |

| [Fault page](../../processes/fault-management/fault-pages.md#fields) | Proposal |
| --- | --- |
| `handled-by`, `step`, `dormant` | Choose the originating `System` even if another handles it. Describe the failing step and any code that nothing starts in the Markdown. A missing report needn't mean the code never runs. |
| `leads-to`, `response` | Put the worst outcome in `Effect` and the actual response in the description. Drop the short labels because handling varies by caller. |
| `severity`, `probability`, `criticality` | Keep severity by rank. Drop guesses and products. Severity alone replaces the old [score threshold](../../processes/fault-management/fault-pages.md#scores) for release. |
| `evidence`, `tests`, `test`, `shows` | Derive test links. Say what the test used and what someone saw or inferred beside the claim. A filename can't establish that. |
| `can-cause`, `can-break` | Keep links to effects and requirements in the text. Defer a machine-readable cause graph until [isolation](../../engineering/architecture/fdir/responses.md#finding-a-common-cause) uses it. |
| Body and summary table | Generate the table. Keep Effect and Cause. What to do becomes `Remedy`. Keep prevention, detection, and what afakt does in the description. Move unfinished work to its design. |

| [Alarm record](../../engineering/architecture/alarms/definitions.md#the-record) | Proposal |
| --- | --- |
| `level`, `ends-when`, `consequence` | Use `Priority`, `EndsWhen` and `Consequence`. Add the originating `System`. |
| `raised-by` | Derive the program from the wiring. The same code can run in different programs. |
| `detects`, `without-fault`, `handled-by` | Use `Faults` and `Procedure`. Drop the exception for a missing fault. Without one there's no severity. |
| `affects-users`, `needs-person` | Put the impact in `Consequence` and required access in the procedure. Leave incident and notification decisions to the response design. |

**Which alarms can wait a week?** Use `High` for `now` and `Medium` for `today`, except `github-webhooks-missing` while comparisons still pick up changes. That's a candidate for `Low` because work only starts late. Keep `updates-fail` at `Medium` because a security fix may be waiting. A summary still calls for no action.

## The move

**In what order?** Make one replacement in dependency order. Remove the old readers in the same change.

1. Amend [RFC 0018's order](../0018-module-layout/moving.md#order). Start with `shared`, the platform errors, then `faults`, its events, and `alarms`. Remove both platform packages from the [layout](../0018-module-layout/index.md#the-folders). Move the HTTP transport and `ErrSilent` to the platform so `internal/adapter/outbound/registryhttp` can recognize silence without importing a module. Move the `faults.Call` in `internal/adapter/outbound/bundlefetch` to its module caller.
2. Put declarations in their owners before moving callers. Start with workloads, then projects, audit, secrets, models, and agents. Wire watchdog separately. Add the source reader in `afaktdev` and switch the site. Change [RFC 0002](../0002-errors/index.md#proposal) wherever the adapter, the known failure row, and the investigation of unknowns rely on having or writing a page. Each now uses a Go definition.
3. Remove the hand-written fault collection, alarm YAML, their CUE and site schemas, `faultgen`, its generated catalog, `go:generate`, and the Bazel copy into the checkout. Replace the table and page tests, alarm cases of `records_test`, fixtures, and old link targets together. Update the [process](../../processes/fault-management/index.md), handling rules, architecture, and alarm displays with that change.

## What waits

- **Must every alarm be ready?** Finish missing procedures and define detectable faults in the same change as their alarms. Keep ideas without a detector in the design until that feature arrives. Reserve their names. Replace [the hand-written list](../../engineering/architecture/alarms/faults-without-alarm.md) and its coverage check with a generated list. Keep the reason in the fault description so the reviewer can question it.
- **What stays outside a definition?** Drop separate files for settings, schema versions, generated Go IDs, and embedded procedures. Go checks the values and the procedure page explains the steps. Keep alerts and rejected candidates out of the catalog because they call for no response.
- **Later, with the [fault manager](../../engineering/architecture/fdir/responses.md#the-fault-catalog)**, decide detector intervals and thresholds, limits on retries, recovery actions, restrictions, safe mode, and when work may end.
- **Later, with alarm handling**, revisit classes, changes of priority, acknowledgement, shelving, suppression, reset, history, the outside probe, delivery, the agent's brief, trials, and review. These concern individual occurrences and operations. See [the open response question](index.md#if-nobody-acts).

## Draft records

- **Need.** The operator can trace a failure to the code and find the action that helps.
- **Requirement.** The program and the site use the same name, system, and definition. Each alarm links to the faults it covers and to its procedure.
- **Constraint.** A platform package can depend only on `shared` among modules.
- **Systems.** Use existing systems. A package boundary alone doesn't justify a new system.
- **Faults.** A bad definition fails the build, so this design doesn't introduce a runtime fault.
- **Alarms.** The author sees the failed check directly, so it doesn't need an alarm.

These notes wait for the operator's first reading and the joint review of records and events. Work on the code waits for a decision.
