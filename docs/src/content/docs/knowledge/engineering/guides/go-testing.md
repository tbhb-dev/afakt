---
type: Guide
title: How to test Go code
description: How to record a property, start a built program in a test, control time, and find the lines that no test ran.
x-afakt-id: 01makvv56cf0dab3j7g2mgm1tv
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T15:00:00Z"
---

# How to test Go code

<!-- cspell:words testscript -->

The [Go testing rules](../../../../../rules/engineering/go/testing.yaml) say what a test has to show. This page explains how to get there.

## Record a property

Write the record before the code, and put it into the table under `## Properties` in the [pull request template](../../../../../../../.github/PULL_REQUEST_TEMPLATE.md). For each property, say:

- Its kind, such as an invariant or an expected result
- The state it starts from, and the inputs or events that follow
- What you observe if it holds, and what you observe if it doesn't
- For progress: what makes the next step possible, and the time limit in the contract if there is one
- The name of the test and its Bazel target, or the configuration of the model that covers it

For example, `internal/domain/watchdog` has this property:

| Property | Kind | State in which it could break | Test that fails without it |
| --- | --- | --- | --- |
| Missed answers from before a gap of over 45 seconds don't count toward a hang | Safety | The computer sleeps after the second miss, and the third one follows | `TestNext` in `//internal/domain/watchdog:watchdog_test` |

Then break the property on purpose, and see the test fail.

## Check telemetry as it's sent

Start an `OTLP` receiver in the test, and read the logs and spans that it gets. An object of the SDK can look right although the program sends something else. Check that:

- The log line and the span have the same trace ID and span ID.
- The span's parent is the span that the caller sent, and not another one in the same trace.
- The span has no attribute apart from the allowed ones.

## Show that something doesn't happen

A test for an outcome that isn't allowed can pass for the wrong reason, such as a counter that never counts. Take a reservation that fails: after it, the number of requests is zero. Send an allowed request through the same fixture too, and see the counter go up.

## Replay a trace

Use one trace from a real incident, without its private data, and one that ends in success. Compare the state and the effects after each event, so that the first difference points to the cause.

Keep the trace in the repository and name it in the `data` of the test. Then Bazel reuses the result until one of the test's inputs changes. A test that compares a generated fake with the output of its generator works the same way, with the pinned generator as an input.

When a model finds a way for progress to stop, keep its counterexample. It's often the next trace to replay.

## Keep what a generated test finds

Bazel runs the generated cases and the seeds of each fuzz target like any other test. When one of them fails, reduce the input and add it as a regression case.

Seeds find nothing new. For that, a job on `main` fuzzes each target for a minute every night. It runs on Linux and leaves out targets in files for macOS or Windows. When one fails, the artifact `fuzz-failures` of that run has the input, and a file `repeat.txt` with the command that runs it again.

You can do the same for one test file. The first argument is the folder for the findings:

```sh
BAZEL=bazelisk ci/run/fuzz.sh /tmp/fuzz internal/support/wire/wire_test.go
```

## Start the built program

1. Add the binary to the `data` of the `go_test` target.
2. Find it through `runfiles`.
3. Start it with a home folder, environment, and `PATH` of its own. Use `testscript` for a test that runs commands one after another and compares what they print. Use `os/exec` if a script can't do it, such as when the test kills the program in the middle of a migration.
4. Compare each output stream and the exit status with what you expect.

If the program calls another one, build a small helper and put it on that `PATH`.

## Test across a real boundary

- **HTTP:** use a real client and a local `httptest` server.
- **Processes:** start a child that the test controls.
- **Files:** look at the result on the disk.

If someone imports a shared fake into production code by mistake, Bazel refuses the build, because the fake's target has `testonly = True`.

## Control time

In a `synctest` bubble, time moves only when every goroutine waits. Check that nothing happens before the deadline, and that the effect is there when it passes. Call `synctest.Wait()` before you look at what other goroutines did. The Go blog has [an introduction](https://go.dev/blog/testing-time).

## Look for data races

A job runs the Go tests with the race detector on `main`. No pull request does, so run it yourself when you change code with goroutines:

```sh
bazelisk test --config=race //internal/guest/rpc:all
```

The detector sees only what happens in that run. If a race depends on timing, add `--runs_per_test=20`.

A test with `pure = "on"` in its `BUILD.bazel` runs without the detector, because that needs cgo. The job also leaves out the targets that `.github/workflows/race.yml` names, each with the reason.

## Reach every condition of the domain

`//internal/domain:<package>_gobco_test` fails on a condition that the tests of a package never saw both true and false. If no input can give a condition one of its outcomes, remove the condition.

The tool counts only conditions. The check also passes if no test runs a function without one.

`//internal/domain:gobco_packages_test` compares the list of packages in `internal/domain/BUILD.bazel` with the folders that declare a function. Add a new package to that list.

## Find the lines that no test ran

CI runs the affected tests with `--config=cover`. If Go code changed, it then runs `af pr coverage`, which lists each block that no test ran. To get the same list, commit your change and run these commands at the top of the repository. Change the first one to test the packages that you changed and those that use them directly:

```sh
bazelisk test --config=cover --build_tests_only //internal/modules/forge/internal/cli/af/pr/...
bazelisk build --remote_download_outputs=toplevel //cmd/af-next
base=$(git merge-base origin/main HEAD)
profile=$(mktemp)
find -L "$(bazelisk info --config=cover bazel-testlogs)" -name go.cover -exec cat {} + >"$profile"
.bazel-bin/cmd/af-next/af-next_/af-next pr coverage "$base" "$profile"
```

Each test writes a `go.cover` file. The last command compares these files with the lines that changed since `base`. If ten or more of them can run, write tests until at least 80% do.

On a Mac, these commands leave out the tests that use cgo. `bazelisk run //cmd/af-next -- pr check` counts them too.

A test binary that starts itself again as a child doesn't count yet, and neither does a program that a test starts. A block can be on the list although a test runs it.

The 80% don't apply to `rules/go`, because `.gitattributes` leaves that folder out of `af pr coverage`. To find untested lines there, run this in `rules/go`, with the package that you changed, and look for `DA:` lines that end in `,0`:

```sh
bazelisk coverage --combined_report=lcov --instrumentation_filter=//private //private/report:report_test
cat "$(bazelisk info output_path)/_coverage/_coverage_report.dat"
```

### Leave out code for a child process

Some code runs only in a child process, such as the last step before `exec`. Mark its function or block with `//coverage:ignore REASON`, in one of these places:

- In the doc comment of the function
- At the end of the line that opens the function or block
- On the line above it

A `case` of a `switch` or `select` is a block too. Unless the whole block is on one line, the lines that open and close it still count.

The check fails on some markers:

- One without a reason
- One that belongs to no function or block
- One under `internal/domain`

It also lists each marker that the pull request adds or changes. A reviewer then judges the reason.

## Build afakt inside a local workload

`test/self-build/self-build.sh` clones the public repository inside a new local workload and installs `bazelisk` from `mise.lock` after checking its SHA-256 checksum. Then it builds `//cmd/afakt` and runs `version`. Each step prints its name first. The exit status is the build's. Because it passes `--rm`, the workload deletes itself even after Ctrl-C. It isn't in `bazel test //...` since it needs a Mac, a signed `afakt`, network access, and minutes to run.

Pass up to two optional arguments: the `afakt` program (default: `afakt`) and the branch or commit (default: `main`).

```sh
test/self-build/self-build.sh
test/self-build/self-build.sh /path/to/afakt main
```
