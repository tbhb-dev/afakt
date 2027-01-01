---
type: Fault
title: The built-in Temporal can't start
description: Temporal can't open its ports, or can't read its history or port file, and the server doesn't start.
x-afakt-id: 01mafp270gf9yv47g5187e02yz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:31:20Z"
x-afakt-fault-step: start-temporal
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/outbound/temporalserver/server.go
    names: [Start]
  - file: internal/adapter/outbound/temporalserver/running.go
    names: [Open]
  - file: internal/adapter/outbound/temporalserver/history.go
    names: [history, setUpSchema, frontendPort]
  - file: internal/platform/temporalserver/server.go
    names: [Start]
  - file: internal/platform/temporalserver/running.go
    names: [Open]
  - file: internal/platform/temporalserver/history.go
    names: [history, setUpSchema, frontendPort]
---

# The built-in Temporal can't start

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | No |

Without another Temporal service in its settings, the server starts one inside its own process. That can fail.

## Effect

The server doesn't start. Severity is 2 (proposed), because work stops until a person acts. A damaged history also [loses its launches](agent-result-lost.md), and that page scores this harm.

## Cause

- **A low limit on open files.** Reproduced on Linux at `14027acf3`. With a limit of 20 or 24, Temporal couldn't connect to its own port. With 30, Temporal started, but the server couldn't open its own port. With 36, the server started.
- **A damaged history.** With a folder for data, the history is in the file `builtin-temporal.db` there. A failing disk, a power failure, or another program can damage it. Reproduced on Linux at `14027acf3` with random bytes in the whole file, and with random bytes after the first 8 KiB. Nobody has tried less damage. It may take longer to show.
- **A history that the server can't open,** such as one without the permission to read it. Reproduced in the same way.
- **A port file that the server can't read,** `builtin-temporal.port` in the same folder. Reproduced in the same way, without the permission to read it. A missing file, or one without a usable port, doesn't stop the server. Temporal then gets [a new address](agent-result-lost.md#what-to-do).
- **A port that's gone.** Temporal needs four free ports, and another program can take one right before Temporal opens it. This comes from reading the code.
- **A slow computer,** where the start runs past the time limit in Temporal. This comes from reading the code.

In about 75 ordinary starts on a Mac, one failed, because Temporal couldn't connect to its own port. That was before the server had its own code for this start. Nobody has counted again, so probability stays 3. A damaged or unreadable file alone would be 1.

## Prevention

The system seldom gives out the same free port twice in a row. On a Mac and Linux, the server makes both files readable only for its own user. It sets up a new history in one step, so an end in the middle doesn't leave half of one.

## Detection

The process ends with status 1 and an error that starts with `failure: start Temporal`. The rest gives the reason:

- **A low limit on open files:** `start Temporal: dial: failed reaching server`, and at its end `too many open files`.
- **A damaged history:** `builtin-temporal.db: file is not a database`, or `builtin-temporal.db: database disk image is malformed` if the beginning of the file is intact.
- **A history that the server can't open:** `builtin-temporal.db: begin: unable to open database file`.
- **A port file that the server can't read:** `start Temporal: ports: read the port from before`, and then the system's reason, such as a missing permission.

If Temporal couldn't open a port, the server can crash instead. It then ends with status 2 and a Go crash report, whose first line only reports a nil pointer dereference. This comes from reading the code. Before the server had its own code for this start, it could also hang at a low limit on open files, and Ctrl-C didn't end it.

## Handling

### What afakt does

The server ends with the error. It doesn't try again, and leaves both files alone.

### What to do

- **For a low limit on open files,** raise it. A limit of 30 is too low.
- **Without the permission for a file,** make the file readable and writable for the server's user again. `ls -l` shows who owns it. Don't delete the history, because it has the launches and their results.
- **If the server still can't read the port file,** move it away. The server makes a new one, and Temporal gets a new address, so the workers have to restart too.
- **With a damaged history,** put back a copy if you have one. Otherwise, move `builtin-temporal.db` to another folder, together with `builtin-temporal.db-journal` if there is one. The server then starts with an empty history, and no longer knows any earlier launch. In a trial, it started like that and kept its address.
- **In any other case,** start the server again. If the start hangs, end the process with `kill -9` first.

After a new address or an empty history, follow [the steps for launches and workers](agent-result-lost.md#what-to-do). An agent can still be at work although the server no longer knows its launch, so they start with a check of each worker.

### Not built yet

Nobody has decided whether the server should try again, or how it should go on with a damaged history.
