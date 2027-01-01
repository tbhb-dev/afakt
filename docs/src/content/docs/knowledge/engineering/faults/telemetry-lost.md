---
type: Fault
title: The collector doesn't take telemetry
description: The records of a command, the server or a worker don't arrive at the collector that a person has chosen.
x-afakt-id: 01manw0wmfe0evq6fe7mpepfsk
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T05:51:06Z"
x-afakt-fault-step: report
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/support/telemetry/telemetry_test.go#TestBrokenCollector"
    shows: stand-in
  - test: "internal/support/telemetry/telemetry_test.go#TestStopTogether"
    shows: stand-in
  - test: "internal/cmd/afakt/afakt/record_internal_test.go#TestSilentCollector"
    shows: stand-in
  - test: "cmd/afakt-worker-next/telemetry_test.go#TestWorkerWithBrokenCollector"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/support/telemetry/telemetry.go
    names: [New, Stop]
  - file: internal/cmd/afakt/afakt/afakt.go
    names: [record]
  - file: internal/platform/telemetry/telemetry.go
    names: [Start, Stop, report]
---

# The collector doesn't take telemetry

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 1 | 4 | 4 | Reproduced | Stand in |

If a person sets `OTEL_EXPORTER_OTLP_ENDPOINT`, `create` and `run` send [a record of each call and its duration](../architecture/observability/instrumentation.md#sending-to-a-collector) to that address. The collector there can be down, silent, or refuse the records.

`afakt-server-next` and `afakt-worker-next` read the same variable, and send their [log records](../architecture/observability/instrumentation.md#records-of-the-server-and-worker), and the [span and duration of each request](../architecture/observability/instrumentation.md#requests-of-the-server-and-worker), to it.

`afakt-server-next` also sends [records of each agent launch](../architecture/observability/instrumentation.md#agent-launches) to that address. The server can end after it saves a launch or its result and before it sends the record.

## Effect

The records are gone, so somebody who looks for a slow or failed download at the collector doesn't find it. The command itself gives the same output and status as without a collector. It ends at most half a second later. Severity is 1.

For the server and worker, a lost record leaves a gap at the collector. It doesn't mean that the request failed, or that it never arrived.

- A search for the trace ID of an answer doesn't find a span or a log record there. The completion line stays on standard error, unless it's at debug and `--log-level` isn't.
- afakt can't send a lost span again. Standard error still has the log records.
- Each send of the durations has the totals since the program started. A later send covers a lost one. The last send before a stop has no later one.

Requests get the same answers as without a collector. A stop waits at most five seconds for the last sends.

After the server stops, the launch and any saved result stay in the database. Any spans and logs still held by the server are lost.

## Cause

- The collector isn't running, or a firewall drops the connection.
- The address is wrong, or it's the port for HTTP instead of the one for gRPC.
- The collector is so slow that it doesn't answer within the last half second of the command.
- Something kills the command before it can send. A closed terminal does that to a `create` without `--repo`, and to a `run` once its workload has started. The durations go out only at the end, so none of them arrive.

People close terminals all the time, so probability is 4. That cause comes from reading the code. The committed tests reproduced a collector that's gone, never answers, or refuses, at `02a9f9a5d` with a local stand-in.

For a launch, the server keeps records in memory and sends them in the background. A crash, a forced stop, or a power cut before they're sent takes them along, and so does an end of the server between saving a result and recording it. No test covers this cause, which comes from reading the code.

## Prevention

afakt doesn't prevent it, and doesn't check the collector before a command starts.

## Detection

None from `afakt`. The records are missing at the collector. The server and worker write one warning to standard error at their first failed send, and none for later ones.

For a launch, none either. A trace with `agent_launch.accept` and no `agent_launch.end`, for a launch that has its result, can be a sign of it.

## Handling

### What afakt does

The server and worker send each batch once, and drop it after a failure. Their warning has the gRPC code, and leaves out the address and the text of the error. A span that ends while the exporter's queue is full never goes out, and afakt doesn't warn about it. By default, that queue holds 2048 spans.

A command sends each batch of spans once, and the durations once at the end of the command. After a failure, it drops them. It doesn't print an error, because the command itself isn't affected. An address that isn't an `http` or `https` URL turns the records off.

The server doesn't record a launch again after a restart. An address that isn't such a URL stops its start.

### What to do

For the server or worker, look for the warning and the completion line on its standard error. Then check the collector as below. A restart sends none of the lost records.

Check that the collector listens for gRPC at the address, and that the address includes the port, such as 4317. `afakt` doesn't keep the lost records. A later `create` or `run` sends new ones when it has to ask a registry. Don't repeat a `run` only for its records, because its command then does everything a second time. Parts of an image that are already in the cache don't leave a record. If a download failed, the reason is also on standard error.

For a launch, read its result from the server. Don't submit it again only for its records, because the agent then runs a second time.

### Not built yet

The plan is to count the records that afakt drops, and a detector that reads the count.
