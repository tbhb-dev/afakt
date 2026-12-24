---
type: Standard
id: python-observability
practice: software-development
title: Python observability standard
description: Trace each Python command with allowlisted attributes and a bounded export that never changes the result.
status: active
owner: tools
updated: "2026-12-24"
---

# Python observability standard

## Purpose

Use this standard to make a Python command observable without letting telemetry change its output or exit code. Stable rule IDs (`python-observability-NNN`) let reviews and build briefs cite the same obligation as the wording evolves.

## Scope

This standard covers the traces and attributes of an afakt Python project. The [Python standard](index.md) sets the language version, typing, and lint rules that these rules build on.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `python-observability-001` | `must` | Start one span for each command run, and name it for the command. | A trace shows one run as one unit. | Pull request review |
| `python-observability-002` | `must` | Use the shared [attribute naming rules](../../../../../../rules/engineering/observability.yaml). | Consistent names let a query span components. | Pull request review |
| `python-observability-003` | `must` | Set only attributes from an allowlist, and never set a secret, a token, a file body, or an unbounded string. | A trace never leaks what a command handles. | Pull request review |
| `python-observability-004` | `must` | Bound each exported value by length and each export by size and time. | A slow or full collector can't stall the command. | Pull request review |
| `python-observability-005` | `must` | Keep an export failure from changing the output or the exit code of the command. | Telemetry is best effort. | Pull request review |
| `python-observability-006` | `must` | Load the telemetry code only when export is on. | A command that doesn't export doesn't pay for the import. | Pull request review |
| `python-observability-007` | `must` | Record an error on the span with its exit code and type, and not its message. | A message can include a secret. | Pull request review |
| `python-observability-008` | `must` | Test the attributes a command sets with an in-memory exporter. | A test confirms that the allowlist works. | Pull request review |
| `python-observability-009` | `should` | Take the settings for export from the user configuration, and not from an environment variable that the command reads on its own. | One place turns export on and off. | Pull request review |
| `python-observability-010` | `must` | Follow the [observability standard](../../../../../../rules/engineering/observability.yaml) for names, units, and resource attributes. | One standard sets the names for the Go and Python code. | Pull request review |

## How it's checked

Reviewers check each rule against the span a changed command sets.

## Exceptions

This standard has no exceptions.

## Related

- [Python standard](index.md)
- [Observability standard](../../../../../../rules/engineering/observability.yaml)
- [Go observability standard](../../../../../../rules/engineering/go/observability.yaml)
