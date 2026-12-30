---
type: RFC
title: Fault and alarm definitions
description: Define failure modes, alarm rules, and systems in Go. Show what failed, where it began, and what to do.
x-afakt-id: 01mb3kh5v3e91b1f0ty5gn8f7r
x-afakt-label: RFC-0021
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T17:12:00Z"
tags: [go, faults, alarms]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault and alarm definitions

When the database is unavailable, afakt can lose a service it needs to start work. The database outage and the loss of service are two **failure modes**. One outage is a **failure**. An **alarm rule** says which failures can call for action. Each **alarm** is one occurrence of that rule. Severity rates the harm from a failure mode. Priority tells the operator when to act on an alarm.

**Settled.** Define failure modes, alarm rules, and systems in Go. Build their pages from Go and keep procedures as pages. Give each mode one written local effect and put the hierarchy in the first version. Review every definition as it moves. Merging the reviewed change approves it. See [what moves and what goes](changes.md).

## Go packages

| Package | What it holds and uses |
| --- | --- |
| `internal/modules/shared` | `System`, `SystemSpec`, and system handles. Parents are other system values in this package. |
| `internal/modules/faults` | The public types and constructors for modes and failures. The manager publishes failure reports and clears through `internal/modules/faults/events`. |
| `internal/modules/alarms` | The public types and constructors for rules and alarms. Its `internal/subscribers/faults.go` takes events from `faults/events` and passes them to the evaluator. Imports go from alarms to faults. |
| A module's `faults` and `alarms` | Export the declarations using their type packages and `shared`. Each folder exports `All` for program wiring. It contains declarations and their embedded descriptions. |
| `internal/modules/faults/faults` | The top modes and shared declarations, including an upper mode that would create a cycle in its own module. Callers can import the relevant declarations by alias. |

**Proposed import rules.** In [RFC 0018's import table](../0018-module-layout/modules.md#imports), let a module's `alarms` import its sibling `faults`. Add the reporter package below to the public folder list in M2 and the import table in M15. Keep M10 for the declaration lists. Tighten M20 so that platform imports only `shared` from modules. Keep M14, M19, M50, and M55. Put API reporting middleware outside `internal/httpapi` in the program wiring. Keep [watchdog](../../engineering/architecture/fdir/watchdog.md) separate, so it can observe a stopped server.

**What if the hierarchy needs an import back toward a caller?** Recommend excluding imports between failure declaration packages from the module graph check in M18. The top declarations then can import a lower module's declarations even when that module uses the faults root. Go still checks the package graph. If an upper mode would cross M19 or close a Go import cycle in its owner, move it to `faults/faults`. If a lower declaration would then import that same package, move the declarations needed to break the cycle there too. Check M18 on all other imports apart from the existing subscriber exception. Keep declaration packages free of runtime wiring. See [the numbered rules](../0018-module-layout/rules.md#imports).

## Failure modes and effects

**Proposed hierarchy.** An upper mode lists its immediate causes in `CausedBy`. A mode can cause more than one upper mode. The effect of a lower system's failure becomes a mode at the higher level. This follows the integration model of the European Cooperation for Space Standardization in its [failure analysis standard](https://ecss.nl/standard/ecss-q-st-30-02c-failure-modes-effects-and-criticality-analysis-fmeafmeca/). Follow the system hierarchy and allow skipped levels. Use the local effect of each immediate upper mode for effects at the next level and that of each reachable top for end effects. An occurrence records which of those possibilities happened.

Reverse today's `can-cause` links, then review them against the new system tree. For example, a damaged image disk can lead to a failed workload start. A host restart leading to a full disk links conditions at the same level. Keep that explanation in the cause text, and link each condition to the upper effect it can cause.

Cross-branch links, such as a database outage followed by an interrupted workload create, belong under their common upper effect. Keep the sequence in its description. Apply the same treatment to links that could go both ways.

**Proposed top modes.** Map the [current outcome categories](../../processes/fault-management/fault-pages.md#outcomes) to the duties below. Review modes against all applicable duties as they move.

| Current outcome | Proposed top modes |
| --- | --- |
| `service-down` | `server-unavailable`, `service-unavailable`, `worker-unavailable` |
| `cannot-start` | `workload-start-failed`, `agent-start-failed` |
| `work-blocked` | `workload-unresponsive`, `workload-blocked`, `agent-unresponsive`, `agent-blocked` |
| `cannot-stop` | `workload-stop-failed` |
| `work-lost` | `work-lost` |
| `wrong-answer` | `result-wrong`, `record-lost` |
| `exposed` | `credential-exposed`, `data-exposed` |
| `not-cleaned-up` | `update-failed`, `resource-left-behind` |
| `computer-affected` | `host-affected` |

**How fine should the split be?** Recommend qualifying the thing where it helps the reader place it, such as `workload-start-failed`. Split a mode only when afakt can tell the cases apart and the response or severity differs. Blocked workloads still answer but can't make progress. An unresponsive workload fails to answer. Keep finer distinctions in the cause text. Put database, Temporal, NATS and registry outages, a full host disk, exhausted host memory, and a lost host below the tops. Add systems for the agent, host, database, Temporal, NATS, and registry. Put shared dependencies under afakt and the agent under the workload where it runs.

Name a failed action `<thing>-failed`. Report it once when it happens. An ended attempt has no clear, even when a new attempt works. Use an adjective for a lasting condition, such as `unavailable`, `unresponsive`, `blocked`, or `degraded`. Report it when found and clear it when it ends. **Proposed.** Use an explicit kind for reporting so a name such as `record-lost` can still say that it records one occurrence. Apply the new naming guidance to new modes and keep the [issued names](changes.md#keeping-a-name) of modes kept after review.

**Proposed severity check.** Rate each mode on its own. Modes with the same end effect can do different harm. From lowest to highest, `Negligible` is a small setback, `Major` blocks work or needs repair, `Critical` defeats an essential function or puts work at serious risk, and `Catastrophic` can lose work or expose protected data. Refuse an unset value. A lower mode's rating must be at most the worst of its immediate upper modes' ratings. A `Critical` or `Catastrophic` mode needs a passing test before release. Count observed failures. This design assigns neither a probability nor a computed criticality to software modes.

### Defect families

Use the [Common Defect Enumeration (CDE) published by `Waru`](https://www.waru.edu/artifact/appndix-b-common-defect-enumeration-cde). These are afakt's descriptions of the categories.

| Code | Use when the defect is in |
| --- | --- |
| `SM` | Keeping or changing state, such as keeping a claim after release. |
| `EH` | Spotting an error or dealing with it afterward. |
| `FC` | Providing the behavior that a function promises. |
| `PR` | Taking in, transforming, or writing data during an operation. |
| `T` | Meeting a deadline or doing work at the right time. |
| `U` | Making a control or result understandable and usable. |
| `DD` | Defining data shapes, meanings, or valid values. |
| `SE` | Doing steps in the order their dependencies require. |
| `A` | The method for computing or choosing the result. |
| `ML` | Training a machine learning model or applying its output. |

**What if none fits?** A disk filled by ordinary use or a host lost to a power cut has no defect family on that evidence. A leak that fills the disk may belong to `SM`. Define that failure separately if it warrants a different response. Require `CDEFamily` below the tops. Recommend an explicit `OutsideCDE` value, outside the ten codes, with the reason in the description. Zero marks a top mode. In review, check whether the condition comes from outside the software or the defect family still needs investigation.

## Go declarations

These are the proposed public signatures. Definition values keep their fields private, and constructors and accessors copy slices. A system has a stable name and a spec with a title, description, and parent. System values form one rooted tree. `shared.NewSystem` sets the parent at initialization, with no later writes. Go rejects initializer cycles in these declarations.

```go
// Package shared.
type System struct {
	name string
	spec SystemSpec
}

type SystemSpec struct {
	Title, Description string
	Parent             *System
}

func NewSystem(name string, spec SystemSpec) *System
```

```go
// Package faults.
type Severity uint8

const (
	Negligible Severity = iota + 1
	Major
	Critical
	Catastrophic
)

type CDEFamily string

const (
	SM         CDEFamily = "SM"
	EH         CDEFamily = "EH"
	FC         CDEFamily = "FC"
	PR         CDEFamily = "PR"
	T          CDEFamily = "T"
	U          CDEFamily = "U"
	DD         CDEFamily = "DD"
	SE         CDEFamily = "SE"
	A          CDEFamily = "A"
	ML         CDEFamily = "ML"
	OutsideCDE CDEFamily = "outside-cde"
)

type Kind uint8

const (
	Once Kind = iota + 1
	Condition
)

type FailureMode struct {
	name string
	spec FailureModeSpec
}

type FailureModeSpec struct {
	System                     *shared.System
	Title, Description         string
	LocalEffect, Cause, Remedy string
	Kind                       Kind
	Severity                   Severity
	CDEFamily                  CDEFamily
	CausedBy                   []*FailureMode
}

type Failure struct {
	Mode    *FailureMode
	Subject string
	Causes  []error
}

func NewFailureMode(name string, spec FailureModeSpec) *FailureMode
func New(mode *FailureMode, subject string, causes ...error) *Failure
func (f *Failure) Error() string
func (f *Failure) Unwrap() []error
```

```go
// Package alarms.
type Priority uint8

const (
	High Priority = iota + 1 // Act now.
	Medium                  // Act today.
	Low                     // Act this week.
)

type Rule struct {
	name string
	spec RuleSpec
}

type Alarm struct {
	Rule    *Rule
	Subject string
}

type RuleSpec struct {
	System                           *shared.System
	Title, Description               string
	Priority                         Priority
	Modes                            []*faults.FailureMode
	Consequence, EndsWhen, Procedure string
}

func NewRule(name string, spec RuleSpec) *Rule
func New(rule *Rule, subject string) *Alarm
```

**Proposed coverage.** A rule must cover at least one mode. Only the rule evaluator opens alarms, and a rule on an upper mode covers its descendants. The alarm page derives its severity from the worst rating in that set. Add a rule at the level where its procedure fits every covered mode. How rules use counts, rates, and windows over reports comes later.

### Example

![A service can become unavailable because its database is unavailable. The rule references the service mode and covers both.](./service-outage.d2)

These files show an outage of a database running on its own and the loss of a service that can follow. Each description is Markdown beside its Go file and enters the spec with `go:embed`. The example procedure would land with the example rule.

```go
// internal/modules/shared/systems.go, alongside the Afakt and Server declarations.
package shared

import _ "embed"

//go:embed database.md
var databaseDescription string

var Database = NewSystem("database", SystemSpec{
	Title: "Database", Description: databaseDescription, Parent: Server,
})
```

```go
// internal/modules/faults/faults/faults.go
package faults

import (
	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/shared"
)

//go:embed database-unavailable.md
var databaseDescription string

//go:embed service-unavailable.md
var serviceDescription string

var DatabaseUnavailable = faults.NewFailureMode("database-unavailable", faults.FailureModeSpec{
	System: shared.Database, Title: "Database unavailable", Description: databaseDescription,
	LocalEffect: "The database accepts no connections.",
	Cause:       "The database stopped accepting connections outside afakt.",
	Remedy:      "Restore the database connection.",
	Kind:        faults.Condition,
	Severity:    faults.Major,
	CDEFamily:   faults.OutsideCDE,
})

var ServiceUnavailable = faults.NewFailureMode("service-unavailable", faults.FailureModeSpec{
	System: shared.Afakt, Title: "Service unavailable", Description: serviceDescription,
	LocalEffect: "The operator cannot start work that needs the service.",
	Cause:       "A dependency cannot serve requests.",
	Remedy:      "Check which dependency is unavailable.",
	Kind:        faults.Condition,
	Severity:    faults.Major,
	CausedBy:    []*faults.FailureMode{DatabaseUnavailable},
})

func All() []*faults.FailureMode {
	return []*faults.FailureMode{DatabaseUnavailable, ServiceUnavailable}
}
```

```go
// internal/modules/alarms/alarms/alarms.go
package alarms

import (
	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/alarms"
	"go.tbhb.dev/afakt/internal/modules/faults"
	commonfaults "go.tbhb.dev/afakt/internal/modules/faults/faults"
	"go.tbhb.dev/afakt/internal/modules/shared"
)

//go:embed service-unavailable.md
var serviceDescription string

var ServiceUnavailable = alarms.NewRule("service-unavailable", alarms.RuleSpec{
	System: shared.Afakt, Title: "Restore a service", Description: serviceDescription,
	Priority:    alarms.Medium,
	Modes:       []*faults.FailureMode{commonfaults.ServiceUnavailable},
	Consequence: "Work that needs the service stays blocked.",
	EndsWhen:    "The service answers requests again.",
	Procedure:   "processes/fault-management/alarms/restore-a-service.md",
})

func All() []*alarms.Rule { return []*alarms.Rule{ServiceUnavailable} }
```

## Naming and reporting failures

**On main.** The faults root already has a name-only `FailureMode`, `NewFailureMode(name)`, `Wrap` and `Of`. `Call` and `Retry` produce reports with handling, unresolved and ended states, and can record telemetry. It also has a log reporter, a transport that times out a silent HTTP response, and test helpers. Add the spec and public `Failure` in place of the private wrapped error. Rename `Options.Fault` and `Report.Fault` to `Mode`. Keep the present retry and error behavior. Move the HTTP transport and its error types into platform and move reporting into the wrapper package.

**Where platform meets a failure.** On main, `internal/platform` has no faults import. The dependency the move must remove is in the adapters that would go there. `internal/adapter/outbound/nats/streams.go` uses `internal/support/faults` in `StreamErrors.Report`, called by server bootstrap. Keep the separate plain `Events` and `Content` errors from `EnsureStreams`, with safe error text. Delete its `Report` method. At startup a server wiring callback returns the failure to the reporting wrapper. Keep the startup decision in the caller, which can proceed after a stream fails. If `EnsureStreams` also returns a content error, the callback for that result names it `content-store-unavailable`. The caller runs setup once and passes each result to its wrapper.

```go
func eventStreamFailure(err error) error {
	if err == nil {
		return nil
	}
	return faults.New(commonfaults.EventStreamUnavailable, "external events", err)
}
```

The registry adapter's `ErrSilent` check then uses the platform transport error and the bundle fetch adapter's `faults.Call` moves to its caller. For each case, the site links the naming call and the possible origins separately. For events it follows `EnsureStreams` and the assignments to `Events` back to the errors they return.

**Proposed occurrence and report boundary.** `faults.New` builds an error without reading a clock or using a context. An upper failure can include a lower one in `Causes`, and `errors.As` finds a failure through the error chain. Give an ordinary propagated error its first proven name, closest to the cause. Add an upper occurrence only when afakt observes the upper failure too. Report those observations once even if the same error passes through other wrappers. Send the mode name and subject across a process boundary, and resolve the mode against the catalog there. Wire a reporter with `Report` and `Clear` once in each reporting program.

Follow [RFC 0002](../0002-errors/index.md#proposal). An unknown failure stays a plain error and gets one log entry where it ends. Skip reports for refusals and cancellations. If a refusal comes from a known failure, the wrapper that observed the failure reports it. Preserve the first error alongside any failed cleanup and preserve public error codes, retry policy, and exit status. Before a local workload has a record, show the error with its name and skip reporting.

| Situation | Proposed reporting procedure |
| --- | --- |
| Returned error | Name it at the first caller that can identify it, or pass an already named error through. The retry wrapper reports inside `Call` or `Retry`. API middleware reports only failures the API owns. An API handler can pass a failure through after another wrapper reports it. |
| Detector | Return the finding and subject to the runner. The runner reports the first finding and clears a lasting condition when the check verifies recovery. The watcher reports a dead program or a lost worker when it detects either condition. |
| Event subscriber | Return the failure to the subscriber wrapper. It reports after the handler returns, using the event identity to avoid reporting the same observation on redelivery. Pass the error back for the delivery retry policy. |
| Temporal activity or workflow | Return the failure from the activity and let Temporal retry it. Give a timeout its mode in the activity registration when the timeout identifies a known condition. The wrapper around the activity reports what it observes during retries. The workflow wrapper submits the final transition through a reporting activity keyed by the same observation, including timeouts or worker loss that a returned error can't show. Skip reporting when Temporal replays a workflow. |
| Guard, hook, or transaction | Return an error or finding to the wrapper that would report it. Call the reporter after the transaction has ended and only report outcomes that actually occurred. |

**Who may import reporting?** Recommend `internal/modules/faults/faultreport` for the reporter, the reporting wrappers and the moved `Call` and `Retry`. Use `depguard` or `go-arch-lint` to allow that package only at named wrapper and wiring sites, and keep reporter values there. Ban the faults packages in every `internal/domain` with `depguard`. Domain returns domain errors and app gives them names. Use `ast-grep` to reject direct reporter calls in guards, hooks, workflow bodies and transaction callbacks, including ones in an allowed package. Review callbacks where a helper starts the transaction. Keep platform and SDK restrictions in the layer tests.

## If nobody acts

**Open.** Who hears about an unanswered alarm, after how long, and what may the server or an agent do on its own? Recommend deciding this with the alarm response design. See [handover](../../engineering/architecture/alarms/index.md#handover-conditions), [delivery](../../engineering/architecture/alarms/delivery.md), and [recovery](../../engineering/architecture/fdir/recovery.md). Service level objectives are out of scope.
