---
type: Guide
title: How to check telemetry
description: Which automatic check each observability rule gets later, and what only a reviewer can see.
x-afakt-id: 01mamhr50zfmxrtd6e8sgnry9t
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:31:59Z"
  x-afakt-contributors:
    - role: generated
      harness: codex:0.177.4
      model: openai:gpt-6.3-astra
      effort: low
      surface: exec
      session: sha-256-64:1d3ff632d7f571b2
      at: "2026-12-17T16:16:03Z"
---

# How to check telemetry

The [observability rules](../../../../../rules/engineering/observability.yaml) say what to look at in a change today. The [examples](../architecture/observability/examples.md) show a bad and a good way for each kind of code.

## Planned checks

Each rule also gets an automatic check (proposed), together with the shared code that it needs:

| Rule | Automatic check | What only a reviewer sees |
| --- | --- | --- |
| 001 to 004, 006 | The shared setup does it all. A lint rule refuses another exporter or logger. | |
| 005 | A test runs each process with a collector that's away, and with one that never answers. | |
| 007 | The build makes the attribute names from one list. A lint rule refuses others. | If a standard name exists |
| 008, 009 | Labels are types that list their values, so anything else doesn't compile. | If the list is short enough |
| 010 | Secrets have a type that prints as a mask. A test sends a known secret through each path, and looks for it in the output. | A secret in ordinary text |
| 011 | A lint rule refuses code that logs an error and returns it. | An error that's logged in two places |
| 012 | A lint rule refuses the error level unless it has a fault or a code. | If the level fits |
| 013 | The wrappers do it, and have tests. | |
| 014 | `depguard` refuses the OpenTelemetry packages elsewhere. | If the reason is good |
| 015 | A test follows one trace from a command to a workload, and checks that a model request doesn't have afakt's trace ID. | |
| 016 | The interface for reports has no way into the collector. | A new kind of record |
| 017 | The collector accepts only data with an owner, so the wrong way doesn't compile. | |
| 018 | A lint rule refuses flags of plain text, and a test gives each type a known secret and looks for it in the output. | If the type fits |

When a check exists, its rule cites it under `verification`. Old code goes on a list that can only get shorter.
