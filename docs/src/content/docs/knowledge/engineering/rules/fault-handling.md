---
type: Standard
id: fault-handling
practice: software-development
title: Fault handling standard
description: How a subsystem of afakt handles a fault inside itself, when it gives up, and what it reports.
status: draft
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-24T07:53:37Z"
---

# Fault handling standard

## Purpose

Use this standard to make every subsystem handle its own faults in the same way. It has to try within limits and leave everything in a known state. It also has to report. With that done, the [fault manager](../architecture/fdir/index.md) can respond to what affects more than one of them.

## Scope

Every subsystem of afakt that runs in the server, in a worker, or in a workload supervisor has to follow this standard. `afakt` with `--local` has to follow it too. A [fault](/knowledge/engineering/faults/) is a known failure condition. Wrong input from a caller isn't one, and neither is a refusal that works as designed.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `fault-handling-001` | `must` | Give each fault that the code handles a fault page, and use its name from the [fault catalog](../architecture/fdir/responses.md#the-fault-catalog) in the code. | Reports, tests, and people mean the same fault. | Pull request review |
| `fault-handling-002` | `must` | Report every fault through the [`Reporter` interface](../architecture/fdir/reports.md), including one that the subsystem fixed. | A fault that keeps coming back shows, and the fault manager sees what more than one of them have in common. | Pull request review |
| `fault-handling-003` | `must` | Limit the tries and the total time of every automatic retry. | A subsystem can't hide a fault by trying forever. | Pull request review |
| `fault-handling-004` | `must` | Wait longer after each failed try, with a random part. | Large numbers of callers don't all come back at once and add to an overload. | Pull request review |
| `fault-handling-005` | `must` | Retry an operation at one level only. | Retries inside retries multiply. | Pull request review |
| `fault-handling-006` | `must` | Retry only an operation that has the same result when it runs twice. | A second try can't do harm after a first one that worked without an answer. | Pull request review |
| `fault-handling-007` | `must` | Report `unresolved` at the limit, and refuse further work that needs what's broken, with an error that has the name of the fault. | Callers get an answer at once and don't wait for something that can't work. | Pull request review |
| `fault-handling-008` | `must` | After giving up, keep checking at a slow, fixed interval whether the condition has ended. For a cleanup that has to finish, each check is one try, with a time limit. | The subsystem recovers without a restart. | Pull request review |
| `fault-handling-009` | `must` | Report `ended` only after a check that the condition has ended. | An action that ran isn't proof that it helped. | Pull request review |
| `fault-handling-010` | `must` | Respond only inside the subsystem, and leave the rest to the fault manager. | This way, two subsystems can't work against each other. | Pull request review |
| `fault-handling-011` | `must` | Never delete files that may hold someone's work as an automatic response to a fault. | Recovery can't cause the worst outcome itself. | Pull request review |
| `fault-handling-012` | `must` | End running work as an automatic response only if the fault page gives the reason. | Someone has compared the harm of ending it with the harm of going on. | Pull request review |
| `fault-handling-013` | `must` | Ask the fault manager before starting new work, if the server is there. | A restriction takes effect everywhere. | Pull request review |
| `fault-handling-014` | `must` | Add a test that causes the fault, and checks the report and the state after the limit. | Handling that nobody has run doesn't count. | Pull request review |
| `fault-handling-015` | `must` | If code paths don't run into a fault, check for it with a [detector](../architecture/fdir/detectors.md), and change nothing in its check. | All detectors count, wait, and report in the same way. | Pull request review |
| `fault-handling-016` | `must` | Treat missing or old data as unknown, and never as healthy. | A broken check can't hide a fault. | Pull request review |
| `fault-handling-017` | `must` | Give each process that runs work a detector one level above it that notices when it stops responding. | A dead process can't send its own report. | Pull request review |
| `fault-handling-018` | `must` | Give each Temporal activity a limit on tries, a total time, and the fault that a timeout stands for. | Temporal tries forever by default, and a timeout doesn't say what's wrong. | Pull request review |
| `fault-handling-019` | `must` | Give every call that leaves the process a deadline, and pass the caller's deadline on. | A call without an answer doesn't hold up the caller forever. | Pull request review and `golangci_lint_test` (`forbidigo`) |
| `fault-handling-020` | `must` | For a download or a stream, limit the silence, and make the deadline a wide upper limit. | A slow transfer that still moves goes on, and a dead one ends. | Pull request review |
| `fault-handling-021` | `must` | Limit the number of calls to one dependency that run and wait at once. | A slow dependency can't use up the whole process. | Pull request review |
| `fault-handling-022` | `must` | Add a [fallback](../architecture/fdir/resilience.md#fallbacks) only if a decision record allows it. | A second way that seldom runs hides the fault, and may not work. | Pull request review |
| `fault-handling-023` | `must` | Give each fault a [recovery action](../architecture/fdir/recovery.md), or a reason on its page why afakt can't fix it by itself. | People get an alarm only for what afakt can't fix. | Pull request review |
| `fault-handling-024` | `must` | Give each wait a limit, and a short fixed text that says what it waits for. | When [nothing moves](../architecture/fdir/detectors.md#when-nothing-moves), people can see where each part is stuck. | Pull request review |

**Retired IDs (never reused):** none.

## How it's checked

Today, a reviewer compares each change that handles a failure with this page, and cites the rule in a finding. The [examples](../architecture/fdir/examples.md) show a bad and a good way for each place.

Each rule also gets an automatic check (proposed), together with the code that it needs. Pick the best one, which is the first of these that works:

1. The wrong way doesn't compile.
2. The [shared code](../architecture/fdir/reports.md#the-faults-package) does it. A lint rule refuses the ways around it.
3. A shared test runs against every detector, handler, and activity. If one isn't in it, the build fails.

| Rule | Automatic check | What only a reviewer sees |
| --- | --- | --- |
| 001 | Another name than those in the catalog doesn't compile. | If it's the right fault |
| 002 | A test fails if no code uses a fault that the catalog says afakt notices, and a lint rule refuses an error that's only logged. | An error that nobody treats as a fault |
| 003, 004 | `Retry`, `Activity`, and the runner set the limits and the waiting time. Lint rules refuse other retry libraries, and loops that sleep. | A loop without a wait |
| 005 | `Retry` refuses to run inside another one, or in an activity. | A library that tries again by itself |
| 006 | The shared test runs each activity, handler, and recovery action twice, and compares the results. | An effect outside afakt |
| 007, 008, 009 | The shared code does all three, and has tests with a simulated clock. A lint rule refuses `Report` anywhere else. | |
| 010 | The check of the code's layers refuses a subsystem that imports another one. | An effect through a shared file or service |
| 011 | A lint rule refuses deleting files outside the code that deletes workloads. The shared test looks for a marker file after each response. | |
| 012 | Stopping a workload needs a fault, and fails if its page has no reason. | If the reason is good |
| 013 | Starting work without a permit doesn't compile. | |
| 014 | A test fails if a fault that afakt notices has no test in the catalog. | If the test shows enough |
| 015 | A lint rule refuses timers outside the runner. The shared test compares the state before and after a check. | A check that belongs in a detector |
| 016 | A status that nobody set is unknown. The shared test takes the data away and expects unknown. | |
| 017 | A test fails if a kind of process has no fault with `level-above`. | |
| 018 | Only the shared code may run an activity, and it needs all three. | If the numbers fit |
| 019 | A lint rule refuses calls without a context (proposed). `golangci_lint_test` refuses code outside the shared code that makes an HTTP client or opens a connection, and the shared HTTP client refuses a request without a deadline. | If the number fits, and calls through a library with a client of its own |
| 020 | The shared code for transfers has the limit, and a lint rule refuses reading a body without it. | |
| 021 | A call to a dependency without a limit in the shared code doesn't compile. | If the number fits |
| 022 | | The whole rule. Code can't show that a second way is a fallback. |
| 023 | The build refuses a fault page that has neither, or that refers to an action that nobody registered. | If the reason is good |
| 024 | `WaitFor` needs a limit, a fault, and a text, and keeps the [list of open waits](../architecture/fdir/reports.md#the-faults-package). A lint rule refuses other waits. | If the text says enough |

When a check exists, its rule has it in `enforced_by`.

### Code that goes around the shared code

The checks also have to find code that should use the shared code and doesn't. Code can wait, leave its process, or destroy something in only a limited number of ways. That lets the checks refuse those ways everywhere else (proposed):

| Refused | Use instead | Found by |
| --- | --- | --- |
| A loop that sleeps, or waits for a timer | `Retry`, `WaitFor`, or a detector | `ast-grep` |
| An HTTP client or a dialer | `NewHTTPClient`, inside `Call` or `Retry` | `golangci_lint_test` (`forbidigo`), today |
| Another network client, a program that's started, or a vendor's library | `Call` or `Retry` | `ast-grep`, and `depguard` for imports |
| `workflow.ExecuteActivity` | `Activity` | `ast-grep` |
| `os.RemoveAll` | The code that deletes workloads | `ast-grep` |
| An error that's only logged, or dropped | `Wrap`, and return it | `ast-grep` |
| A call to a function that does one of these further down | The same | A Go analyzer that follows calls, as the `workflowcheck` tool from Temporal does. It comes only after simpler checks have missed a real case. |
| An unused fault in the catalog | The fault, in the code that meets it | A test that compares both |

- **An exception needs a reason,** in a comment on its line. The check for sleeping in tests works like that already.
- **Old code goes on a list that can only get shorter.** New code has to follow the rules from the first day.
- **A check comes together with the shared code that it tells people to use.** Without that, people can only write exceptions.
- **Code in the guest is exempt,** because it never reports. Its limits still need a review.

## Exceptions

This standard has no exceptions.

## Related

- [Fault detection, isolation, and recovery](../architecture/fdir/index.md)
- [Fault management process](../../processes/fault-management/index.md)
- [Errors and exit codes standard](../../../../../rules/engineering/errors-and-exit-codes.yaml)
- [Go service standard](../../../../../rules/engineering/go/service.yaml)
- [Observability standard](../../../../../rules/engineering/observability.yaml)
