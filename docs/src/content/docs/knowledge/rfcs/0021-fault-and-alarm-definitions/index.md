---
type: RFC
title: Fault and alarm definitions
description: How each module defines its faults and alarms in Go, how code reports a fault, and how the docs show where it began.
x-afakt-id: 01mb3kh5v3e91b1f0ty5gn8f7r
x-afakt-label: RFC-0021
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T13:51:44Z"
tags: [go, faults, alarms]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault and alarm definitions

A disk can fill up and cost someone their work. That's a **fault**. If afakt can't make room and someone has to act today, there's an **alarm**. Severity describes the worst loss. Priority says how soon to act. Follow the alarm's link to [what to do](../../processes/fault-management/alarms/free-disk-space.md).

**Settled.** Each module defines its faults and alarms in Go. The site builds both kinds of pages from Go. Procedures stay pages. This reverses [RFC 0018 on declarations](../0018-module-layout/wiring.md#declarations). See [what moves and what goes](changes.md) for the fields and the order of the work.

The decision covers the module roots, constructors, Markdown support, system, severity type, and priorities. Names last forever. This draft proposes how to wire the packages and check the definitions.

## The packages

- `internal/modules/faults` defines the fault types, `New`, `Wrap`, and [reporting](../../engineering/architecture/fdir/reports.md). Its fault manager publishes a change of a fault's state through `faults/events`.
- `internal/modules/alarms` defines the alarm types and `New`. Its `internal/subscribers/faults.go` hears the event and checks which alarms apply. Each time an alarm opens, it starts an occurrence of the same definition. `alarms` imports `faults`. The reverse import would make a cycle.
- Each module exports its values and `All` in its own `faults/faults.go` and `alarms/alarms.go`. The program in `cmd/` passes the lists in at startup. That keeps both managers independent of their callers.

**Where does a shared fault go?** Prefer the module that can tell what went wrong. Other modules import that public declaration. Put a condition common to unrelated callers, such as a full disk, in `faults/faults`. Keep [watchdog](../../engineering/architecture/fdir/watchdog.md) separate so it can still run when the server stops.

## The Go values

These are the public signatures. Each `New` returns a value with a private name and spec. Copy the alarm's slice on the way in and out so a caller can't change the catalog.

`internal/modules/faults` has these types. The numbers increase with harm. Zero is invalid. [Severity](../../processes/fault-management/fault-pages.md#scores) ranges from a delay through blocked work and repairs to lost work or exposed data. The [proposal for criticality](#proposed-criticality) needs `Per`.

```go
type Severity uint8

const (
	Negligible Severity = iota + 1
	Major
	Critical
	Catastrophic
)

type Per string

type Spec struct {
	System                shared.System
	Title, Description    string
	Effect, Cause, Remedy string
	Severity              Severity
	Per                   Per
}

type Fault struct {
	name string
	spec Spec
}

func New(name string, spec Spec) Fault
```

`internal/modules/alarms` has these. Priority belongs to the alarm. Its severity on the site is the highest among the faults it covers.

```go
type Priority uint8

const (
	High   Priority = iota + 1 // Act now.
	Medium                     // Today.
	Low                        // This week.
)

type Spec struct {
	System                           shared.System
	Title, Description               string
	Priority                         Priority
	Faults                           []faults.Fault
	Consequence, EndsWhen, Procedure string
}

type Alarm struct {
	name string
	spec Spec
}

func New(name string, spec Spec) Alarm
```

### A disk with too little room

Choose one system. Use the one where the condition starts, even when another part of afakt handles it. Each file stem in `docs/src/systems/` has a matching string constant of type `shared.System`. Here the disk serves [afakt](../../../../../systems/afakt.yaml), and the [server](../../../../../systems/server.yaml) notices that a worker has stopped taking workloads.

In `internal/modules/faults/faults/faults.go`, put the explanation in `mac-disk-full.md` beside the code. Explain that a workload's disks grow as it writes files, so it can run out of room even if the check passed at startup. Vale checks these files. A Markdown file can contain backticks that would end a raw Go string.

```go
package faults

import (
	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/shared"
)

const PerDiskDay faults.Per = "disk-day"

//go:embed mac-disk-full.md
var diskFull string

var MacDiskFull = faults.New("mac-disk-full", faults.Spec{
	System:      shared.Afakt,
	Title:       "The Mac runs out of disk space",
	Description: diskFull,
	Effect:      "Writes fail and a workload can lose files.",
	Cause:       "Workload disks and saved images fill the disk.",
	Remedy:      "Free space outside afakt first. Save work before deleting a workload.",
	Severity:    faults.Catastrophic,
	Per:         PerDiskDay,
})

func All() []faults.Fault { return []faults.Fault{MacDiskFull} }
```

In `internal/modules/workloads/alarms/alarms.go`, `disk-full.md` explains why waiting for the next write to fail would be too late.

```go
package alarms

import (
	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/alarms"
	"go.tbhb.dev/afakt/internal/modules/faults"
	commonfaults "go.tbhb.dev/afakt/internal/modules/faults/faults"
	"go.tbhb.dev/afakt/internal/modules/shared"
)

//go:embed disk-full.md
var lowSpace string

var DiskFull = alarms.New("disk-full", alarms.Spec{
	System:      shared.Server,
	Title:       "A worker has too little disk space",
	Description: lowSpace,
	Priority:    alarms.Medium,
	Faults:      []faults.Fault{commonfaults.MacDiskFull},
	Consequence: "New workloads wait and running ones can lose files.",
	EndsWhen:    "The worker has room to start a workload again.",
	Procedure:   "processes/fault-management/alarms/free-disk-space.md",
})

func All() []alarms.Alarm { return []alarms.Alarm{DiskFull} }
```

**Which imports change?** This proposal changes two rules in [RFC 0018's module table](../0018-module-layout/modules.md#imports). Let a module's `alarms` import its sibling `faults` for the values it covers. Let a declaration export its `Per` constants too. Keep M10 and apply [M14 through M20](../0018-module-layout/rules.md#imports) with that change to M15. If a reference would form a cycle, put the alarm on the side that already imports the other. A fault in the fault manager itself can have its alarm in the alarms module.

## Raising a fault

On main, `internal/adapter/outbound/nats/streams.go` has `StreamErrors.Report`. The server calls it in `internal/bootstrap/server/server.go`. Moving that method into `internal/platform/` would break M20. Only `shared` can come from a module there.

**Who gives the failure its name?** Use the first caller that knows enough. The platform bus keeps `EnsureStreams`, including its separate plain errors for events and content. It removes private text at the boundary. The server can still start if a stream fails. Here's the events case at startup, with the fault values from `faults/faults`.

```go
failed := bus.EnsureStreams(ctx, limit)
if err := failed.Events; err != nil {
	reporter.Report(ctx, faults.Report{
		Fault: commonfaults.EventStreamUnavailable, Subject: "AFAKT_EXTERNAL_EVENTS",
		State: faults.Unresolved, Since: time.Now(), Tries: 1,
		LastError: err.Error(), Source: "start the server",
	})
}
```

The other field gets `ContentStoreUnavailable`. Where an error goes back to a caller, use `return faults.Wrap(commonfaults.MacDiskFull, "", err)` only on proof of that condition. A check that can't read free space leaves the cause unknown. `Wrap` preserves an earlier name. One source reports the finding and each change, including recovery. Inside `Call` or `Retry`, that helper does it alone.

[RFC 0002](../0002-errors/index.md#proposal) stands. Other callers pass the error on. A name changes neither retries nor exit status. Before a local workload has a record, show the fault without a report. Leave an unknown failure as a plain error and log it once where it ends. When investigation turns up a new condition, define it in Go.

## Source links on the site

**How can the site find both ends?** Use `afakt-dev gen-faults` in `afaktdev`. Bazel gives it Go sources and tests for macOS and Linux, embedded files, systems, and procedures. It reads typed syntax for each target, then joins the results by name and source location. It never runs a package to discover its values.

- Read literal `New` calls and embedded text. Take the owner from the folder. Resolve references by Go object, so aliases work. Follow the guarded `failed.Events` back to `EnsureStreams` and its assignments to `Events`. Link the possible origins separately from the report. Only a trace can show which branch ran.
- Find calls to `Wrap`, reports, alarm raises, and test assertions on those values. For a loop over alarms, link the common raise and the matching definition. Show any gaps. Show file, function, and line at the built revision.
- Write sorted JSON with the specs, names, owners, source locations, tests, and links. Add the output of a `//docs` action to `SITE` in `docs/BUILD.bazel`. Astro reads it for `//docs:dist`, the indexes, and system pages. The JSON stays in Bazel's output tree.

Both pages show those details and render the Markdown. The fault adds its effect, cause, remedy and links back to alarms found by reversing `Faults`. The alarm shows urgency, worst harm, covered faults, consequence, end condition, and a link to the procedure. Resolve `Procedure` under `docs/src/content/docs/knowledge/` and check the page type. Alarms can share a procedure.

## Proposed criticality

**Which faults need a fix first?** Rank them in a running afakt by severity times observed probability level, highest first. Keep criticality off the site and out of the release check.

Count a try once, including its retries. For example, define `const PerModelRequest faults.Per = "model-request"` beside the fault and call `counter.Begin(modelfaults.PerModelRequest)` before the retry loop. Count a disk once per monitored day. For each fault divide tries with at least one occurrence by all completed tries for the same system and unit since counting began. Ignore repeated reports of one occurrence.

| Fraction of tries | Level | Score |
| --- | --- | --- |
| Above 1 in 10 | Probable | 4 |
| Above 1 in 1,000 through 1 in 10 | Occasional | 3 |
| Above 1 in 100,000 through 1 in 1,000 | Remote | 2 |
| At most 1 in 100,000 | `Extremely remote` | 1 |

**How much evidence suffices?** Use exact binomial bounds, each at 95% one-sided confidence. Show unknown until both bounds lie in one band. With independent tries at a steady rate of 1 in 1,000, the chance of seeing none is `0.999^n`. It first falls below 5% at `ceil(log(0.05) / log(0.999)) = 2,995`. That rules out the higher rates but still leaves two bands. Days in the same outage aren't independent. Keep the score unknown where that assumption fails.

## If nobody acts

**Open for the next discussion.** Who hears about an unanswered alarm, how long can it wait and what may the server or an agent do alone? Revisit [handover](../../engineering/architecture/alarms/index.md#handover-conditions), [delivery](../../engineering/architecture/alarms/delivery.md), and [recovery](../../engineering/architecture/fdir/recovery.md) together. Priority alone doesn't give anyone permission to act.
