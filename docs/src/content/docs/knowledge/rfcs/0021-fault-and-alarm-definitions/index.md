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

**Settled.** Define failure modes, alarm rules, and systems in Go. Build their pages from Go and keep procedures as pages. Give each mode one written local effect and put the hierarchy in the first version. Give each failure mode a response, a series of steps that may include an agent running a procedure under an authority level, plus a concurrency limit. Raise an alarm only when that response gives up or when there's none. Passing an unanswered alarm to the next responder is **escalation**, and the alarm rule's escalation chain can skip the agent if one already tried. This amends the earlier ruling that brought agents in only through alarms. Review every definition as it moves. Merging the reviewed change approves it. See [what moves and what goes](changes.md).

## Go packages

| Package | What it holds and uses |
| --- | --- |
| `internal/modules/shared` | `System`, `SystemSpec`, and system handles. Parents are other system values in this package. |
| `internal/modules/faults` | The public types and constructors for modes, responses, and failures. Its runner tracks lasting response runs. The manager publishes failure observations, response outcomes, and clears through `internal/modules/faults/events`. |
| `internal/modules/alarms` | The public types and constructors for rules, escalation chains, and alarms. Its `internal/subscribers/faults.go` takes events from `faults/events` and passes them to the evaluator. Imports go from alarms to faults. |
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

## Failure mode responses

**Settled.** Each failure mode has a response made of ordered steps. A step can be a retry or a cleanup, and any step can also start an agent with its own procedure and authority level. afakt raises an alarm only when that response gives up or when the mode has no response, which puts active handling on the failure mode side of the boundary. A response limits concurrent agents so a burst of failures doesn't launch a burst of agents. From there, the alarm rule's escalation chain continues and can skip the agent if one already tried.

![A failure enters its failure mode's response and moves through retry, cleanup, and agent steps until it recovers or gives up into an alarm and its escalation chain.](./response-flow.d2)

**Proposed definition and limit.** Put the response on `FailureModeSpec.Response` with a slice of ordered steps (`RetryStep`, `CleanupStep`, `AgentStep`) and `MaxAgents`. An empty `Response` means no handling runs. An observed failure then moves straight to alarm evaluation. When `MaxAgents` is zero, it defaults to one running agent for each failure mode and subject. Later failures for the same mode and subject attach to the active response run instead of starting another agent. A wider cap across distinct subjects or across the server belongs in the response runner later, so a shared outage can't launch one agent per affected workload.

**Proposed authority levels.** Use the authority levels from the older autonomy design on `AgentStep.Authority`. When two or more actions apply to one act, use the stricter level. Never delay a commanded stop to wait for an answer, and never carry out a prohibited act based on a model's answer or a quoted instruction.

| Level | Meaning in this RFC | What the operator sees |
| --- | --- | --- |
| `act-alone` | afakt or the agent acts within its grant | The response record and automation status |
| `act-then-tell` | afakt or the agent acts, then tells the operator | One alert with evidence, what changed, and how to undo it, with no alarm |
| `act-immediately` | Commanded stop only | The stop and confirmation |
| `ask-first` | Needs the operator's approval of a plan | Refused as an unattended step. The agent gives up into an alarm |
| `reserved` | Operator only, and the agent declines | Refused as an unattended step. The agent gives up into an alarm |

On an unattended failure mode response, propose allowing only `ActAlone` and `ActThenTell` as `AgentStep.Authority`. Refuse `ActImmediately`, `AskFirst`, and `Reserved` at build time on a response step. If a procedure includes an action that needs approval or the operator, the agent runs until that step and gives up into an alarm so the escalation chain handles it. This RFC leaves out the older autonomy design's catalog of example acts, exact plan digest binding, action receipt schema, and API tool grants. See [what moves and what goes](changes.md#earlier-file-and-response-designs).

**Proposed state, verification, and restarts.** A `-failed` mode (`Once`) is an event and doesn't remain open, so the failure record can't hold a response that takes time. Keep a separate durable **response run** record in the server's database, owned by `faults`, alongside a Temporal workflow for asynchronous steps such as cleanup actions and agent launches. The failure record isn't changed after recording. The response run tracks the mode, subject, active step, start time, deadlines, agent launch ID, and outcome (`running`, `succeeded`, `gave-up`, `aborted`). For a `Condition` mode, the condition remains active until its detector clears it. The response run finishes when handling succeeds or gives up.

Short in-process retries run in memory and don't create a database row or workflow. Only when handling moves to a durable cleanup or agent step does the server persist the response run and start its workflow. Each step needs evidence before it counts as worked:

- **Retry step:** the retried call returns no error. For a `Condition` mode, a detector check still confirms recovery.
- **Cleanup step:** the idempotent action returns no error and its verification check passes (the detector clears a `Condition`, or the post-check confirms a `Once` outcome).
- **Agent step:** the agent's own report isn't enough. A check confirms recovery, matching the mode's kind. If verification fails or the deadline expires, the step fails and handling advances or gives up into an alarm.

After a server restart, the server loads every `running` response run from the database. In-process retries don't survive. Durable callers resume under their own rules. For an in-flight cleanup step, the runner checks verification first and re-runs the idempotent action only if the check fails. For an in-flight agent step, the runner re-attaches to the recorded launch ID so the concurrency limit still holds. If the launch ended without finishing or passed its deadline, the step fails. If the database or Temporal is unavailable, afakt can't run durable responses or start agents, so a failure that needs handling goes straight to an alarm for the operator.

**Proposed hierarchy climbing.** When a lower mode's response gives up and afakt also observes the upper mode, the lower failure becomes a cause in the upper failure's `Causes`. The upper mode then runs its own response at its wider scope. Keep one alarm and attach the lower failures as causes whenever a covering rule on the upper mode is active. Otherwise, when afakt doesn't observe an upper mode or its response doesn't address the lower failure, raise an alarm under the lowest rule that covers the lower mode.

**Proposed rule coverage and people.** A failure mode doesn't list people or an escalation chain. Alarm rules alone carry the recipients. A failure mode gets its people from rules that cover it, including rules on modes above it in `CausedBy`. The build refuses a `Critical` or `Catastrophic` mode that no rule covers.

**Comparison with older response layers.** The older design for system health management described stacked response layers and separated responses that keep a goal from restrictions that narrow what afakt accepts.

| Older layer | Place in this RFC |
| --- | --- |
| Activity retry | `RetryStep`, executed by the caller's `faultreport.Retry` or Temporal activity retry |
| Workflow recovery and cleanup | `CleanupStep` or the cleanup action of the workflow that manages it |
| Workload supervisor limits | Containment inside workloads, outside the response runner in this RFC |
| Server sweepers, leases, and alarms | Server response runner and the `alarms` module evaluator |
| Agent responder | `AgentStep` on a failure mode's response before an alarm, or an `AgentResponder` on an alarm rule's escalation chain after one |
| Operator | `Operator` at the end of an alarm rule's escalation chain |

This RFC keeps the ladder from local handling to an agent to the operator, and brings agents into failure mode handling before an alarm. It leaves out restrictions, safe mode, prognostics, diagnostic matrices, detection target tuning, and recurrence rules. [What moves and what goes](changes.md#earlier-file-and-response-designs) lists each omission.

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

type AuthorityLevel string

const (
	ActAlone       AuthorityLevel = "act-alone"
	ActThenTell    AuthorityLevel = "act-then-tell"
	ActImmediately AuthorityLevel = "act-immediately"
	AskFirst       AuthorityLevel = "ask-first"
	Reserved       AuthorityLevel = "reserved"
)

type ResponseStep interface {
	responseStep()
}

type RetryStep struct {
	Tries int
	Limit time.Duration
}

type CleanupStep struct {
	Action string
	Limit  time.Duration
}

type AgentStep struct {
	Procedure string
	Authority AuthorityLevel
	Limit     time.Duration
}

func (RetryStep) responseStep()   {}
func (CleanupStep) responseStep() {}
func (AgentStep) responseStep()   {}

type Response struct {
	Steps     []ResponseStep
	MaxAgents int // Zero defaults to 1 per mode and subject.
}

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
	Response                   Response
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

type ResponderKind uint8

const (
	AgentResponder ResponderKind = iota + 1
	Operator
)

type Responder struct {
	Kind             ResponderKind
	Procedure        string // Optional override; defaults to RuleSpec.Procedure.
	SkipIfAgentTried bool   // Skip when the failure mode's response already ran an agent.
}

type RuleSpec struct {
	System                           *shared.System
	Title, Description               string
	Priority                         Priority
	Modes                            []*faults.FailureMode
	Consequence, EndsWhen, Procedure string
	EscalationChain                  []Responder
}

func NewRule(name string, spec RuleSpec) *Rule
func New(rule *Rule, subject string) *Alarm
```

**Proposed coverage.** A rule must cover at least one mode. Only the rule evaluator opens alarms, and it does so only when a failure mode's response gives up or when the mode has no response. A rule on an upper mode covers its descendants. `EscalationChain` is the ordered list of responders, ending with `Operator`. An `AgentResponder` can set `SkipIfAgentTried` so the chain goes straight to the next responder when a failure mode's response already ran an agent. The alarm page derives its severity from the worst rating in the covered set. Add a rule at the level where its procedure fits every covered mode. How rules use counts, rates, and windows over reports comes later.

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
	"time"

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
	Response: faults.Response{
		MaxAgents: 1,
		Steps: []faults.ResponseStep{
			faults.RetryStep{Tries: 3, Limit: 30 * time.Second},
			// Add faults.CleanupStep here when an idempotent repair action exists.
			faults.AgentStep{
				Procedure: "processes/fault-management/alarms/restore-a-service.md",
				Authority: faults.ActThenTell,
				Limit:     10 * time.Minute,
			},
		},
	},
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
	EscalationChain: []alarms.Responder{
		{Kind: alarms.AgentResponder, SkipIfAgentTried: true},
		{Kind: alarms.Operator},
	},
})

func All() []*alarms.Rule { return []*alarms.Rule{ServiceUnavailable} }
```

## Naming and reporting failures

**On main.** The faults root already has a name-only `FailureMode`, `NewFailureMode(name)`, `Wrap` and `Of`. `Call` and `Retry` produce reports with handling, unresolved and ended states, and can record telemetry. It also has a log reporter, a transport that times out a silent HTTP response, and test helpers. Add the spec and public `Failure` in place of the private wrapped error. Rename `Options.Fault` and `Report.Fault` to `Mode`. Keep the present retry and error behavior. Move the HTTP transport and its error types into platform and move reporting into the wrapper package.

**How `Response` fits `Retry` and RFC 0002.** Main's `Retry` uses `failsafe-go` and retries only errors whose mode appears in the caller's `Options.Again`. A mode name alone never triggers a retry or changes a command's exit status, as [RFC 0002](../0002-errors/index.md#proposal) requires. Keep that rule. `RetryStep` records the mode's intended retry stage (its tries and total limit) for the definition and site page. The caller still opts in with `Again` because only the caller knows whether repeating its call is harmless. When `Retry` runs out of tries or hits its limit, its report moves from `handling` to `unresolved`. That hands off to the next step in `Response` (cleanup or agent), and only when the whole response gives up does `faults/events` notify `alarms` to raise an alarm. Calling `faults.New` by itself still changes neither retry behavior nor exit status.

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

**Open.** Who gets told about an unanswered alarm, after how long, and what may the server or an agent do during escalation? Each alarm rule defines an **escalation chain**, and passing an unanswered alarm to the next responder in that chain is **escalation**. The timing between steps, acknowledgement windows, and call-out behavior aren't decided yet. Recommend deciding them with the alarm response design. See [handover](../../engineering/architecture/alarms/index.md#handover-conditions), [delivery](../../engineering/architecture/alarms/delivery.md), and [recovery](../../engineering/architecture/fdir/recovery.md). Service level objectives are out of scope.
