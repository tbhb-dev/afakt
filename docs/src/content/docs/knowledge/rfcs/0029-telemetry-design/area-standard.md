---
type: RFC Page
title: Standard observability page and CUE schema
description: The required sections for architecture/<area>/observability.md, the CUE schema for pages and YAML signal records under docs/src/telemetry/, and the rollout order of the first areas.
x-afakt-id: 01mb7zaq6jeegrhhbwvmp6hjv6
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, docs]
sidebar: {label: Area standard and schema, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Standard observability page and CUE schema

Shared rules, resource attributes, and cross-area correlation identifiers remain in [`architecture/observability/`](../../engineering/architecture/observability/index.md). Each product area on the critical path adds its own `observability.md` page under `docs/src/content/docs/knowledge/engineering/architecture/<area>/observability.md`, backed by structured YAML signal records under `docs/src/telemetry/<area>/`.

This RFC adds neither the area pages nor `docs/cue/observability.cue`. Follow-up changes add them after approval.

## Required sections of an area's `observability.md`

Every area `observability.md` page has `type: Area Observability` and **seven required level-2 sections in this exact order**:

| Order | Heading | Contents |
| --- | --- | --- |
| 1 | `Questions` | Which of Q1 to Q6 this area answers, and the specific operator or alarm questions in this area |
| 2 | `Traces` | Table of every span owned by this area with its span name, emitting program, parent or Span Link, propagation mechanism, OTel convention or custom reason, and typical duration |
| 3 | `Log events` | Table of every structured log event with its fixed event name, level, fixed message string, emitting program, questions answered, and required attributes |
| 4 | `Metrics` | Table of every metric with its name, instrument and unit, bucket profile (for histograms), questions answered, labels with closed value counts, Cartesian max series, and alarms or service level objectives (SLOs) that read it |
| 5 | `Attributes` | Only attributes owned by this area's `telemetry/` package that the shared registry in `architecture/observability/` doesn't already define, with OTel semantic convention status, or why none fits |
| 6 | `Never recorded` | Area-specific sensitive values, bodies, or open sets that must never enter telemetry (linking to the shared list), and any untrusted inputs handled here |
| 7 | `Not built yet` | Which listed spans, log events, metrics, and checks aren't on `main` yet, and which items (such as Agent Client Protocol (ACP) spans or agy's telemetry) wait for later work or a proposal of their own |

If an area doesn't introduce custom attributes of its own, keep the `Attributes` section and say so explicitly rather than dropping the heading.

## Why both a page outline and YAML signal records

A CUE outline schema (like `docs/cue/fault.cue`) enforces that every `observability.md` page has the right frontmatter and all seven sections in order. Markdown tables alone can't enforce valid Unified Code for Units of Measure (UCUM) units, closed label value lists, series budget limits, or exact parity against Go code.

**Each area's declared signals are YAML records** under `docs/src/telemetry/<area>/` (beside `docs/src/alarms/`, `docs/src/events/`, and `docs/src/attributes/`):

- In `internal/adapter/outbound/kbcue/check.go` (on `main`), the knowledge base checker selects a YAML record's schema from `records[folder]`, where `folder` is the **first path segment after `docs/src/`**. For `docs/src/telemetry/<area>/*.yaml`, that key is `telemetry`, so the planned `docs/cue/observability.cue` registers one disjunction `records: telemetry: #TelemetrySpan | #TelemetryMetric | #TelemetryLogEvent | #TelemetryAttribute` discriminated by each record's `type` field.
- The planned `docs/cue/observability.cue` also checks Markdown page outlines under `pages: "Area Observability"`.
- A planned Go test (`//docs:telemetry_test`) compares every module's `All()` declarations in `internal/modules/<area>/telemetry` against the YAML records to catch unlisted names and drift in CI.
- [Harness telemetry](semantic-conventions.md#harness-telemetry) has no YAML records and stays out of that test, because a harness chooses its names and no afakt Go code declares them. In a harness's log records and spans, [a name that nothing lists passes](design-rules.md#what-passes-from-a-harness). What the intake removes, and which metrics it takes, have a proposal of their own.

## CUE schema (`docs/cue/observability.cue`)

This schema follows the patterns of `docs/cue/fault.cue`, `docs/cue/alarm.cue`, `docs/cue/event.cue`, and `docs/cue/common.cue`:

```cue
// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Area observability pages and structured YAML records for spans, metrics,
// log events, and custom attributes declared by module telemetry/ packages.
// //docs:telemetry_test checks table parity and Go telemetry/ declarations.
package docs

import (
	"list"
	"strings"
)

#TelemetryQuestion: "Q1" | "Q2" | "Q3" | "Q4" | "Q5" | "Q6"
#TelemetryLevel:    "error" | "warn" | "info" | "debug"

#TelemetryProgram:
	"afakt" |
	"af" |
	"afakt-server" |
	"afakt-worker" |
	"afakt-workload" |
	"afakt-workload-proxy" |
	"afakt-watchdog" |
	"afakt-web"

#TelemetryStatus: "planned" | "built"

#SemconvRef: {
	// "otel" for pinned semconv/v1.45.0, "genai" for semantic-conventions-genai v0.1.0, "afakt" for custom.
	source:     "otel" | "genai" | "afakt"
	stability?: "stable" | "release_candidate" | "development"
	// Required when source == "afakt": explains why no OTel convention fits.
	reason?: #OneLine
	if source == "afakt" {
		"reason"!: _
	}
	if source != "afakt" {
		"stability"!: _
	}
}

#AreaObservability: {
	#Common...
	type:                                    "Area Observability"
	"x-afakt-observability-status"~(status)!: #Approval
	"x-afakt-area"!:                         #Slug
	"x-afakt-paths"?:                        #Paths
	"x-afakt-relations"?:                    #Relations & {#type: "Area Observability", #retired: status == "retired"}
}

pages: "Area Observability": {
	frontmatter: #AreaObservability
	outline: {
		preamble: []
		sections: [
			"Questions",
			"Traces",
			"Log events",
			"Metrics",
			"Attributes",
			"Never recorded",
			"Not built yet",
		]
	}
	if frontmatter.title != _|_ {
		outline: {
			headings: [{level: 1, title: frontmatter.title, ...}, ...{level: >=2}]
			sections: [for h in outline.headings if h.level == 2 {h.title}]
		}
	}
}

// A dotted custom span declared by one area's telemetry/ package.
#TelemetrySpan: {
	#Record...
	type:           "Telemetry Span"
	name:           =~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"
	area:           #Slug
	status:         #TelemetryStatus
	questions:      [#TelemetryQuestion, ...#TelemetryQuestion] & list.UniqueItems()
	emitters:       [#TelemetryProgram, ...#TelemetryProgram] & list.UniqueItems()
	kind:           "server" | "client" | "internal" | "producer" | "consumer"
	propagation:    #OneLine
	link_to_anchor: bool | *false
	semconv:        #SemconvRef
	attributes?:    [...=~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"] & list.UniqueItems()
}

// A metric label with its closed value set and cardinality bound.
#MetricLabel: {
	name:       =~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"
	max_values: int & >=1 & <=64
	// Closed values for enum labels; capped sets set capped: true and explain the cap.
	values?: [...string] & list.UniqueItems()
	capped?: bool
	if capped == _|_ {
		"values"!:  [_, ...]
		max_values: len(values)
	}
}

// A metric declared by one area.
#TelemetryMetric: {
	#Record...
	type:       "Telemetry Metric"
	name:       =~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"
	area:       #Slug
	status:     #TelemetryStatus
	questions:  [#TelemetryQuestion, ...#TelemetryQuestion] & list.UniqueItems()
	emitters:   [#TelemetryProgram, ...#TelemetryProgram] & list.UniqueItems()
	instrument: "counter" | "up_down_counter" | "histogram" | "observable_gauge"
	unit:       #OneLine
	buckets?:   "short" | "medium" | "long"
	if instrument == "histogram" {
		"buckets"!: _
	}
	if instrument != "histogram" {
		buckets?: error("only histograms set bucket profiles")
	}
	labels:            [...#MetricLabel]
	max_series:        int & >=1 & <=10000
	series_exception?: #OneLine
	if max_series > 500 {
		"series_exception"!: _
	}
	semconv:  #SemconvRef
	read_by?: [...#OneLine] & list.UniqueItems()
}

// A structured log event declared by one area.
#TelemetryLogEvent: {
	#Record...
	type:        "Telemetry Log Event"
	name:        =~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"
	area:        #Slug
	status:      #TelemetryStatus
	questions:   [#TelemetryQuestion, ...#TelemetryQuestion] & list.UniqueItems()
	emitters:    [#TelemetryProgram, ...#TelemetryProgram] & list.UniqueItems()
	levels:      [#TelemetryLevel, ...#TelemetryLevel] & list.UniqueItems()
	level_note?: #OneLine
	if len(levels) > 1 {
		"level_note"!: _
	}
	message:    #OneLine & strings.MaxRunes(120)
	attributes: [...=~"^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$"] & list.UniqueItems()
}

// A custom attribute introduced under afakt.* (2 or more segments, e.g. afakt.harness).
#TelemetryAttribute: {
	#Record...
	type:           "Telemetry Attribute"
	name:           =~"^afakt(\\.[a-z][a-z0-9_]*)+$"
	area:           #Slug
	value_type:     "string" | "int" | "float" | "bool"
	allowed_on:     [...("span" | "log" | "metric")] & [_, ...] & list.UniqueItems()
	closed_values?: [_, ...] & [...string] & list.UniqueItems()
	capped_max?:    int & >=1 & <=64
	why_no_semconv: #OneLine
	// Enforces observability-008 and observability-009: metric labels must be closed or explicitly capped.
	if list.Contains(allowed_on, "metric") && closed_values == _|_ {
		"capped_max"!: _
	}
}

// kbcue selects records[folder] using the first segment after docs/src/, which is "telemetry".
records: telemetry: #TelemetrySpan | #TelemetryMetric | #TelemetryLogEvent | #TelemetryAttribute
```

When `docs/cue/observability.cue` merges, follow-up changes also add `"Area Observability"` to `rules/docs/schemas/frontmatter.schema.json` and to the allowed source types for `describes` and `derived-from` in `docs/cue/relations.cue`.

## First areas

These six areas receive `observability.md` first, ordered along the critical path before non-build agent runs move to production:

| Priority | Area | Existing `architecture/` folder? | Scope |
| --- | --- | --- | --- |
| 1 | `agents` | Yes (`architecture/agents/`) | Launch admission, workflow and activity spans, result collection, queue age, launch outcomes. Written out in [Example: agents](agents-example.md) |
| 2 | `workloads` | Yes (`architecture/workloads/`) | Scheduler placement, worker claim and adoption, image ensure, disks, supervisor, the proxy's telemetry, `api/guest/v1` HTTP calls, OS hypervisor drivers, and host and guest disk and memory gauges |
| 3 | `workspaces` | Yes (`architecture/workspaces/`) | `workspaces.hydrate` (`POST /v1/workspace/hydrate`), `workspaces.extract` (`POST /v1/workspace/diff` or archive), `workspaces.park`, and later `workspaces.image.build` and `workspace.export` |
| 4 | `models` | New (`architecture/models/`) | Model door (`afakt-workload-proxy`), LLM gateway (`afakt-server`), upstream provider calls, token refresh, `gen_ai.client.inference.usage.*` counters, `gen_ai.client.inference.time_to_first_chunk`, capacity gauges |
| 5 | `identity` | New (`architecture/identity/`) | Worker join tokens, X.509-SVID and JSON Web Token (JWT) SVID issuance, renewal, verification, and certificate TTLs |
| 6 | `secrets` | Yes (`architecture/secrets/`) | Secret store resolution, native command-line tool sign-in capture, rotation, keychain health, and provider checks |

**Why `workspaces` gets its own page:** [the workspace volume](../../engineering/architecture/workspaces/volume.md) and [workspace contents](../../engineering/architecture/workspaces/contents.md) (along with `api/guest/v1`) define slow operations owned by workspaces (`POST /v1/workspace/hydrate`, `POST /v1/workspace/diff`, `workspace.park`, and workspace image builds) with outcomes of their own (`repository-refused`, `ref-not-found`, `branch-not-found`, `commit-not-found`, `workspace-full`). Giving `workspaces` its own `observability.md` keeps those signals distinct from VM boot and container lifecycle in `workloads`.

Other areas (`projects`, `forge`, `github`, `audit`, `alarms`, `web-ui`, `mcp-gateway`) adopt the same standard when authors instrument their modules.
