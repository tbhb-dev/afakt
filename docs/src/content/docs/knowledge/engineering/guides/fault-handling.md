---
type: Guide
title: How to check fault handling
description: Which automatic check each rule for faults gets, what stays with a reviewer, and how the checks find code that goes around the shared code.
x-afakt-id: 01mamffk7wewjrdsqz2hhng9vd
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:32:35Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-24T07:53:37Z"
---

# How to check fault handling

Today, a reviewer compares each change that handles a failure with the [rules for faults](../../../../../rules/engineering/fault-handling.yaml), and cites the rule in a finding. The [examples](../architecture/fdir/examples.md) show a bad and a good way for each place.

## The check for each rule

Each rule also gets an automatic check (proposed), together with the code that it needs. Pick the best one, which is the first of these that works:

1. The wrong way doesn't compile.
2. The [shared code](../architecture/fdir/reports.md#the-faults-package) does it. A lint rule refuses the ways around it.
3. A shared test runs against every detector, handler, and activity. If one isn't in it, the build fails.

| Rule | Automatic check | What only a reviewer sees |
| --- | --- | --- |
| 001 | Another name than those in the catalog doesn't compile. The build does this already. | If it's the right fault, and if one is missing |
| 002 | A test fails if no code uses a fault that the catalog says afakt notices. `fault_handling_test` refuses common `if` branches that only log an error. It does this already. | An error that nobody treats as a fault. An error that a `switch` or a helper logs, or a failed cleanup. Whether each path handles the error, across branches, nested functions, and calls that receive it. |
| 003, 004 | `Retry`, `Activity`, and the runner set the limits and the waiting time. `fault_handling_test` refuses common loops that wait and try again after an error. It does this already. A lint rule refuses other retry libraries. | A loop where nothing looks at an error, or that waits in another function |
| 005 | `Retry` refuses to run inside another one, or in an activity. It does the first already. | A library that tries again by itself |
| 006 | The shared test runs each activity, handler, and recovery action twice, and compares the results. | An effect outside afakt |
| 007, 008, 009 | The shared code does all three, and has tests with a simulated clock. A lint rule refuses `Report` anywhere else. | |
| 010 | The check of the code's layers refuses a subsystem that imports another one. | An effect through a shared file or service |
| 011 | The shared test looks for a marker file after each response. | Whose files a path holds |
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

When a check covers its rule, the rule names it under `verification`.

## Code that turns an error into a result

Some code stops passing an error on, and returns a result such as `lost` or `unavailable`. **That code makes sure that there's a report,** because nobody after it sees the error. It doesn't write a second one if the code that found the fault already reports it. There's [an example](../architecture/fdir/examples.md#from-an-error-to-a-result).

## Code that goes around the shared code

The checks also have to find code that should use the shared code and doesn't. Code can wait, leave its process, or destroy something in only a limited number of ways. That lets the checks refuse those ways everywhere else (proposed):

| Refused | Use instead | Found by |
| --- | --- | --- |
| A loop that waits and tries again after an error | `Retry` | `//:fault_handling_test` (`ast-grep`), today. It misses a loop where nothing looks at an error, or that waits in another function. It allows a heartbeat, which waits the same time after a success. One that keeps an error, as in `err = beat()`, may need an exception with a reason. |
| A loop that only waits | `WaitFor`, or a detector | `ast-grep`, together with `WaitFor` |
| An HTTP client or a dialer | `NewHTTPClient`, inside `Call` or `Retry` | `golangci_lint_test` (`forbidigo`), today |
| Another network client, a program that's started, or a vendor's library | `Call` or `Retry` | `ast-grep`, and `depguard` for imports |
| `workflow.ExecuteActivity` | `Activity` | `ast-grep` |
| An error that's only logged | `Wrap`, and return it | `//:fault_handling_test` (`ast-grep`), today, for common `if` branches. It misses a `switch`, a plain `else`, failed cleanups, a variable whose name doesn't end in `err`, and a log entry without the error. It also misses logging through a helper. It recognizes syntax, so it can't show that each path handles the error. |
| An error that's dropped | `Wrap`, and return it | `ast-grep` |
| A call to a function that does one of these further down | The same | A Go analyzer that follows calls, as the `workflowcheck` tool from Temporal does. It comes only after simpler checks have missed a real case. |
| An unused fault in the catalog | The fault, in the code that meets it | A test that compares both |

- **An exception needs a reason.** It's a comment on the line above the code, for one rule: `// ast-grep-ignore: fault-handling-003 -- Waits for a process that's ending.` An exception for `golangci_lint_test` is a `//nolint` comment on the line itself.
- **An exception goes away with its cause.** `fault_handling_test` refuses one that has no reason, or that the code doesn't need anymore. Reviewers judge the reasons. No list keeps old findings.
- **A check comes together with the shared code that it tells people to use.** Without that, people can only write exceptions.
- **Code in the guest is exempt,** because it never reports. Its limits still need a review.
