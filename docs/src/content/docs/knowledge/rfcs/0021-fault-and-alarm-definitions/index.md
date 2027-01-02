---
type: RFC
title: Fault and alarm definitions
description: Define failure modes, alarm rules, and systems in Go. Show what failed, where it began, and what to do.
x-afakt-id: 01mb3kh5v3e91b1f0ty5gn8f7r
x-afakt-label: RFC-0021
x-afakt-rfc-status: approved
generated:
  by: codex/gpt-6
  at: "2026-12-30T17:12:00Z"
tags: [go, faults, alarms]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault and alarm definitions

When the image registry is unavailable, afakt can lose a service it needs to start work. The registry outage and the loss of service are two **failure modes**. One outage is a **failure**. An **alarm rule** says which failures can call for action. Each **alarm** is one occurrence of that rule. Severity rates the harm from a failure mode. Priority tells the operator when to act on an alarm.

**Settled.** Define failure modes, alarm rules, and systems in Go. Build their pages from Go and keep procedures as pages. Give each mode one written local effect and put the hierarchy in the first version. Give each failure mode a response, a series of steps that may include an agent running a procedure under an authority level, plus a concurrency limit. Giving up, or having no response, makes an alarm possible, but a rule raises one only if someone has to act. Without a covering rule, afakt records and counts the failure and does nothing else. Some cases can't wait for the response, such as a credential that may have leaked or damage that's happening now. For those and the other cases that [alarm management](../../engineering/architecture/alarms/index.md#levels) always treats as `now`, afakt raises the alarm at the same moment as containment, beside the response. A `High` alarm reaches the operator and an agent at once. Passing an unanswered alarm to the next responder is **escalation**, and the alarm rule's escalation chain can skip the agent if one already tried, but only below `High`. This amends the earlier ruling that brought agents in only through alarms. Review every definition as it moves. Merging the reviewed change approves it. See [what moves and what goes](changes.md).

## Go packages

This plan starts from main. The root of `internal/modules/faults` has the name-only `FailureMode`, `Wrap`, `Of`, `Named`, `State`, `Report`, `Reporter`, and `LogReporter`. `internal/platform/retry` has `Call`, `Retry`, their telemetry, the HTTP transport that times out a silent response, and `retrytest`. It imports the faults root, which [rule M20](../0018-module-layout/rules.md#imports) permits. None of these move.

| Package | What it holds and uses |
| --- | --- |
| `internal/modules/shared` | `System`, `SystemSpec`, and system handles. Parents are other system values in this package. |
| `internal/modules/faults` | The root has the public types and constructors for modes, responses, checks, actions, and failures, plus today's reports and reporter. The module records reports and publishes observations and clears through `faults/events`. It launches nothing. |
| `internal/platform/retry` | Stays as on main. Its types change with the faults root. |
| `internal/platform/detect` | **Proposed.** Runs [detectors](#checks-actions-and-detectors) in any program and reports what they find. It imports the faults root only. |
| `internal/modules/responses` | **Proposed, new.** Runs responses. It has the response runs and their store, with a Temporal workflow that runs cleanup actions and starts the agents of response steps and escalation chains. Publishes outcomes through `responses/events`. |
| `internal/modules/alarms` | The public types and constructors for rules, escalation chains, and alarms, and the rule evaluator. Its subscribers hear `faults/events` and `responses/events`. |
| A module's `faults` and `alarms` | Export the declarations using their type packages and `shared`. Each folder exports `All` for program wiring. It contains declarations and their embedded descriptions, and no code that runs. |
| `internal/modules/faults/faults` | The top modes and shared declarations, including an upper mode that would create a cycle in its own module. Callers can import the relevant declarations by alias. |

**Which package runs a response? Proposed:** `responses`, a module above `agents`. `faults` can't do it, because `agents` names its failures through `faults`, so an import of `agents` from `faults` would be a cycle that M18 refuses. `responses` declares the call that starts an agent in the types of `agents`, the program package of `agents` offers it, and `cmd/` passes it in, as [RFC 0018 has calls between modules](../0018-module-layout/index.md#between-modules).

![Solid arrows are imports outside subscribers. Responses imports agents and faults. Agents imports faults and alarms. Alarms imports faults. The platform packages retry and detect import faults. Dashed arrows are subscribers: responses hears alarms and faults, and alarms hears responses and faults.](./imports.d2)

Outside subscribers, every import goes one way, and `faults` imports none of the other modules. Nothing but a subscriber imports `responses`. M18 leaves subscribers out, so `alarms` and `responses` can hear each other, as `forge` and `github` do.

**Proposed import rules.** In [RFC 0018's import table](../0018-module-layout/modules.md#imports), let a module's `alarms` import its sibling `faults`. M2, M10, M14, M15, M18, M19, M20, M50, and M55 don't change. Keep [watchdog](../../engineering/architecture/fdir/watchdog.md) separate, so it can observe a stopped server.

**What if the hierarchy needs an import back toward a caller?** Recommend excluding imports between failure declaration packages from the module graph check in M18. The top declarations then can import a lower module's declarations even when that module uses the faults root. Go still checks the package graph. If an upper mode would cross M19 or close a Go import cycle in its owner, move it to `faults/faults`. If a lower declaration would then import that same package, move the declarations needed to break the cycle there too. Check M18 on all other imports apart from the existing subscriber exception. See [the numbered rules](../0018-module-layout/rules.md#imports).

## Failure modes and effects

**Proposed hierarchy.** An upper mode lists its immediate causes in `CausedBy`. A mode can cause more than one upper mode. The effect of a lower system's failure becomes a mode at the higher level. This follows the integration model of the European Cooperation for Space Standardization in its [failure analysis standard](https://ecss.nl/standard/ecss-q-st-30-02c-failure-modes-effects-and-criticality-analysis-fmeafmeca/). Follow the system hierarchy and allow skipped levels. An upper mode's system must be above the system of each of its causes. Use the local effect of each immediate upper mode for effects at the next level and that of each reachable top for end effects. An occurrence records which of those possibilities happened.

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

**How fine should the split be?** Recommend qualifying the thing where it helps the reader place it, such as `workload-start-failed`. Split a mode only when afakt can tell the cases apart and the response or severity differs. Blocked workloads still answer but can't make progress. An unresponsive workload fails to answer. Keep finer distinctions in the cause text. Put database, Temporal, NATS and registry outages, a full host disk, exhausted host memory, and a lost host below the tops. Add systems for the agent, host, database, Temporal, NATS, and registry. Put shared dependencies, the database among them, directly under afakt, beside the server and the workers, so their modes can lead only to modes of afakt itself. Put the agent under the workload where it runs.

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

**Settled.** Each failure mode has a response made of ordered steps. A step can be a retry or a cleanup, and any step can also start an agent with its own procedure and authority level. A response limits concurrent agents so a burst of failures doesn't launch a burst of agents. While it runs, afakt is still handling the failure. When it gives up, afakt records and counts the failure, and a covering rule can raise an alarm. From there, the alarm rule's escalation chain continues and can skip the agent if one already tried, but only below `High`. Without such a rule, the record is the end of it.

![A flow from a reported failure through retry, cleanup, and agent steps to recovery or to giving up. After giving up, a covering rule raises or joins an alarm, and without one the failure is only recorded. An urgent rule goes straight to the alarm.](./response-flow.d2)

**Proposed definition.** Put the response on `FailureModeSpec.Response` with a slice of ordered steps (`RetryStep`, `CleanupStep`, `AgentStep`) and `MaxAgents`. A response that's empty or has only a `RetryStep` leaves the runner nothing to do. It has given up as soon as an `unresolved` report arrives.

### What starts a response

**Proposed: one trigger, a report with state `unresolved`.** `Call` and `Retry` send it when they give up, and a detector sends its findings the same way. A `handling` report starts nothing, because the caller is still trying. An `ended` report closes the run. After `faults` publishes the observation, `responses` starts the run at the first step that isn't a `RetryStep`. A retry belongs to the caller, who knows whether repeating the call is harmless. The runner never runs one.

A further report for a mode and subject with a running response joins it. Once the mode is at its [agent limit](#limits-for-a-shared-outage), a new subject joins too. After a run gives up, the same `Condition` doesn't get a new run until it has ended. Nor does a mode whose run gave up and raised an alarm that's still open. An [urgent alarm](#alarms-that-dont-wait) leaves the response running.

### Checks, actions, and detectors

**Proposed.** For each subject, a **check** answers whether it has a failure with `Present`, `Absent`, or `Unknown`. To repair one, an **action** changes something, and it has to be safe to run twice. Declare both as handles beside the modes. `FailureModeSpec.Check` names the check of a mode, and `CleanupStep.Action` names an action. A check with `Every` above zero is also a **detector**: `platform/detect` runs it on that schedule. It reports `unresolved` after `Fails` results of `Present` in a row, and `ended` after `Passes` results of `Absent`. An `Unknown` result changes neither count.

Declarations don't contain functions. A module's program package hands the function of each check and action to a `faults.Registry` in a `RegisterFaults` method, and `cmd/` passes that registry to whatever runs them: detectors, responses, and rules. A test of each program's wiring fails on a declared check or action that no program registers.

Each step needs evidence before it counts as worked:

- **Retry step:** the retried call returns no error. For a `Condition` mode, its check still confirms recovery.
- **Cleanup step:** the action returns no error and the mode's check says `Absent`.
- **Agent step:** the agent's own report isn't enough. The mode's check says `Absent`. If it doesn't, or the deadline expires, the step fails. Handling then advances or gives up.

For a `-failed` mode, `Absent` means that what the failed act was after is there now, such as an update that a later attempt installed. A mode with a cleanup or agent step needs a check.

**Proposed authority levels.** Use the authority levels from the older autonomy design on `AgentStep.Authority`. When two or more actions apply to one act, use the stricter level. Never delay a commanded stop to wait for an answer, and never carry out a prohibited act based on a model's answer or a quoted instruction.

| Level | Meaning in this RFC | What the operator sees |
| --- | --- | --- |
| `act-alone` | afakt or the agent acts within its grant | The response record and automation status |
| `act-then-tell` | afakt or the agent acts, then tells the operator | One alert with evidence, what changed, and how to undo it, with no alarm |
| `act-immediately` | Commanded stop only | The stop and confirmation |
| `ask-first` | Needs the operator's approval of a plan | Refused as an unattended step. The agent gives up |
| `reserved` | Operator only, and the agent declines | Refused as an unattended step. The agent gives up |

On an unattended failure mode response, propose allowing only `ActAlone` and `ActThenTell` as `AgentStep.Authority`. Refuse `ActImmediately`, `AskFirst`, and `Reserved` at build time on a response step. If a procedure includes an action that needs approval or the operator, the agent runs until that step and gives up. Such a mode needs an alarm rule, so the escalation chain can take the step. Review checks it. This RFC leaves out the older autonomy design's catalog of example acts, exact plan digest binding, action receipt schema, and API tool grants. See [what moves and what goes](changes.md#earlier-file-and-response-designs).

**Proposed state and restarts.** A `-failed` mode (`Once`) is an event and doesn't remain open, so the failure record can't hold a response that takes time. Keep a separate durable **response run** record in the server's database, owned by `responses`, alongside a Temporal workflow for asynchronous steps such as cleanup actions and agent launches. The failure record isn't changed after recording. The response run tracks the mode, its subjects, active step, start time, deadlines, agent launch ID, and outcome (`running`, `succeeded`, `gave-up`, `aborted`). For a `Condition` mode, the condition remains active until its check or an `ended` report clears it. The response run finishes when handling succeeds or gives up.

Short in-process retries run in memory and don't create a database row or workflow. Only when handling moves to a cleanup or agent step does `responses` persist the response run and start its workflow.

After a server restart, the server loads every `running` response run from the database. In-process retries don't survive. Durable callers resume under their own rules. For an in-flight cleanup step, the runner runs the check first and re-runs the action only if the check doesn't say `Absent`. For an in-flight agent step, the runner re-attaches to the recorded launch ID so the concurrency limit still holds. If the launch ended without finishing or passed its deadline, the step fails. If the database or Temporal is unavailable, afakt can't run durable responses or start agents from the server. A failure that needs handling then goes straight to the rules, and any alarm goes to the operator alone.

### Limits for a shared outage

**Proposed.** Subjects share agents. `MaxAgents` counts agents per failure mode, across all its subjects. Its zero value means one at a time. At the limit, a new subject joins the running response with the fewest subjects, at its present step. Each still has its own action and check. The procedure has the agent read the whole list. In the end the run succeeds for the confirmed subjects and gives up for the rest. One cap for the whole server, the key `responses.max_agents` (proposed default 3, a guess), counts every agent that `responses` starts. A step that waits for a free place keeps its time limit running, and fails when it passes.

**Settled.** The agents of a `High` alarm's chain count toward the server's cap on running agents and never wait for it.

### Climbing and coverage

**Proposed hierarchy climbing.** When afakt observes an upper mode, the `faults` module lists the open failures of its lower modes as causes of the upper failure. The upper mode then runs its own response at its wider scope. When a lower mode's response gives up while a rule on an upper mode has an open alarm, and the rule covers the lower mode, the failure joins that alarm. Otherwise the lowest rule that covers the mode raises it. That's the one whose listed mode is nearest. Without a covering rule, the failure is only a record, though an alarm on an upper mode still lists it as a cause.

**Proposed tie.** Rules tie when their listed modes are the same number of `CausedBy` steps above the failed mode, counting only paths that exceptions leave. One tied rule takes the failure, and the others don't raise for it. An urgent rule goes before one that isn't, and `ResponderSuspect` before the other urgent cases. Next comes the higher priority, then a rule with an open alarm, and last the name that sorts first. A failure never joins the open alarm of a tied rule whose priority is below another's.

**Proposed rule coverage and people.** A failure mode doesn't list people or an escalation chain. Alarm rules alone carry the recipients. A failure mode gets its people from rules that cover it, including rules on modes above it in `CausedBy`. The build refuses a `Critical` or `Catastrophic` mode that no rule covers. A lower-rated mode may have no rule.

**Comparison with older response layers.** The older design for system health management described stacked response layers and separated responses that keep a goal from restrictions that narrow what afakt accepts.

| Older layer | Place in this RFC |
| --- | --- |
| Activity retry | `RetryStep`, executed by the caller's `retry.Retry` or Temporal activity retry |
| Workflow recovery and cleanup | `CleanupStep` or the cleanup action of the workflow that manages it |
| Workload supervisor limits | Containment inside workloads, outside the response runner in this RFC |
| Server sweepers, leases, and alarms | The `responses` module and the `alarms` module evaluator |
| Agent responder | `AgentStep` on a failure mode's response before an alarm, or an `AgentResponder` on an alarm rule's escalation chain after one |
| Operator | `Operator` at the end of an alarm rule's escalation chain |

This RFC keeps the ladder from local handling to an agent to the operator, and brings agents into failure mode handling before an alarm. It leaves out restrictions, safe mode, prognostics, diagnostic matrices, detection target tuning, and recurrence rules. [What moves and what goes](changes.md#earlier-file-and-response-designs) lists each omission.

## Alarm rules

**Proposed coverage.** A rule must cover at least one mode. A rule on an upper mode covers its descendants. In the server, only the rule evaluator opens alarms. It does so when the response of a covered mode gives up, or at once for an [urgent rule](#alarms-that-dont-wait). Write a rule only where someone has to act. That's where nobody would notice in time, and somebody can prevent what waiting would cost. `EscalationChain` is the ordered list of responders, ending with `Operator`. A `Medium` or `Low` alarm goes down its chain, and an `AgentResponder` there can set `SkipIfAgentTried`. The chain then goes straight to the next responder when a response to one of the alarm's failures already ran an agent. The alarm page derives its severity from the worst rating in the covered set. Add a rule at the level where its procedure fits every covered mode. Alarms on a rate or an error budget come later, with the design of alarm expressions.

**Settled.** A `High` alarm reaches the operator and an agent at once, and goes to every responder of its chain. The build refuses a `High` rule whose chain has no `AgentResponder`, and with it every [urgent rule](#alarms-that-dont-wait) without one.

**Settled.** A `High` alarm always reaches an agent, even if the failure's response already tried one. A skipped agent doesn't hear of the alarm. For that reason, the build refuses `SkipIfAgentTried` on a `High` rule.

**Proposed.** Where no agent can start, as [without the database](../../engineering/architecture/alarms/index.md#while-the-server-is-down) or from the observer, the operator still hears at once.

**Proposed exceptions.** `RuleSpec.Except` keeps a lower mode out of an upper rule. An entry is a mode and a written reason. It takes that mode out of the rule's coverage, along with every lower mode that the rule reaches only through it, though another rule can still cover them. An excepted failure still shows as a cause in an alarm that another failure raised. The build refuses an entry without a reason, or for a mode that isn't below one of the rule's modes.

### Alarms that don't wait

**Settled.** In these cases, afakt raises the alarm at the same moment as containment and runs the response beside it:

| Case | `RuleSpec.Urgent` |
| --- | --- |
| A credential may have leaked | `CredentialLeaked` |
| afakt couldn't contain a workload | `ContainmentFailed` |
| Damage is happening now | `DamageNow` |
| A matter of security that afakt contains | `SecurityMatter` |
| The alarm system doesn't work, or has stopped sending | `AlarmPathBroken` |
| Permissions or alarm definitions changed without a review | `UnreviewedChange` |
| The agent that should answer is the suspect | `ResponderSuspect` |

**Proposed mark.** `RuleSpec.Urgent` names the case. Its zero value, `NotUrgent`, waits for the response. An urgent rule raises on the first report of a covered mode, in any state, so a `handling` report is enough. The response goes on beside the alarm. The build refuses an urgent rule that isn't `High` or that has `Except`. Its chain's agent gets the alarm at once, as for every `High` rule, and the response of the same failure skips its own agent step, so two agents don't work on one thing. In `ResponderSuspect`, a different agent answers.

Review checks which modes belong to a case, because no build check can.

**Proposed rules kept from alarm management:**

- An agent may contain the damage and collect evidence, but closing an urgent alarm is the operator's job.
- After its check finds the failure over, the alarm remains open until the operator has looked.
- Quiet hours and away mode still [hold back texts and calls](../../engineering/architecture/alarms/delivery.md#quiet-hours-and-away-mode), as for every alarm.

**Proposed path.** An urgent alarm can't depend on an event getting through. The server's wiring hands each report to the evaluator in process too. Because the evaluator is a `faults.Reporter`, this doesn't add an import. It uses these reports for urgent rules, and for every rule while the database or Temporal is down, when it takes an `unresolved` report as a response that gave up. It holds open alarms in memory and sends them without either one.

### One alarm, and when it ends

**Proposed.** A rule has at most one open alarm. A further failure under it, of any covered mode and subject, joins that alarm, and its chain doesn't start a second agent. That way, a shared outage makes one alarm for each rule, and not one for each workload. On an urgent alarm, each new subject notifies the operator again.

`EndsWhen` says in words when the alarm is over, and the check of each failure's mode finds it. Once that check says `Absent` for a subject, or an `ended` report comes for it, the failure is over. The alarm ends with the last one. That includes a `-failed` failure, which has no clear and whose record doesn't change. For as long as the alarm is open, the evaluator runs these checks every minute (proposed), including checks without a schedule. With no check, only the operator can close it, and the rule's page says so.

The next failure after the end opens the alarm again. Within an hour it's the same record, with its history and what the last agent tried. Later, it's a new alarm.

### While the server can't raise one

**Proposed.** A server that's down can't report it. The [watchdog](../../engineering/architecture/fdir/watchdog.md) runs when the server can't, so it opens its own alarms, from modes and rules that the `watchdog` module declares in its `faults` and `alarms`. Without `responses`, its response is the restart that its page describes, and the same limit applies. When a failure exists under that page's thresholds, such as a second hang within the hour, the watchdog calls `alarms.New` itself. A hang that ends after one restart leaves only a record. Because the rule has the `AlarmPathBroken` mark, the operator and the agent hear at once. Open alarms live in `watchdog.json`, and the notifier sends them without the server. Each alarm's agent starts outside a workload. Once the server is back, it takes the failure and the alarm with their first times. The [observer](../../engineering/architecture/fdir/observer.md) does the same for a computer that's down, and tells only the operator.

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

// Status is what a check found for one subject.
type Status uint8

const (
	Unknown Status = iota // The check can't tell.
	Present
	Absent
)

type Result struct {
	Subject string
	Status  Status
}

type CheckSpec struct {
	Description   string
	Every         time.Duration // Above zero, the check is also a detector.
	Limit         time.Duration // The time for one run.
	Fails, Passes int           // Results in a row that start and end a condition.
}

type ActionSpec struct {
	Description string
}

type Check struct {
	name string
	spec CheckSpec
}

type Action struct {
	name string
	spec ActionSpec
}

// CheckFunc returns a result for every subject that it knows.
type CheckFunc func(context.Context) ([]Result, error)

type ActionFunc func(ctx context.Context, subject string) error

// Registry takes the code of each declared check and action.
type Registry interface {
	Check(*Check, CheckFunc)
	Action(*Action, ActionFunc)
}

func NewCheck(name string, spec CheckSpec) *Check
func NewAction(name string, spec ActionSpec) *Action

type ResponseStep interface {
	responseStep()
}

type RetryStep struct {
	Tries int
	Limit time.Duration
}

type CleanupStep struct {
	Action *Action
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
	MaxAgents int // For each mode, across its subjects. Zero means 1.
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
	Check                      *Check // Finds the failure and confirms that it's over.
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

// As on main, with a pointer for the mode.
func Wrap(mode *FailureMode, subject string, err error) error
func Of(err error) (*FailureMode, bool)
func Named(err error) (*FailureMode, string, error)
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
	Rule     *Rule
	Subjects []string // The first opened it. Others joined.
}

// UrgentCase is why a rule can't wait for the response.
type UrgentCase uint8

const (
	NotUrgent UrgentCase = iota
	CredentialLeaked
	ContainmentFailed
	DamageNow
	SecurityMatter
	AlarmPathBroken
	UnreviewedChange
	ResponderSuspect
)

type Exception struct {
	Mode *faults.FailureMode
	Why  string
}

type ResponderKind uint8

const (
	AgentResponder ResponderKind = iota + 1
	Operator
)

type Responder struct {
	Kind             ResponderKind
	Procedure        string // Optional override; defaults to RuleSpec.Procedure.
	SkipIfAgentTried bool   // Below High only: skip if the response already ran an agent.
}

type RuleSpec struct {
	System                           *shared.System
	Title, Description               string
	Priority                         Priority
	Urgent                           UrgentCase
	Modes                            []*faults.FailureMode
	Except                           []Exception
	Consequence, EndsWhen, Procedure string
	EscalationChain                  []Responder
}

func NewRule(name string, spec RuleSpec) *Rule
func New(rule *Rule, subject string) *Alarm
```

**Proposed handles.** Each declaration is a package variable that holds a pointer, and code compares pointers. This differs from main, where each failure mode is a function that returns a value, and callers compare values. Calling a constructor twice with one name would make two different handles. For that reason only declaration packages call one, and the build refuses a duplicate name. As with today's zero value, a nil pointer means no mode.

### Example

![A service can become unavailable because the image registry is unavailable. The rule covers the service mode and excepts the registry mode.](./service-outage.d2)

These files show an outage of the image registry and the loss of a service that can follow. Each description is Markdown beside its Go file and enters the spec with `go:embed`. The example procedure would land with the example rule.

```go
// internal/modules/shared/systems.go, alongside the Afakt declaration.
package shared

import _ "embed"

//go:embed registry.md
var registryDescription string

var Registry = NewSystem("registry", SystemSpec{
	Title: "Image registry", Description: registryDescription, Parent: Afakt,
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

//go:embed registry-unavailable.md
var registryDescription string

//go:embed service-unavailable.md
var serviceDescription string

var RegistryAnswers = faults.NewCheck("registry-answers", faults.CheckSpec{
	Description: "Asks the registry for a reply.",
	Every:       30 * time.Second, Limit: 10 * time.Second, Fails: 3, Passes: 2,
})

var NewWorkStarts = faults.NewCheck("new-work-starts", faults.CheckSpec{
	Description: "Gets the default image of a new workload, without starting one.",
	Every:       time.Minute, Limit: time.Minute, Fails: 3, Passes: 2,
})

var RegistryUnavailable = faults.NewFailureMode("registry-unavailable", faults.FailureModeSpec{
	System: shared.Registry, Title: "Image registry unavailable", Description: registryDescription,
	LocalEffect: "The registry answers no requests.",
	Cause:       "A registry outage, or no network path to the registry.",
	Remedy:      "Check the registry and the network.",
	Kind:        faults.Condition,
	Severity:    faults.Major,
	CDEFamily:   faults.OutsideCDE,
	Check:       RegistryAnswers,
	Response: faults.Response{
		Steps: []faults.ResponseStep{faults.RetryStep{Tries: 3, Limit: 2 * time.Minute}},
	},
})

var ServiceUnavailable = faults.NewFailureMode("service-unavailable", faults.FailureModeSpec{
	System: shared.Afakt, Title: "Service unavailable", Description: serviceDescription,
	LocalEffect: "The operator cannot start work that needs the service.",
	Cause:       "A dependency cannot serve requests.",
	Remedy:      "Check which dependency is unavailable.",
	Kind:        faults.Condition,
	Severity:    faults.Major,
	CausedBy:    []*faults.FailureMode{RegistryUnavailable},
	Check:       NewWorkStarts,
	Response: faults.Response{
		Steps: []faults.ResponseStep{
			faults.AgentStep{
				Procedure: "processes/fault-management/alarms/restore-a-service.md",
				Authority: faults.ActThenTell,
				Limit:     10 * time.Minute,
			},
		},
	},
})

func All() []*faults.FailureMode {
	return []*faults.FailureMode{RegistryUnavailable, ServiceUnavailable}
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
	Priority: alarms.Medium,
	Modes:    []*faults.FailureMode{commonfaults.ServiceUnavailable},
	Except: []alarms.Exception{{
		Mode: commonfaults.RegistryUnavailable,
		Why:  "A registry outage calls for action only once new work can't start.",
	}},
	Consequence: "Work that needs the service stays blocked.",
	EndsWhen:    "A new workload can get its image again.",
	Procedure:   "processes/fault-management/alarms/restore-a-service.md",
	EscalationChain: []alarms.Responder{
		{Kind: alarms.AgentResponder, SkipIfAgentTried: true},
		{Kind: alarms.Operator},
	},
})

func All() []*alarms.Rule { return []*alarms.Rule{ServiceUnavailable} }
```

Suppose the registry stops answering. A caller's `Retry` gives up, and afakt only records `registry-unavailable`, because no rule covers it. Next, the detector of `service-unavailable` finds that new work can't start, and reports `unresolved`. That report makes `responses` start a run, whose first step is the agent.

This agent can start during the outage. Apart from the image, nothing that a launch needs is down, from the database to the model provider. **Proposed:** pin the image of the responder by digest and keep a copy on the worker. A launch then doesn't need the registry, and without that copy the step fails. When the response gives up, the rule opens its alarm. Its chain skips the agent that already tried and goes to the operator. Once the check of new work says `Absent`, the alarm ends.

## Naming and reporting failures

**What changes on main.** `FailureMode` gets its spec and becomes a pointer handle. `Failure` takes the place of the private wrapped error, keeps its coded error, and so a command still prints the mode's name. `New` builds an occurrence. `Wrap` keeps its two rules. It returns nil for a nil error, and it returns an error that already has a mode unchanged. `Report.Fault` and `retry.Options.Fault` become `Mode`, and `Options.Again` lists handles. `Report` gains `Causes`, the mode and subject of each failure below this one. `Call`, `Retry`, their telemetry, the transport, and `ErrSilent` stay in `platform/retry`. Retry and error behavior don't change.

**How `Response` fits `Retry` and RFC 0002.** Main's `Retry` uses `failsafe-go` and retries only errors whose mode appears in the caller's `Options.Again`. A mode name alone never triggers a retry or changes a command's exit status, as [RFC 0002](../0002-errors/index.md#proposal) requires. Keep that rule. `RetryStep` records the mode's intended retry stage (its tries and total limit) for the definition and site page. The caller still opts in with `Again` because only the caller knows whether repeating its call is harmless. When `Retry` runs out of tries or hits its limit, its report moves from `handling` to `unresolved`, which [starts the rest of the response](#what-starts-a-response). Calling `faults.New` by itself changes neither retry behavior nor exit status.

**Reports that code makes by hand.** Main has module code that builds a `Report` and logs it itself. `github/afaktserver` does so when it can't set up the stream for external events, and `workloads/faults` does so for the worker's identity. Give the first one the program's reporter, wired in `cmd/`. Move the second out of the declarations folder, into the code that opens the identity. For each case, the site links the naming call and the possible origins separately. For the stream it follows the adapter's `SetUp` back to the errors that it returns.

**Proposed occurrence and report boundary.** `faults.New` builds an error without reading a clock or using a context. An upper failure can include a lower one in `Causes`, and `errors.As` finds a failure through the error chain. Give an ordinary propagated error its first proven name, closest to the cause. Add an upper occurrence only when afakt observes the upper failure too. Report those observations once even if the same error passes through other wrappers. Send the mode name and subject across a process boundary, and resolve the name to its handle in the catalog there. Wire a reporter once in each reporting program. Its `Report` with state `ended` clears a condition.

Follow [RFC 0002](../0002-errors/index.md#proposal). An unknown failure stays a plain error and gets one log entry where it ends. Skip reports for refusals and cancellations. If a refusal comes from a known failure, the wrapper that observed the failure reports it. Preserve the first error alongside any failed cleanup and preserve public error codes, retry policy, and exit status. Before a local workload has a record, show the error with its name and skip reporting.

| Situation | Proposed reporting procedure |
| --- | --- |
| Returned error | Name it at the first caller that can identify it, or pass an already named error through. `platform/retry` reports inside `Call` or `Retry`. API middleware reports only failures the API owns. An API handler can pass a failure through after another wrapper reports it. |
| Detector | Return the finding and subject to the runner. `platform/detect` reports a finding as `unresolved` and a clear as `ended`, by the check's counts. The watcher reports a dead program or a lost worker when it detects either condition. |
| Event subscriber | Return the failure to the subscriber wrapper. It reports after the handler returns, using the event identity to avoid reporting the same observation on redelivery. Pass the error back for the delivery retry policy. |
| Temporal activity or workflow | Return the failure from the activity and let Temporal retry it. Give a timeout its mode in the activity registration when the timeout identifies a known condition. The wrapper around the activity reports what it observes during retries. The workflow wrapper submits the final transition through a reporting activity keyed by the same observation, including timeouts or worker loss that a returned error can't show. Skip reporting when Temporal replays a workflow. |
| Guard, hook, or transaction | Return an error or finding to the wrapper that would report it. Call the reporter after the transaction has ended and only report outcomes that actually occurred. |

**Who may report?** The reporter stays in the faults root, because `platform/retry` needs it and M20 lets platform import only that root and `shared`. Recommend a list of the places that may call `Report`: `platform/retry`, `platform/detect`, the reporting wrappers, and program wiring. Use `ast-grep` to reject a direct call anywhere else, and in guards, hooks, workflow bodies, and transaction callbacks, including ones in an allowed package. Review callbacks where a helper starts the transaction. Ban the faults packages in every `internal/domain` with `depguard`. Domain returns domain errors and app gives them names. Keep platform and SDK restrictions in the layer tests.

## If nobody acts

**Open.** Who gets told about an unanswered alarm, after how long, and what may the server or an agent do during escalation? Each alarm rule defines an **escalation chain**, and passing an unanswered alarm to the next responder in that chain is **escalation**. The timing between steps, acknowledgement windows, and call-out behavior aren't decided yet. Recommend deciding them with the alarm response design. See [handover](../../engineering/architecture/alarms/index.md#handover-conditions), [delivery](../../engineering/architecture/alarms/delivery.md), and [recovery](../../engineering/architecture/fdir/recovery.md). Service level objectives are out of scope.
