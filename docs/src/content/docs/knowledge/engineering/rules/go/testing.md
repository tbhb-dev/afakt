---
type: Standard
id: go-testing
practice: software-development
title: Go testing standard
description: Specify what Go tests must show about safety and progress.
status: active
owner: tools
updated: "2026-12-24"
---

# Go testing standard

<!-- cspell:words testscript -->

## Purpose

Specify what Go tests must show about safety and progress. Make failures reproducible by controlling dependencies and time.

## Scope

Apply these rules to new and changed tests for the afakt command-line tool and its supporting packages.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `go-testing-001` | `must` | Before changing code, record each safety or liveness property in plain language with its kind, assumptions, reachable witness, and the test or model check that can falsify it. | Reviewers can judge the property before reading the code. | [Property record review](#property-record-review) |
| `go-testing-002` | `must` | For each safety property, reach a state where the forbidden outcome could occur and assert its absence. | A test that never enters the relevant state can pass even when the guard fails. | [Safety property check](#safety-property-check) |
| `go-testing-003` | `must` | For each bounded liveness property, assert that the required result or effect occurs within the stated bound under the recorded assumptions. | A stalled operation fails the check at a known point. | [Bounded liveness check](#bounded-liveness-check) |
| `go-testing-004` | `must` | Check unbounded liveness in a state model under explicit fairness and fault assumptions. | A finite trace can finish without exercising a schedule that stalls forever. | [Model liveness check](#model-liveness-check) |
| `go-testing-005` | `must` | Run affected Go tests with the race-enabled `go_test` wrapper. | Concurrent accesses that reach the same state can expose data races. | [Go test checks](#go-test-checks) |
| `go-testing-006` | `must` | Use `rapid` to generate inputs or event sequences for properties with a range of valid states. | Generated inputs exercise combinations that a fixed fixture can miss. | [Go test checks](#go-test-checks) |
| `go-testing-007` | `must` | Give each external parser or decoder a native Go fuzz target with valid and malformed seeds checked into `testdata/fuzz`. | Affected tests run the seed corpus, and nightly fuzzing explores new inputs. | [Go test checks](#go-test-checks) |
| `go-testing-008` | `must` | Keep condition coverage at 100% in `internal/domain`: tests of each package exercise both outcomes of each of its conditions. Run branch and condition coverage for other production packages whose tests can run without executable `runfiles`. | Coverage reveals untested outcomes in the package. | [Domain coverage check](#domain-coverage-check) for `internal/domain`, pull request review elsewhere |
| `go-testing-009` | `must` | Exercise the built command as a child process for each changed command-line contract. | A linked process exposes its actual argument handling, streams, and exit status. | [Linked binary check](#linked-binary-check) |
| `go-testing-010` | `must` | Replay shared event traces through the production transition function and the model. | A shared trace can pinpoint where the code and model disagree. | [Trace replay check](#trace-replay-check) |
| `go-testing-011` | `should` | Start with a cheap real dependency and introduce a fake for a slow, unsafe, or nondeterministic boundary or to trigger a specific failure. | A real dependency exercises behavior a fake might omit. | Pull request review (`prose-only`) |
| `go-testing-012` | `must` | Exercise filesystem permissions, rename, confinement, and lock behavior against real files in `t.TempDir()` when the changed code relies on those semantics. | Real files exercise the operating system's filesystem behavior. | [Real boundary check](#real-boundary-check) |
| `go-testing-013` | `must` | Exercise subprocess exit, signal, timeout, and pipe behavior with a real child when changing the process runner. | A real child exercises the operating system's process behavior. | [Real boundary check](#real-boundary-check) |
| `go-testing-014` | `must` | Define a fake's interface at the consumer, with at most five methods for interfaces the repository owns. | A narrow interface keeps the fake focused on the consumer's needs. | Pull request review (`prose-only`) |
| `go-testing-015` | `must` | Keep a hand-written fake in the consumer's `_test.go` until another consumer needs it. | A local fake keeps test code close to the behavior it supports. | Pull request review (`prose-only`) |
| `go-testing-016` | `must` | Mark a shared fake's Bazel target `testonly`. | Bazel keeps test doubles out of production builds. | [Shared fake check](#shared-fake-check) |
| `go-testing-017` | `must` | Assert on the fake's visible results or state, and limit assertions about call counts and order to those the contract requires. | A code change can preserve behavior while changing the call sequence. | Pull request review (`prose-only`) |
| `go-testing-018` | `must` | Restrict generated fakes to wide third-party interfaces where a hand-written fake would obscure the contract. | Owned interfaces can stay narrow enough for a small hand-written fake. | Pull request review (`prose-only`) |
| `go-testing-019` | `must` | Check in each generated fake and verify it against the output of a pinned generator. | Go tools can use the checked-in copy, and comparison with fresh output catches drift. | [Generated fake check](#generated-fake-check) |
| `go-testing-020` | `must` | Use `testing/synctest.Test` for in-process tests of deadlines, retries, and goroutine coordination. | Virtual time advances when the goroutines in the bubble block durably. | [Virtual time check](#virtual-time-check) |
| `go-testing-021` | `must` | Observe asynchronous state after `synctest.Wait()` using channels created inside the bubble when the test needs to coordinate goroutines. | The assertion observes completed work without relying on the order in which runnable goroutines happen to execute. | [Virtual time check](#virtual-time-check) |
| `go-testing-022` | `must` | Exercise real sockets and child processes outside the virtual time bubble. | External I/O can keep the bubble from advancing its clock. | [Real boundary check](#real-boundary-check) |
| `go-testing-023` | `must` | Inject a small clock backed by `clockwork` when time and external I/O must interact outside the bubble, and document why. | The test can advance time while preserving the external boundary. | Pull request review (`prose-only`) |
| `go-testing-024` | `must` | Keep test calls to `time.Sleep` inside a `synctest` bubble. | A wall-clock sleep makes the test slower and leaves scheduling to the host. | `@afakt_rules_go//tests/self:go_test_sleep_test` for the Go rules module and pull request review elsewhere |
| `go-testing-025` | `must` | Run at least 80% of the changed lines that can run in a test, where a change has ten or more. Mark a package that runs only in a VM once, in `.gitattributes`, with `-pr-coverage` and the reason. Leave out code that only a child process can run with `//coverage:ignore REASON`, never under `internal/domain`. | Coverage of the change finds untested code before it merges. | [`af pr coverage` in CI](#changed-line-coverage) |

### Retired IDs (never reused)

None.

## How it's checked

In the property record, cite the test name and Bazel target or model configuration that covers the property. Reviewers verify that the check exercises the witness and fails when the property breaks. Rules marked `prose-only` use pull request review.

### Property record review

Identify the kind of property, such as an invariant or an expected result. Record the starting state, inputs or events, and the observation that distinguishes success from failure. For progress, state what enables the next step and how long the contract allows it to take if it specifies a bound.

### Safety property check

Use a race-enabled Go test. After a failed reservation, check that the request count is zero. Send an allowed request through the same fixture to show that the counter works.

### Bounded liveness check

Trigger the operation and assert progress by the deadline on a controlled clock.

### Model liveness check

Check eventual progress under explicit fairness and failure assumptions. Record a counterexample when progress fails.

### Go test checks

Run generated cases and native fuzz seeds in Bazel tests. Keep reduced failures as regression cases.

### Changed line coverage

CI runs the affected tests with `--config=cover` and then, where Go changes, `af pr coverage`, which lists each block that no test ran. Run both locally to see the same list.

When the check fails, write a test for the listed blocks. A test binary that runs itself again as a child, and a program that a test starts, don't count yet. For that reason, a test may run a block that the list still shows.

For code that only a child process can run, such as the last step before `exec`, put `//coverage:ignore REASON` on the function or the block. Write it in the function's doc comment, at the end of the line that opens the function or block, or on the line above it. A `case` of a `switch` or `select` counts as a block. The lines that open and close a block still count, unless the whole block is on one line. The check fails on a marker without a reason, on a marker that belongs to no function or block, and on a marker under `internal/domain`. It lists each marker that the pull request adds or changes, for the reviewer to judge the reason.

### Domain coverage check

`//internal/domain:<package>_gobco_test` runs gobco over one package and fails on any condition that wasn't both true and false. `//internal/domain:gobco_packages_test` fails when the list of packages in `internal/domain/BUILD.bazel` differs from the folders that declare a function. When no input can give a condition one of its outcomes, remove the condition. gobco counts no statement outside a condition, so it doesn't show that a function without one runs.

### Linked binary check

Declare the binary in the Bazel `go_test` target's `data`. Resolve it from `runfiles` and start it under `testscript` with an isolated home, environment, and `PATH`. Compare the expected output on each stream and the exit status. When the binary needs a fake executable, put a helper executable on its `PATH`.

### Trace replay check

Replay a sanitized incident and a reachable success trace in a cached Go test. Compare the projected state and effects after each event.

### Real boundary check

Cite the Bazel test that exercises the dependency. Test an HTTP contract with a real client and a local `httptest` server. Start a controlled child to check process behavior. Assert filesystem effects on real files.

### Shared fake check

Build the consumer's Bazel test with the shared fake. Bazel rejects a production dependency on a target marked `testonly`.

### Generated fake check

Run a cached Bazel test that regenerates the fake with the pinned tool and compares it with the checked-in copy.

### Virtual time check

Cite the Go test that drives the timer or goroutine. Check for no effect before the deadline and for the expected effect at expiry. Use `synctest.Wait()` to establish quiescence before inspecting progress. [Testing time in Go](https://go.dev/blog/testing-time)

## Exceptions

`go-testing-024` allows a wall-clock sleep in an adapter test when an external process or real socket makes virtual time unsuitable and the test has no observable event to await. Put `// ast-grep-ignore: go-testing-024 -- REASON` beside the call with the actual reason and bound the test with a deadline.

`go-testing-006` allows a native fuzz target in place of `rapid` for a property of a parser or decoder whose input is a sequence of bytes. The target checks the property itself, not only that nothing panics. The pull request that adds or changes the parser shows a fuzzing run of at least one minute without a finding, because a normal test run replays only the seeds. Sequences of events or states still need `rapid`.

`go-testing-023` allows a test with a real terminal, pipe, socket, or child process to wait in real time without an injected clock, if it only shows that the code works across that boundary. A test in a `synctest` bubble covers each deadline and quiet period of the code. The test with the real boundary has a deadline, waits for an observable event where there is one, and says in a comment why it needs the boundary.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
