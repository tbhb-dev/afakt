---
type: RFC Page
title: Evidence and rules
description: Errors followed through the code, the exact rule changes, the machine checks, and the order of the work.
x-afakt-id: 01mawp74wbem39qgk1eje1zm7m
x-afakt-relations:
  part-of: [index.md]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-27T21:24:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-27T21:24:00Z"
tags: [errors, faults, fault-management]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Evidence and rules

This page has the evidence for [RFC 0002](index.md). It describes the code at `5ba28e02f`, unless it says otherwise.

## Errors, from start to end

Where it says *run*, somebody ran the real code with a failure like this one. The rest comes from reading the code.

| Error | Enters | On the way | Ends | Lost |
| --- | --- | --- | --- | --- |
| **Known fault:** a download stalls, with `--local` | `support/faults/http.go`, `ErrSilent` | `vmimage/fetch.go` names it `image-download-slow`, and `Retry` reports it to the workload's log | `error: image-download-slow: ghcr.io: no data arrived within the time limit` (run) | **The report.** The start failed, so `removeLocal` deletes the log with it (run). `TestLaunchLog` expects that. |
| **The same stall,** for the private image on the server | The same place | `localworkload/local.go`, `pullFailure`, replaces the error. The fetcher there doesn't have a `Reporter`. | 502, `image-pull-failed`, `Check the server's log` (run) | The name and the report |
| **Refusal:** the LLM profile isn't ready | The keychain, for example `ErrSecretStoreLocked` | `llmprofiles.Get` turns the error into a view with the state `unavailable` and a reason | 422, `profile-not-ready`, `the LLM profile is not ready` | The reason, and any report. Nobody downstream sees an error anymore. |
| **An answer:** no such secret | `store/records/secret.go`, `secret.ErrNotFound` | `app/secrets`: after a failed insert, the value can go. In `sweep`, a value has no record. In `llmprofiles/resolve.go`, it reads again. | For a wrong ID, 404, `secret-not-found` | Nothing |
| **afakt can't read its database** | `store/records`, which adds `secret.ErrDatabaseUnavailable` | Passed on | On the model route, 503, `database-unavailable`. On the other routes, 500 with `the server's log says what failed`, because their table doesn't list that error. The profiles' log leaves the cause out (run). | What the code already knew |
| **Failed cleanup:** a start fails, and afakt can't delete its files | `vmprovider/provider.go` keeps the error in `handle.left` | `launch.go`, `failed`, adds it and the place of the log to the first error. `DeletionAdvice` adds the command that finishes the job. | If the first error has a name, `Exit` prints only that one (run) | The leftover files, the log's place, and the command |
| **An agent's worker disappears** | The code doesn't return an error. The heartbeat in Temporal runs out. | `temporalserver` turns it into the outcome `lost` | 200, with `heartbeat-timeout-workload-may-still-run` | The report. The read worked, and the launch failed. |
| **A full disk,** before a `--local` workload exists | `diskspace.Free` returns 9.9 GiB | `localworkload/space.go` names it `mac-disk-full`, on Linux too | `error: mac-disk-full: […] has 9.9 GiB free, and starting one needs 10 GiB. Free some space first.` | The report. There's no workload yet, so there's no log to write it to. |

**If the error has a name, a command doesn't print the text that other code adds on the way** (run). It only reaches a log.

## What follows from them

- **An error doesn't always end at the edge.** The lost worker and the profile's state end long before a command or an API handler. An error ends wherever the code stops passing it on.
- **An error doesn't have a kind where it enters.** `secret.ErrNotFound` means something else in each use case. Where it enters, the code can only say what happened.
- **A missing sign-in isn't always a refusal.** `keychain-locked` has a [fault page](../../engineering/faults/keychain-locked.md). If the request has to change, it's a refusal. If something else has to, it's a fault.

**A refusal can come from a fault.** Then it has the fault's name in its text, as [`fault-handling-007`](../../../../../rules/engineering/fault-handling.yaml#fault-handling-007) already says. The caller sees the refusal's code and status, and the code that found the fault reports it.

**Each fault has one reporter: the code that finds it.** Code that only passes it on, or turns it into a result, doesn't report it.

- **With a locked keychain,** the load in the LLM profiles' cache reports it. The callers that share this load, or get its error within the next minute, don't.
- **With a lost worker,** the server only notices it today when somebody reads the result. A report that depends on a reader could come twice, or never. [Fault reports](../../engineering/architecture/fdir/reports.md) already says who should: the server, when the worker's connection ends. That comes with the fault manager. Until then, only the result says so.

## The rules

| Rule | Before | Now |
| --- | --- | --- |
| [`go-002`](../../../../../rules/engineering/go.yaml#go-002) | Return wrapped errors with `%w` or structured error types carrying code, message, fix hint, and exit class. | Add context with `%w` to an error from outside afakt, but only what it doesn't already say. Use fixed words or a known error such as `io.ErrUnexpectedEOF` instead if its text could contain a secret or unchecked text from outside. Return an error from afakt's own packages unchanged, unless the function knows a fact that it lacks. |
| [`errors-and-exit-codes-006`](../../../../../rules/engineering/errors-and-exit-codes.yaml#errors-and-exit-codes-006) | Report each failure as one line on `stderr` in the form `error: <code>: <message>` […] | The same text, followed by one sentence. Report a second failure, such as a failed cleanup, on the same line as the first, under the first failure's code. |

- **`go-002` no longer lists the fields of a structured error.** [`ux-cli-agent-009`](../../../../../rules/design/ux-cli-agent.yaml#ux-cli-agent-009) already asks for the code, the message, the hint, and the exit class. The exit status is up to [`errors-and-exit-codes-001`](../../../../../rules/engineering/errors-and-exit-codes.yaml#errors-and-exit-codes-001) alone. After an interruption, it's 2, even if the cleanup fails too. An attached `run` still returns 125 for afakt's own failures.
- **`wrapcheck` still flags every error from another package without a wrapper.** Until its [setting](#the-setting-of-wrapcheck) changes, an exception to `go-002` allows an empty one. The setting's pull request deletes the exception, and corrects what `go-002` says about the linter.
- **[`fault-handling-001`](../../../../../rules/engineering/fault-handling.yaml#fault-handling-001) and `-002` have the same text as before.** They already ask for the fault's name in the code, and for a report of every fault. Their scope has the one exception. The checks of a `--local` command run before its workload has a record. They show a fault, and don't report it. Everything after that reports as before, including downloads. `reports.md` already has such an exception for commands that use the server.
- **The adapter adds the fault's name, not the driver,** because the layer rules don't let a driver import `faults`. A driver returns an error of its own, such as the one for a locked keychain, and the adapter that calls it adds the name. Not every adapter may import `faults` yet, so each area's change also opens that in `.go-arch-lint.yml`.
- **Code that turns an error into a result** has to make sure that there's a report, because later code can't write one. The [guide](../../engineering/guides/fault-handling.md#code-that-turns-an-error-into-a-result) says so, with an example.
- **The command that fixes a failure goes into the hint,** as [`ux-cli-agent-015`](../../../../../rules/design/ux-cli-agent.yaml#ux-cli-agent-015) asks. Today, `CodeError` and `faults.Wrap` have no place for one, so `space.go`, for example, puts the command into the message. [Text errors should end with that command, too](../../design/cli/errors-and-tone.mdx), but `Exit` doesn't print it there yet.

## Steps for the shared code

Each step is one small pull request with its own tests. No fault gets a new name before the first three are in.

1. **`faults.Retry` stops deciding by the name.** Today, it tries again after every error with a fault's name, so a full disk with a name would get three tries. In the future, the caller lists the faults that another try can fix. It returns the others at once, and reports them as `unresolved`. Image downloads keep the tries that they have now. `reports.md` changes along with it.
2. **One small type for what the person also has to know:** a second failure, or where the log is. Its text is in afakt's own words. Code can't tell `errors.Join` from `fmt.Errorf` with two `%w`, because both look the same from outside, and so do five of afakt's own types. Only the new type marks a second failure. Somebody has to read the 214 joins of two or more errors, one area at a time.
3. **`cmdutil.Exit` prints that text and the hint, and keeps the exit status apart from the code.** Today, a name turns the status for missing credentials from 4 into 1. `cutError` and `service.Redact`, which remove credentials from an error, skip an error with a code, because `Exit` prints only its message. Both have to change in the same pull request. For plain text and for JSON, its tests put a password into both failures and into the hint.
4. **A failed `--local` start keeps its log,** in the place where a crashed one already goes. `keepLog` keeps the last five there. The error says where, through the type from step 2. `TestLaunchLog` expects the opposite today, and changes with it.

**The API's table of errors gets `ErrDatabaseUnavailable`,** with 503. That's a defect by itself, and needs none of the above. Lists and writes don't add that error yet, so the same change does it in `store/records`.

**`profileError` stays.** A stored time that isn't one would otherwise put its text into the log. It also tells the command line which field is wrong. The log can have the error's code without its text. Anything more needs a security review.

**`unknown-failure` waits.** [Fault reports](../../engineering/architecture/fdir/reports.md) already proposes it. Until something collects reports, a line in the log does the same. First, somebody has to find out how often it would happen in a day, and who says that one has ended.

## Machine checks

| Check | How | Today |
| --- | --- | --- |
| No empty wrapper | An `ast-grep` rule refuses `errors.Join` with one error or with `nil`, and `fmt.Errorf("%w", err)`. It's a test of its own, because it needs a list of the files that still have some, and in `//:fault_handling_test` that list would switch off the other rules for the same files. The list may only get shorter. | 389 and 5 |
| An error from outside gets context where it's missing | `wrapcheck` with the setting below, in both of its configuration files, as [`go-006`](../../../../../rules/engineering/go.yaml#go-006) asks | 174 exceptions |
| Naming a fault changes neither the tries nor the exit status | Tests in `support/faults` and `cmdutil` | No test |
| Each kind of ending works | Each kind of code gets its own cases: commands, API, activities, and loops. Two of them are a private cause and an interruption with a failed cleanup. | In part |

**No machine checks whether the code names enough faults.** The code names 7 of the 65 that it could. A check could count that. To get past it, an author could give every missing result the name `agent-result-lost`, or set a page's response to `none`. Both make afakt worse. Whoever reviews an area can still use the count. The real check is [`fault-handling-014`](../../../../../rules/engineering/fault-handling.yaml#fault-handling-014), a test that causes the fault.

**Only a reviewer sees** whether it's the right fault, whether the added text says something new, and whether a refusal is about the request. `fmt.Errorf("failed: %w", err)` gets past every check above.

### The setting of `wrapcheck`

Findings in production code, on a copy of main (`ea1060c36`) without the empty wrappers and the exceptions:

| Setting | Linux | macOS | Windows |
| --- | --- | --- | --- |
| As today (at `5ba28e02f`, with test helpers) | 495 | | |
| Without afakt's own packages | 251 | 251 | 221 |
| **Proposed: also without what already says enough, or has to pass unchanged** | **50** | **58** | **42** |
| Also without `os`, `net`, and `io` | 40 | | |

**What's exempt in the proposal:**

- **Calls whose errors contain the file or the address,** such as `os.Open` and `net.Listen`
- **Readers, writers, and connections,** because their callers compare the error itself, such as `io.EOF`
- **`context`, `cmp.Or`, writes to a terminal, and `json.Marshal` of afakt's own types**

This differs from tbhb-dev/afakt#1810 in two ways. Its AC1 and V1 want a finding for a bare `os.Open` error, and here that error passes. Its AC2 wants no `nolint:wrapcheck` comment at all, and here some stay, each with a reason. The issue has to change before the setting does.

`io.Copy` and `os.Pipe` aren't exempt. The image cache has two bare `io.Copy` errors where you can't tell afterward which copy failed. Both become test cases of the change.

In about 30 of the 50 on Linux, the function knows something that the error doesn't say, such as which query failed. The others need a short reason or a small change. That's a judgment from reading each one, so another reader may get another number. On macOS, most of the extra ones come from the library for virtual machines.

## The order of the work

1. **The rules.** They have their new text.
2. **The shared code,** the four steps above. The API's missing 503 can go at any time.
3. **`wrapcheck`'s setting,** in a pull request of its own, with the comments that it makes useless. Then the check for empty wrappers, with its list.
4. **Agent launches.** The refusal of a profile that isn't ready gets its reason, in fixed words. The empty wrappers that tbhb-dev/afakt#2050 still adds go away. `agent-result-lost` doesn't get a name in the code yet, because a lost result and a wrong ID look the same to the server.
5. **Secrets and LLM profiles.**
6. **Commands.**
7. **Images and workloads.** The fetcher on the server gets a `Reporter`, so that a stalled or repaired download of the private image shows. This is the largest part: 199 of the empty wrappers are in `internal/adapter/outbound`.
8. **Drivers, updates, and the knowledge base.**

Steps 4 to 8 go along with the refactoring of each area.

## Alternatives

| Option | Why not |
| --- | --- |
| A fixed kind for each error, from the place where it enters | The same error means something else in each use case |
| The edge reports what nobody has reported, and an error remembers it | A fault gets a report when it starts, when afakt gives up, and when it ends. One mark on an error isn't enough for that. |
| The code that names or converts a fault reports it | The same fault could get two reports, or none |
| `errors.Join` marks a second failure | Code can't tell it from `fmt.Errorf` with two `%w` |
| `go-002` always keeps the outside error | Its text could contain a secret. `registryhttp` and `postgres` already replace such errors. |
| API codes become fault names | `ux-cli-agent-009` asks for stable codes |
| A check counts the faults with a name in the code | It rewards wrong names |
| A small package of names, so that drivers can name faults too | The adapter can do it, without another package |
| `wrapcheck` exempts only afakt's own packages | That leaves 251 places. In a sample, 10 of 40 were useful. |

## Not proven yet

- **How much of the text of an unknown error is safe to log.** Each adapter needs its own answer, with a test.

## Sources

- [Google, Go best practices](https://google.github.io/styleguide/go/best-practices.html#adding-information-to-errors): add only new information, and return the error itself if there's none
- [Uber, Go style guide](https://github.com/uber-go/guide/blob/37c45b52bf9adf36ccff5db54187cdf4d45e0cc9/style.md#handle-errors-once): handle each error once
- [The Go blog, Working with errors in Go 1.13](https://go.dev/blog/go1.13-errors): a wrapped error becomes part of your API, so don't pass on a database's own errors
