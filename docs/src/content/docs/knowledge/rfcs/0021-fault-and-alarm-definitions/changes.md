---
type: RFC Page
title: What moves and what goes
description: What the site reads, which fields survive, and which checks replace the old ones.
x-afakt-id: 01mb3kh5v3fy4af0ravhx48606
generated:
  by: codex/gpt-6
  at: "2026-12-30T17:12:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Changes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What moves and what goes

On main, `//docs:fault_pages` feeds `//cmd/faultgen`, which writes fault declarations in `internal/support/faults/catalog.gen.go`. Astro reads the fault pages. The records test reads YAML for [alarms](../../engineering/architecture/alarms/definitions.md) and systems. The [alarm architecture](../../engineering/architecture/alarms/index.md#today) describes failures appearing in logs, readiness checks, and command output.

## Keeping a name

**Proposed.** Keep each surviving file stem and permanent `x-afakt-id`. Use lower-case words joined with dashes for new names. Names are unique within their kind. A title, package location, or system can change without changing identity.

Record issued pairs of name and ID by kind in the Go catalog tool, including existing pairs and spent names. Reserve a fresh pair for a new condition. Removing a mode marks its pair spent forever and removes its declaration. Compare with the merge base in the branch check. Check that issued pairs are intact and active definitions exist. Refuse any return of a spent name. Review a removal and addition together so the same condition can't get a new name. When splitting an old outcome into new modes, keep an old identity only if it still describes the same condition.

## Building the site

**Proposed.** Put `afakt-dev gen-faults` in `afaktdev`. Bazel passes Go sources and tests for macOS and Linux, embedded Markdown, the name ledger, and procedure pages. The tool reads typed Go declarations and joins the two builds by declaration and location. Read package-level constructor calls, resolve handles by Go object, and take the owner from the declaring package. Read source and tests for each occurrence constructor, reporting wrapper, rule evaluator, and assertion. Trace returned errors across the boundary to the assignments or return statements that can produce them. When the program selects a rule at run time, link the shared wrapper or evaluator and show any unresolved origins or tests as gaps. A static link shows a possible origin.

A trace can show which path ran. Write sorted JSON with the definitions, hierarchy and coverage links, owners, program wiring, and source and test locations at the built revision. Add the Bazel action's output to `SITE` in `docs/BUILD.bazel` for Astro in `//docs:dist` and the site tests.

Keep the generated data in Bazel's output tree. Render the pages with the site's layout, indexes, search, and links. Build the indexes and sidebar links from the same data. Read the embedded Markdown as prose and run Vale on it.

| Page | What the reader sees |
| --- | --- |
| Failure mode | System, owner, description, severity, family, local effect, causes, and remedy. Show lower and upper modes with effects at the next level and at the end. Link to the origin, the places that give the failure a name or report it, the tests, and covering alarms. |
| Alarm | System, owner, description, priority, worst severity, consequence, end condition, and covered modes including descendants. Link to the evaluator and tests and to the procedure. |
| System | Title and description, parent and children, and the modes and rules that name it. |

Write each relation once. Derive upward links by reversing `CausedBy` and coverage by reversing the set of modes covered by each rule. Derive raising sites, owners, and tests from the code. Resolve `Procedure` as a relative path under `docs/src/content/docs/knowledge/` and check that it points to a [procedure page](../../engineering/architecture/alarms/definitions.md#the-procedure). Alarms can share a page. When a tool generates `workspace.dsl`, it needs a way to select which systems to draw.

## What the build refuses

- A duplicate, changed, missing, or reused name or ID, or an `All` that skips or repeats a declaration.
- Missing required text or embeds, unset or invalid kind, severity or priority, a missing defect family below the tops, or an unknown system or mode. Systems must form one rooted tree.
- A cause cycle, an unreachable mode, an edge that fails the system level check, or a severity above the worst of its immediate upper modes.
- An alarm must cover a mode and link to a procedure. Refuse broken links, banned imports, and direct report calls from other packages.
- At release, a `Critical` or `Catastrophic` mode without a passing test that produces the failure and checks its report and outcome. A mention in a fixture is insufficient. Match the assertion to the test result on the relevant system.

## Today's fields

The tables shorten the `x-afakt-`, `x-afakt-fault-` and `x-afakt-alarm-` prefixes. Review the meaning of each value before moving it.

| Common fields | Destination |
| --- | --- |
| `type`, `id`, `title`, `description` | The Go type supplies the kind. Keep the name and ID in the ledger, the title in `Title` and the text in `Description`. |
| `generated`, `tags`, `status` | Drop them. Git records authorship and reviewed approval. The site groups by kind, module, and system. |
| `code`, `relations` | Derive code links. Move each relation to the place listed below. |

| [Fault page](../../processes/fault-management/fault-pages.md#fields) | Destination |
| --- | --- |
| `handled-by`, `step`, `dormant` | Use `System` for the system of origin. Describe the step, dormant code, and gaps in testing or detection. |
| `leads-to`, `response` | Review the outcome against the tops. Derive it through the hierarchy. Describe the actual response in prose, since it can vary by caller. |
| `severity`, `probability`, `criticality` | Keep severity by rank and review it against the local effect and the hierarchy. Drop software likelihood guesses and their products. Severity replaces the old score threshold at release. |
| `evidence`, `tests`, `test`, `shows` | Derive test links from code and say what the test showed or what a reviewer inferred. Include any use of a stand-in. |
| `can-cause`, `can-break` | Reverse valid level links into `CausedBy`. Explain other causal links and affected requirements in the description. |
| Body and summary table | Generate the table. Put the local effect in `LocalEffect`, cause in `Cause`, and what to do in `Remedy`. Keep prevention, detection, and handling in the description. Keep unfinished work in the design where it belongs. |

| [Alarm record](../../engineering/architecture/alarms/definitions.md#the-record) | Destination |
| --- | --- |
| `level`, `ends-when`, `consequence` | Use `Priority`, `EndsWhen`, and `Consequence`. Add the originating `System`. |
| `raised-by` | Derive the program from its wiring. |
| `detects`, `without-fault`, `handled-by` | Use `Modes` and `Procedure`. Drop the exception for an alarm without a mode. |
| `affects-users`, `needs-person` | Put the impact in `Consequence` and access needed in the procedure. Decide incident and responder behavior with alarm response. |

| System record | Destination |
| --- | --- |
| `part-of` | Use `Parent`. The afakt root has no parent. |
| `model` | Drop the drawing key. The system describes the thing that can fail. Selection for the drawing belongs with its generator. |

**Which current alarms can wait a week?** Recommend converting `now` to `High` and `today` to `Medium` by default. Consider `github-webhooks-missing` for `Low` while comparisons still pick up changes. Keep `updates-fail` at `Medium` because a security fix may be waiting. Review each priority against the consequence of waiting.

## Replacing the old sources

Do the work in dependency order and switch the sources together. Each old entry gets a review of its identity, originating system, local effect, causes, family, evidence, and rating. Check alarm coverage, priority, procedure, and detector during the same review.

1. Define systems in `shared`. Move platform transport errors, extend the faults root that already exists, then add its reporting and events and the alarms module.
2. Start with shared and top modes, then workloads, projects, audit, secrets, models, and agents. Bring the other declarations with their modules. Wire watchdog separately. Define a mode and finish its procedure and detection before adopting an alarm. Keep ideas with missing detection or procedures in the design and reserve their names. Generate the list of severe modes without coverage, with the gap explained in their descriptions.
3. Switch the site and callers to the Go definitions. Remove the hand-written fault collection and both YAML sets, their CUE and site schemas, loaders, `faultgen`, its Go catalog, `go:generate` and the Bazel copy into the checkout. Remove old records from fixtures, table and page tests, and the affected cases of `records_test`. Replace the hand-written coverage list and its check. Update all old link targets, the fault handling rules, architecture, process pages, alarm displays, and other record consumers in the same replacement.

Amend [RFC 0018's declarations](../0018-module-layout/wiring.md#declarations) to use `Failure` for an occurrence and `FailureModeSpec` for its definition. Main already describes Go as the source for generated pages there. Reverse any remaining page-to-Go direction, fix the platform folders in [the tree](../0018-module-layout/index.md#the-folders), and amend its [import rules](../0018-module-layout/rules.md#imports) and [move order](../0018-module-layout/moving.md#order). In [RFC 0002](../0002-errors/index.md#proposal), replace the references to a page in the adapter rule, known-fault row, and unknown-failure triage with a Go definition. Update the reporting and workflow pages where they call for generated constants, `Wrap`, or an `unknown-failure` report.

## Earlier file and response designs

| Older design part | Disposition |
| --- | --- |
| Fault files per area, alarm frontmatter, embedded catalog, YAML loader and startup validation, schema versions, duplicate schemas and fixtures, generated Go IDs | Drop them. Typed declarations and one build check serve the program and site. Keep the issued-name check and test invalid declarations against Go. Replace the files and their readers in one change. |
| Separate priorities file, draft and active status, retired pages, and row anchors | Drop them. Priority comes from the rule, reviewed merge approves it, permanent names give definition links, and the ledger prevents reuse. Group the generated pages by system and let the site check links. |
| Separate reference landing page and navigation tree | Drop the hand-maintained tree. Use generated indexes in the site's existing knowledge navigation. |
| Error and refusal code files, generated constants, and redirects | Drop this design's proposed registry. RFC 0002 still governs refusals and public error codes. |
| Per-alarm procedure body and embedded dispatch brief | Keep the shared procedure pages. Later, alarm response decides how a responder gets the procedure and what goes in the brief. |
| Counts of faults by action score and ranked undetected rows | Drop the score tables. Generate coverage from the hierarchy, keep evidence by the claim, and name gaps in detection. Set intervals and thresholds in the later detector design. |
| Alerts and rejected candidates | Keep them out of the rules catalog because they call for no response. Later, status design decides how to show awareness without an alarm. |
| Priorities with response windows, classes, rises, chains, action permissions, deadlines, incident decisions, and overrides | Later, [alarm response](index.md#if-nobody-acts). Keep the urgency from `Priority`. |
| Acknowledgement, shelving, suppression, latching, reset and dispositions, occurrence and assignment history, definition hashes, delivery, outside probe, trials, and review | Defer to the design for alarm handling and delivery. Keep open questions in those designs. |
| Retry limits, restrictions, safe mode, recovery steps, and when work ends | Later, [fault response](../../engineering/architecture/fdir/responses.md). |

## Draft records

- **Need.** The operator can trace a failure to its origin and find what to do.
- **Requirements.** The program and site share one definition. A mode page links to its causes, effects, and covering alarms. Alarm pages link to their procedures.
- **Constraints.** Names keep their identity. The platform returns plain errors. The site builds from the Go definitions.
- **Systems.** Add the agent, host, database, Temporal, NATS and registry to show where conditions begin. The fault and alarm modules own the catalog and its evaluation.
- **Failure modes.** Draft the operating conditions and top effects named in the hierarchy. Build errors catch malformed definitions before afakt runs.
- **Alarms.** Draft a service outage rule with a procedure that can check the dependency and verify recovery. The build tells the author what to fix in a definition.
- **Event.** Faults tells the alarms module when a reporter sees a failure or clears a lasting condition.

Write records after the operator's first reading and the joint review of records and events. Wait for a decision before writing code.
