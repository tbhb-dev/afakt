---
type: Standard
id: time
practice: software-development
title: Time standard
description: Store times in Coordinated Universal Time, measure durations with a monotonic clock, and show times in the operator's zone.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# Time standard

## Purpose

Use this standard to keep stored times comparable across hosts and to keep elapsed-time measurements correct when the wall clock changes. It states how code stores a time and measures a duration. It also states how an operator sees a time.

## Scope

This standard applies to every language in this repository. It covers times in files, logs, records, messages, and network payloads, and the clocks that code reads to measure elapsed time. Rule IDs use the prefix `time`.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `time-001` | `must` | Store and send each time in Coordinated Universal Time (UTC), and never store a local time. | Records from different hosts and zones sort and compare without conversion. | Pull request review |
| `time-002` | `must` | Write a stored timestamp as a string with a `Z` suffix, such as `2026-12-08T10:00:00Z`, or as integer seconds since the Unix epoch when a protocol requires a number. | Every reader parses one unambiguous form. | Pull request review |
| `time-003` | `must` | Create a stored timestamp through the one shared timestamp helper of the language, and don't format a clock reading in place. | One helper keeps the zone, precision, and format the same everywhere. | Pull request review |
| `time-004` | `must` | Measure a duration, timeout, or deadline with a monotonic clock, and never by subtracting wall-clock readings. | A wall clock that steps backward leaves elapsed times and timeouts correct. | Pull request review |
| `time-005` | `should` | Take the current time as a parameter or an injected clock in domain code, and read the system clock only at the edge of the program. | A test fixes the time without patching a global. | Pull request review |
| `time-006` | `must` | Convert a stored time to the operator's zone only when showing it to a person, and keep the UTC value in machine output. | Human output reads naturally, and machine output is the same on every host. | Pull request review |
| `time-007` | `must` | Show a time to a person in the operator's zone, or in the host zone when the operator sets none. Print the zone offset or name beside the time. | A reader can tell which instant a displayed time means. | Pull request review |
| `time-008` | `must` | Record an exception to this standard under Exceptions with its rule ID, scope, and reason. | A reader can trace each departure to one rule. | Pull request review |

**Retired IDs (never reused):** none.

## How it's checked

Reviewers compare each change that touches a clock, a stored time, or a displayed time with the rules on this page. When a reviewer finds a stored local time, a duration from wall-clock readings, or a clock reading formatted in place, the author fixes the finding. Otherwise the author adds an entry under Exceptions.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Configuration standard](../../../../../rules/engineering/configuration.yaml)
- [Repository instructions](../../../../../../../AGENTS.md)
