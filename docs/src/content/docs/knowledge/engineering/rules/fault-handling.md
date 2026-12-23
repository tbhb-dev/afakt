---
type: Standard
id: fault-handling
practice: software-development
title: Fault handling standard
description: How a subsystem of afakt handles a fault inside itself, when it gives up, and what it reports.
status: draft
owner: tools
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T19:26:44Z"
---

# Fault handling standard

## Purpose

Use this standard to make every subsystem handle its own faults in the same way: try within limits, leave things in a known state, and report. Then the [fault manager](../architecture/fdir/index.md) can respond to what affects several of them.

## Scope

This standard applies to every subsystem of afakt that runs in the server, in a worker, or in a workload supervisor, and to `afakt` with `--local`. A [fault](../faults/index.md) is a known failure condition. Wrong input from a caller isn't one, and neither is a refusal that works as designed.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `fault-handling-001` | `must` | Give each fault that the code handles a fault page, and use its name from the [fault catalog](../architecture/fdir/responses.md#the-fault-catalog) in the code. | Reports, tests, and people mean the same fault. | Pull request review |
| `fault-handling-002` | `must` | Report every fault through the [`Reporter` interface](../architecture/fdir/reports.md), including one that the subsystem fixed. | A fault that keeps coming back shows, and the fault manager sees what several have in common. | Pull request review |
| `fault-handling-003` | `must` | Limit every automatic retry by a number of tries and by a total time. | A subsystem can't hide a fault by trying forever. | Pull request review |
| `fault-handling-004` | `must` | Wait longer after each failed try, with a random part. | Many callers don't all come back at once and add to an overload. | Pull request review |
| `fault-handling-005` | `must` | Retry an operation at one level only. | Retries inside retries multiply. | Pull request review |
| `fault-handling-006` | `must` | Retry only an operation that has the same result when it runs twice. | A second try can't do harm after a first one that worked without an answer. | Pull request review |
| `fault-handling-007` | `must` | Report `unresolved` at the limit, and refuse further work that needs what's broken, with an error that names the fault. | Callers get an answer at once and don't wait for something that can't work. | Pull request review |
| `fault-handling-008` | `must` | After giving up, keep checking at a slow, fixed interval whether the condition is gone. | The subsystem recovers without a restart. | Pull request review |
| `fault-handling-009` | `must` | Report `ended` only after a check that the condition is gone. | An action that ran isn't proof that it helped. | Pull request review |
| `fault-handling-010` | `must` | Respond only inside the subsystem, and leave the rest to the fault manager. | Two subsystems can't work against each other. | Pull request review |
| `fault-handling-011` | `must` | Never delete files that may hold someone's work as an automatic response to a fault. | Recovery can't cause the worst outcome itself. | Pull request review |
| `fault-handling-012` | `must` | End running work as an automatic response only if the fault page gives the reason. | Someone has compared the harm of ending it with the harm of going on. | Pull request review |
| `fault-handling-013` | `must` | Ask the fault manager before starting new work, if the server is there. | A restriction takes effect everywhere. | Pull request review |
| `fault-handling-014` | `must` | Add a test that causes the fault, and checks the report and the state after the limit. | Handling that nobody has run doesn't count. | Pull request review |
| `fault-handling-015` | `must` | Check for a fault that no code path runs into with a [detector](../architecture/fdir/detectors.md), and change nothing in its check. | All detectors count, wait, and report in the same way. | Pull request review |
| `fault-handling-016` | `must` | Treat missing or old data as unknown, and never as healthy. | A broken check can't hide a fault. | Pull request review |
| `fault-handling-017` | `must` | Give each process that runs work a detector one level above it that notices when it goes silent. | A dead process can't report itself. | Pull request review |
| `fault-handling-018` | `must` | Give each Temporal activity a number of tries, a total time, and the fault that a timeout stands for. | Temporal tries forever by default, and a timeout doesn't say what's wrong. | Pull request review |

**Retired IDs (never reused):** none.

## How it's checked

A reviewer compares each change that handles a failure with this page, and cites the rule in a finding. The review looks at the fault page, the limits, the report, and the test.

Once the `Reporter` interface exists, three rules get automatic checks. For rule 001, the names are constants made from the fault catalog, so another name doesn't compile. For rule 002, a test fails if the catalog names code that never reports the fault. For rule 014, a test fails if a fault that's reported has no test in the catalog.

## Exceptions

This standard has no exceptions.

## Related

- [Fault detection, isolation, and recovery](../architecture/fdir/index.md)
- [Fault management process](../../processes/fault-management/index.md)
- [Errors and exit codes standard](errors-and-exit-codes.md)
- [Go service standard](go/service.md)
- [Observability standard](observability.md)
