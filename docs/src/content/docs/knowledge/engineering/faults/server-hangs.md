---
type: Fault
title: The server stops answering
description: The server's process runs, but it doesn't answer any request.
x-afakt-id: 01mamxr85dfvk9x91nmjp3apcj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:36:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestSilentServer"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestBlockedPreface"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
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
  - test: "internal/app/watchdog/watchdog_test.go#TestBusy"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestUnreadable"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestDamagedRecord"
    shows: stand-in
  - test: "internal/app/watchdog/watchdog_test.go#TestLookupTimeoutRestoresAndPersists"
    shows: stand-in
  - test: "internal/adapter/outbound/watchdogrecord/watchdogrecord_test.go#TestFailures"
    shows: stand-in
  - test: "internal/adapter/outbound/watchdogrecord/watchdogrecord_test.go#TestUnwritableFolder"
    shows: stand-in
  - test: "internal/adapter/outbound/serverprocess/serverprocess_test.go#TestAsk"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [server-port-taken.md, server-away-during-request.md, agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/health.go
    names: [ServeListener]
  - file: internal/support/health/health.go
    names: [Handler, Run]
  - file: internal/app/watchdog/watchdog.go
    names: [Run, requestDump, restart, look, recall]
  - file: internal/adapter/outbound/watchdogrecord/watchdogrecord.go
    names: [Lock, Load, Save]
  - file: internal/cmd/afakt-watchdog/afakt-watchdog/afaktwatchdog.go
    names: [Main]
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
| [afakt](../../../../../systems/afakt.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

This isn't a [crash](server-crash.md), which ends the process. The process is still there, and the service manager doesn't notice anything.

## Effect

The API and model requests fail until the server resumes or someone restarts it. A new server can't start beside it, because the old one still has the database and the port. If a server with the built-in Temporal has to restart, that can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Severity is 4 because people lose that work. If a run of `afakt-watchdog` fails, a hang goes on for longer. In the other direction, a reply of the wrong form can get a server restarted although it doesn't hang. For what each failure does to the limit of one restart an hour, see [what afakt does](#what-afakt-does).

The harness can keep retrying before it shows the error. In one trial, Claude Code 2.1.352 took 8 minutes and 31 seconds to end its turn against a stand-in that returned a 504 every 30 seconds.

Before the supervisor checked for silence, a test at `00763aa28` paused the server's own code for 10 minutes. Claude Code 2.1.330 sent its requests through the supervisor's proxy, with stand-ins for the provider, the keychain, and the guest-supervisor connection.

- **A request that waits for its answer** ended after 6 minutes, because the program has a limit of its own. After that, it sends the request again, as with [a provider that doesn't answer](provider-unreachable.md). That can take more than an hour.
- **An answer that had begun** ended after 5 minutes without a new piece.

Claude Code displayed a retry message. Agents that still had attempts left could resume when the server did.

## Cause

A bug such as two parts that wait for each other, a debugger, or a computer without free memory. Nobody has seen a server hang, so probability is 2, a guess. Reproduced at `857270600` by stopping a real server with `kill -STOP`, and with a stand-in that accepts connections and never answers.

The watchdog has failures of its own. Its folder can become unreadable or full.

A service manager can refuse a request. It can also be too slow, because a run allows it 10 seconds for a stack dump and 40 seconds for a restart. The 40 seconds include the question which process the service runs. On Linux and Windows, afakt has no way to ask yet.

A reply of the wrong form is one with a status other than 200, or without JSON that has a process number above 0 in its first 4 KiB. afakt's server doesn't send such a reply. Either another program has the port, or something broke the server.

Reproduced at `f4a7102c8` on Linux with the real `afakt-watchdog`, temporary folders, and a stand-in for the server. The trial took away access to the lock and the record, held the lock from another process, damaged the record, and made the folder read-only. Linux has no driver for the service manager, so it refused each dump and restart. The stand-in also sent status 503, a reply without a process number, and HTML. A slow service manager needed a test with the real record and a stand-in that ran out of time. Nobody has tried `launchd`, a disk that doesn't answer, or a restart that happened after the watchdog gave up.

## Prevention

The HTTP API has a 5-second read and write limit, so a slow API client can't hold the server.

## Detection

When an agent's program gives up, it shows `server-hung: the afakt server isn't answering model requests`. `afakt llm profile create` fails after 10 seconds with `server-timeout: The afakt server took too long to answer`. `workload create` and `run` with `--llm-profile` fail this way after 45 seconds.

A named worker waits 20 seconds for the answer to a report, and then logs `worker report failed` with `The afakt server took too long to answer`. It goes on running and tries again ten seconds after each failure. Once the server goes on, the next report gets through.

The supervisor writes an unresolved `server-hangs` fault for each request that fails because its connection timed out, up to the [connection log's size limit](../../../manual/reference/commands/afakt/afakt-workload.1.md#files). A connection times out after about 30 seconds without incoming bytes or after a write stalls for 30 seconds. Pending requests on that connection fail together, including uploads that had yet to start. A later attempt can open a new connection and has its own timeout. The check can miss a stuck request handler when the server still answers HTTP/2 pings.

`afakt server healthcheck` fails after 4 seconds without a reply. In the Docker deployment, the container becomes `unhealthy`.

The program `afakt-watchdog` notices this, but it isn't in a release or a service yet, so a person has to start it. Each run asks `/healthz` once. After the third miss in a row, it logs `server-hung` with the name of the server's stack dump. Less than an hour after a restart, it logs only `server-hangs`. Checks more than 45 seconds apart don't count as in a row. If it can't restart the server, it reports `failure: restart the server` and the reason. For a process that a signal or debugger stopped, it logs `server-paused` instead.

When the watchdog's own run fails, look for these:

- `failure: create the lock` or `failure: lock: open`, with a path: it couldn't take its lock. The exit status is 1.
- `failure: read the record`, with a path: it couldn't read its record. The exit status is 1.
- `the record is damaged, so this check starts a new one`: the run goes on.
- `couldn't save the record`, and then `failure: write the record`.
- `couldn't ask the server for a stack dump`, with the reason. On Linux, that's `afakt can't control a service here yet`. A slow service manager shows `signal: killed`.
- `failure: restart the server`, with the reason.
- `the check didn't end within`, after a minute. Nobody has triggered this one.

A reply of the wrong form has no message of its own. The log says only `server-silent`, as for no reply at all, and only for the first one. After the second in a row, it has a line about the stack dump. If the server never sent a right one before, it says `server-down`.

While another run has the lock, a run exits with status 0 without output.

On [a full disk](mac-disk-full.md), the watchdog can't save its count. When `record-not-saved` repeats with the same `process.pid`, and `afakt.server.state` is `silent` or `hangs`, the server hangs. If the server started again after the disk filled up, the watchdog doesn't know the new process, and the state is `down`. If the log is a file on the same full disk, those entries are missing too.

These cases escape it:

- **A server that hangs before its first answer** counts as `down`.
- **A damaged record** makes it forget the server's process. The state is then `down` until the server answers again. It also waits an hour before a restart, as if one had happened at that moment.
- **A server that never gave a reply of the right form** counts as `down` too.

## Handling

### What afakt does

If the caller can still read and the response head hasn't arrived, the supervisor sends a 504 with the code `server-hung`. An answer in progress ends incomplete. Once the server responds again, a later request opens a new connection.

Docker doesn't restart an unhealthy container. The script that updates the Docker server installs a newer release if there is one.

If a person runs `afakt-watchdog` again and again on a Mac, it has launchd [restart the service](../architecture/fdir/watchdog.md#restart-steps) `dev.afakt.server` at the third miss, at most once in an hour. At the second miss, it asks the server for [a stack dump](../architecture/fdir/watchdog.md#the-stack-dump), which says later why the server hung. There's none if the server can't run any code. If `--folder` isn't the folder of the server's database, the watchdog doesn't find the dump, and its log says `missing`. The restart comes anyway, and also if nobody reads the watchdog's log. On [a full disk](mac-disk-full.md), there's neither a dump nor a restart. afakt doesn't install that service yet. Without it, or with a server in a terminal, the check only fails with `restart the server` and the reason. The same happens before you sign in at the screen.

The table shows how each failure affects the count of three misses and the limit of one restart an hour. In `watchdog.json`, in the folder that `--folder` names, `misses` has the count, and `restarted_at` has the time from which the hour runs.

| What goes wrong | Misses | The hour |
| --- | --- | --- |
| It can't take its lock | The run doesn't ask the server, so the count doesn't change | Doesn't count |
| Another run has the lock | The count doesn't change | Doesn't count |
| It can't read its record | The run doesn't ask the server, so the count doesn't change | Doesn't count. The record stays as before |
| Damaged record | Starts again at 0 | Counts from this run on, without any restart |
| It can't save its record | The watchdog loses the new count | Doesn't count, because there's no restart |
| No stack dump | Counts as usual | Doesn't count. The restart comes anyway |
| The service manager doesn't say which process the service runs, or says another one | Stays at 3 | Doesn't count |
| The restart itself fails or takes too long | Starts again at 0 | **Counts,** although nobody knows if the server restarted |
| A reply of the wrong form | Counts, if an earlier reply was right | Counts only if it leads to a restart |

One exception comes from reading the code. If the service manager fails to name the process, and the watchdog then can't save its record a second time, the record still says `restarted`, and the hour counts.

Checks more than 45 seconds apart don't count as in a row, and a longer run of failures starts the count again. That can happen if the service manager takes its whole 40 seconds and the next check comes late. In the test, the next miss counted as the first one, so the restart needed two more.

### What to do

**If the server uses the built-in Temporal, a restart can end a running agent launch.** Without a folder for data, it also [loses all launches and their results](agent-result-lost.md). Step 2 can save you the restart. Step 3 can already end the server.

In the Docker deployment, restart the container with `sudo docker compose -f /etc/afakt/server/compose.yaml restart server`. It uses a separate Temporal service. The agent launches stay.

**If the watchdog can't take its lock, or can't read or save its record,** make the folder and both files in it, `watchdog.json` and `watchdog.json.lock`, readable and writable for the user who runs it. `ls -l` shows who owns them. Don't delete `watchdog.json`. It's the only note of the last restart, and without it the watchdog can restart the server twice within an hour. A damaged record replaces itself.

**If the log says `server-silent` but the server seems to work,** ask it yourself with `curl -i http://127.0.0.1:8080/healthz`, with your own address. A working server sends status 200 and its process number in `pid`. Anything else comes from another program on that port, or means that something broke the server.

These steps are for a server on a Mac or Linux outside the Docker deployment. Follow them on a full disk too, because the watchdog doesn't restart the server there.

1. Find the server's process number. On a Mac, `lsof -t -sTCP:LISTEN -i TCP:8080` prints it. On Linux, `ss -ltnp 'sport = :8080'` shows it as `pid`. If your server has another port, use that one.
2. Run `ps -o stat= -p PID`. If the answer starts with `T`, something stopped the process, and `kill -CONT PID` lets it go on. A small `t` on Linux means that a debugger stopped it, so end the debugger instead. If the server answers again, you're done. A stopped process doesn't write a dump either, so don't skip this step.
3. Ask it for a stack dump with `kill -QUIT PID`. A server that has a folder for its database writes the dump there and goes on running. By default, that's `~/Library/Application Support/dev.afakt/run/` on a Mac and `~/.local/state/afakt/` on Linux. With PostgreSQL and no folder, the signal ends the server. Go then writes a dump to the log. Don't share that one, because it can have values from the server's memory. Go on with step 6.
4. Look in the folder for a `server-dump-*.txt` that changed in the last minute and isn't empty, and keep it for a bug report. The time in its name is when the server started. It says what each part of the server is doing, without values from its memory. If there's none after 10 seconds, the server can't write one.
5. End the server with `kill PID`. It can take a little over two minutes to renew and save a sign-in, so wait three minutes before you use `kill -9 PID`. If you cut that off, you may have to sign in again.
6. Start the server again. If it uses the built-in Temporal, also follow [the steps after a restart](agent-result-lost.md#what-to-do) for its launches and workers.

### Not built yet

The plan is that `afaktup` installs the server and the [watchdog](../architecture/fdir/watchdog.md) as services. Nobody has decided whether the log should say that a reply had the wrong form, or whether a slow service manager should keep the count of misses.

With [brokered credentials](../../terms/brokered-credential.md), the design has a hung server affect a running workload in these ways. For now, only the [new programs of RFC-0018](../../rfcs/0018-module-layout/index.md) have a workload proxy that adds one.

- **Model requests fail,** and so do signatures, which come in a later step. The server does both.
- **A request that matches an entry of `credentials` still works** if the proxy has its value, because the proxy calls the site itself.
- **A DNS answer that the proxy has** serves new connections for [up to 5 minutes after it expires](../../rfcs/0019-workload-trust-boundary/processes.md#name-lookups), once the server has a resolver, which comes in a later step.
- **In the first version, that has no time limit.** The step for renewal and withdrawal adds [one of 5 minutes](../../rfcs/0019-workload-trust-boundary/credentials.md#while-the-server-is-away) (proposed). The 5 minutes start when the supervisor-server connection breaks or stops answering HTTP/2's `PING`. Then the supervisor tells the proxy to forget the values. That ends the running requests, and new matching ones get `503`.
- **A new workload doesn't start.**
