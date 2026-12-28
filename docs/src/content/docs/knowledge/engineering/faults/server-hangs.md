---
type: Fault
title: The server stops answering
description: The server's process runs, but it doesn't answer any request.
x-afakt-id: 01mamxr85dfvk9x91nmjp3apcj
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:36:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestSilentServer"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestBlockedPreface"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
  - test: "internal/bootstrap/workload/workload_test.go#TestFrozenUpload"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestHang"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestUnsaved"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestRestartFails"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestDump"
    shows: stand-in
  - test: "internal/cmd/afakt-watchdog/afakt-watchdog/check_internal_test.go#TestNobodyReadsTheLog"
    shows: stand-in
  - test: "test/e2e/afakt-watchdog/afaktwatchdog_test.go#TestReaderHasGone"
    shows: stand-in
  - test: "internal/adapter/outbound/serverapi/client_internal_test.go#TestInterruptions"
    shows: stand-in
  - test: "internal/domain/watchdog/property_test.go#TestOneRestartAnHour"
    shows: stand-in
  - test: "test/e2e/afakt-watchdog/afaktwatchdog_test.go#TestScripts"
    shows: stand-in
  - test: "internal/domain/watchdog/watchdog_test.go#TestNext"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [server-port-taken.md, server-away-during-request.md, agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/health.go
    names: [ServeListener]
  - file: internal/app/watchdog/watchdog.go
    names: [Run, requestDump, restart, look]
  - file: internal/adapter/outbound/serverprocess/serverprocess.go
    names: [Ask]
  - file: internal/adapter/outbound/stackdump/catch.go
    names: [Catch]
  - file: internal/adapter/outbound/stackdump/stackdump.go
    names: [Open, Write, Newest]
  - file: internal/domain/watchdog/watchdog.go
    names: [Next, NotRestarted]
  - file: internal/driver/macos/service/launchd_darwin.go
    names: [Process, Restart, RequestDump]
  - file: internal/adapter/outbound/llmlink/client.go
    names: [New, Send, sendError]
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
  - file: internal/adapter/inbound/llmproxy/serve.go
    names: [forward, answer]
  - file: internal/adapter/outbound/llmlink/local.go
    names: [Timeout]
  - file: internal/adapter/outbound/serverapi/client.go
    names: [do]
---

# The server stops answering

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

This isn't a [crash](server-crash.md), which ends the process. The process is still there, and the service manager doesn't notice anything.

## Effect

The API and model requests fail until the server resumes or someone restarts it. A new server can't start beside it, because the old one still has the database and the port. If a server with the built-in Temporal has to restart, it [loses its agent launches and their results](agent-result-lost.md). Severity is 3 because someone has to repeat those runs.

The harness can keep retrying before it shows the error. In one trial, Claude Code 2.1.352 took 8 minutes and 31 seconds to end its turn against a stand-in that returned a 504 every 30 seconds.

Before the supervisor checked for silence, a test at `00763aa28` paused the server's own code for 10 minutes. Claude Code 2.1.330 sent its requests through the supervisor's proxy, with stand-ins for the provider, the keychain, and the guest connection.

- **A request that waits for its answer** ended after 6 minutes, because the program has a limit of its own. After that, it sends the request again, as with [a provider that doesn't answer](provider-unreachable.md). That can take more than an hour.
- **An answer that had begun** ended after 5 minutes without a new piece.

Claude Code displayed a retry message. Agents that still had attempts left could resume when the server did.

## Cause

A bug such as two parts that wait for each other, a debugger, or a computer without free memory. Nobody has seen a server hang, so probability is 2, a guess. Reproduced at `857270600` by stopping a real server with `kill -STOP`, and with a stand-in that accepts connections and never answers.

## Prevention

The HTTP API has a 5-second read and write limit, so a slow API client can't hold the server.

## Detection

When an agent's program gives up, it shows `server-hung: the afakt server isn't answering model requests`. `afakt llm profile create` fails after 10 seconds with `server-timeout: The afakt server took too long to answer`. `workload create` and `run` with `--llm-profile` fail this way after 45 seconds.

The supervisor writes an unresolved `server-hangs` fault for each request that fails because its connection timed out, up to the [connection log's size limit](../../../manual/reference/commands/afakt/afakt-workload.1.md#files). A connection times out after about 30 seconds without incoming bytes or after a write stalls for 30 seconds. Pending requests on that connection fail together, including uploads that had yet to start. A later attempt can open a new connection and has its own timeout. The check can miss a stuck request handler when the server still answers HTTP/2 pings.

`afakt server healthcheck` fails after 4 seconds without a reply. In the Docker deployment, the container becomes `unhealthy`.

The program `afakt-watchdog` notices this, but it isn't in a release or a service yet, so a person has to start it. Each run asks `/healthz` once. After the third miss in a row, it logs `server-hung` with the name of the server's stack dump. Less than an hour after a restart, it logs only `server-hangs`. Checks more than 45 seconds apart don't count as in a row. If it can't restart the server, it reports `failure: restart the server` and the reason. For a process that a signal or debugger stopped, it logs `server-paused` instead.

On [a full disk](mac-disk-full.md), the watchdog can't save its count. When `record-not-saved` repeats with the same `process.pid`, and `afakt.server.state` is `silent` or `hangs`, the server hangs. If the server started again after the disk filled up, the watchdog doesn't know the new process, and the state is `down`. If the log is a file on the same full disk, those entries are missing too.

These cases escape it:

- **A server that hangs before its first answer** counts as `down`.
- **A damaged record** makes it forget the server's process. The state is then `down` until the server answers again.

## Handling

### What afakt does

If the caller can still read and the response head hasn't arrived, the supervisor sends a 504 with the code `server-hung`. An answer in progress ends incomplete. Once the server responds again, a later request opens a new connection.

Docker doesn't restart an unhealthy container. The script that updates the Docker server installs a newer release if there is one.

If a person runs `afakt-watchdog` again and again on a Mac, it has launchd [restart the service](../architecture/fdir/watchdog.md#restart-steps) `dev.afakt.server` at the third miss, at most once in an hour. At the second miss, it asks the server for [a stack dump](../architecture/fdir/watchdog.md#the-stack-dump), which says later why the server hung. There's none if the server can't run any code. If `--folder` isn't the folder of the server's database, the watchdog doesn't find the dump, and its log says `missing`. The restart comes anyway, and also if nobody reads the watchdog's log. On [a full disk](mac-disk-full.md), there's neither a dump nor a restart. afakt doesn't install that service yet. Without it, or with a server in a terminal, the check only fails with `restart the server` and the reason. The same happens before you sign in at the screen.

### What to do

**If the server uses the built-in Temporal, a restart loses all its agent launches and [their results](agent-result-lost.md).** Step 2 can save you the restart. Step 3 can already end the server.

In the Docker deployment, restart the container with `sudo docker compose -f /etc/afakt/server/compose.yaml restart server`. It uses a separate Temporal service. The agent launches stay.

These steps are for a server on a Mac or Linux outside the Docker deployment. Follow them on a full disk too, because the watchdog doesn't restart the server there.

1. Find the server's process number. On a Mac, `lsof -t -sTCP:LISTEN -i TCP:8080` prints it. On Linux, `ss -ltnp 'sport = :8080'` shows it as `pid`. If your server has another port, use that one.
2. Run `ps -o stat= -p PID`. If the answer starts with `T`, something stopped the process, and `kill -CONT PID` lets it go on. A small `t` on Linux means that a debugger stopped it, so end the debugger instead. If the server answers again, you're done. A stopped process doesn't write a dump either, so don't skip this step.
3. Ask it for a stack dump with `kill -QUIT PID`. A server that has a folder for its database writes the dump there and goes on running. On a Mac, that's by default `~/Library/Application Support/dev.afakt/run/`. Without such a folder, which is the default on Linux, the signal ends the server. Go then writes a dump to the log. Don't share that one, because it can have values from the server's memory. Go on with step 6.
4. Look in the folder for a `server-dump-*.txt` that changed in the last minute and isn't empty, and keep it for a bug report. The time in its name is when the server started. It says what each part of the server is doing, without values from its memory. If there's none after 10 seconds, the server can't write one.
5. End the server with `kill PID`. It can take a little over two minutes to renew and save a sign-in, so wait three minutes before you use `kill -9 PID`. If you cut that off, you may have to sign in again.
6. Start the server again. If it uses the built-in Temporal, also [restart the workers and repeat the runs](agent-result-lost.md#what-to-do) that you still want.

### Not built yet

The plan is that `afaktup` installs the server and the [watchdog](../architecture/fdir/watchdog.md) as services.
