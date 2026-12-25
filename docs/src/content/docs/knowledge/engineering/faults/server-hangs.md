---
type: Fault
title: The server stops answering
description: The server's process runs, but it doesn't answer any request.
x-afakt-id: 01mamxr85dfvk9x91nmjp3apcj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:59:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/watchdog/watchdog_test.go#TestHang"
    shows: stand-in
  - test: "internal/bootstrap/watchdog/watchdog_test.go#TestRestartFails"
    shows: stand-in
  - test: "internal/bootstrap/server/signin_internal_test.go#TestStopWaitsForSave"
    shows: stand-in
  - test: "internal/domain/watchdog/property_test.go#TestOneRestartAnHour"
    shows: stand-in
  - test: "test/e2e/afakt-watchdog/afaktwatchdog_test.go#TestScripts"
    shows: stand-in
  - test: "internal/domain/watchdog/watchdog_test.go#TestNext"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [server-port-taken.md, server-away-during-request.md]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/health.go
    names: [ServeListener]
  - file: internal/bootstrap/watchdog/watchdog.go
    names: [Run, check, restart, look, ask]
  - file: internal/domain/watchdog/watchdog.go
    names: [Next, NotRestarted]
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Process, Restart]
  - file: internal/adapter/outbound/llmlink/client.go
    names: [New, Send]
  - file: internal/adapter/inbound/llmproxy/serve.go
    names: [forward]
---

# The server stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

This isn't a [crash](server-crash.md), which ends the process. The process is still there, and the service manager doesn't notice anything.

## Effect

No API and no model requests until someone restarts the server. A new server can't start beside it, because the old one still has the database and the port. Severity is 2.

## Cause

A bug such as two parts that wait for each other, a debugger, or a computer without free memory. Nobody has seen a server hang, so probability is 2, a guess. Reproduced at `857270600` by stopping a real server with `kill -STOP`, and with a stand-in that accepts connections and never answers.

## Prevention

Requests have time limits of about 5 seconds, so a slow client can't hold the server.

## Detection

None from a running part of afakt. `afakt server healthcheck` fails after 4 seconds without a message. In the Docker deployment, the container becomes `unhealthy`.

The program `afakt-watchdog` notices this, but it isn't in a release or a service yet, so a person has to start it. Each run asks `/healthz` once. After the third miss in a row, it logs `server-hung`. For a process that a signal or debugger stopped, it logs `server-paused` instead. These cases escape it:

- **A server that hangs before its first answer** counts as `down`.
- **[A full disk](mac-disk-full.md)** keeps the check from saving its count, so it never reaches three.
- **A damaged record** makes it forget the server's process. The state is then `down` until the server answers again.

Agents don't notice for a long time. At `00763aa28`, a test paused the server's own code for 10 minutes. Claude Code 2.1.330 sent its requests through the code of the supervisor's proxy. Stand-ins took the place of the provider, the keychain, and the guest connection:

- **A request that waits for its answer** ended after 6 minutes, because the program has a limit of its own. After that, it sends the request again, as with [a provider that doesn't answer](provider-unreachable.md). That can take more than an hour.
- **An answer that had begun** ended after 5 minutes without a new piece.

In both cases, the program's output says only that it's trying again. Once the server goes on, so do the agents that haven't given up.

## Handling

### What afakt does

Nothing by itself. Docker doesn't restart an unhealthy container either. The script that updates the Docker server installs a newer release if there is one.

If a person runs `afakt-watchdog` again and again on a Mac, it has launchd [restart the service](../architecture/fdir/watchdog.md#restart-steps) `dev.afakt.server` at the third miss, at most once in an hour. afakt doesn't install that service yet. Without it, or with a server in a terminal, the check only fails with `restart the server` and the reason. The same happens before you sign in at the screen.

### What to do

These steps are for a Mac or Linux:

1. Find the server's process number. On a Mac, `lsof -t -sTCP:LISTEN -i TCP:8080` prints it. On Linux, `ss -ltnp 'sport = :8080'` shows it as `pid`. If your server has another port, use that one.
2. Run `ps -o stat= -p PID`. If the answer starts with `T`, something stopped the process, and `kill -CONT PID` lets it go on. If the server answers again, you're done.
3. Send the server `SIGQUIT`, with `kill -QUIT PID`. This ends it, along with its jobs. First, it writes what each part was doing to its log. Keep that for a bug report. A stopped process writes nothing until it goes on, so don't skip step 2.
4. If it's still there after 10 seconds, use `kill -9 PID`.
5. Start the server again.

### Not built yet

The plan is that `afaktup` installs the server and the [watchdog](../architecture/fdir/watchdog.md) as services, and that the server writes a stack dump before the restart. Nobody has decided how long the supervisor should wait for the server.
