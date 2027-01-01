---
type: Fault
title: The collector doesn't take telemetry
description: The records of a command's calls, or of the server's agent launches, don't arrive at the collector that a person has chosen.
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
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/support/telemetry/telemetry.go
    names: [New, Stop]
  - file: internal/cmd/afakt/afakt/afakt.go
    names: [record]
---

# The collector doesn't take telemetry

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 1 | 4 | 4 | Reproduced | Stand in |

If a person sets `OTEL_EXPORTER_OTLP_ENDPOINT`, `create` and `run` send [a record of each call and its duration](../architecture/observability/instrumentation.md#sending-to-a-collector) to that address. The collector there can be down, silent, or refuse the records.

`afakt-server-next` sends [records of each agent launch](../architecture/observability/instrumentation.md#agent-launches) to the same address. It can also end after it saves a launch and before it sends them.

## Effect

The records are gone, so somebody who looks for a slow or failed download at the collector doesn't find it. The command itself gives the same output and status as without a collector. It ends at most half a second later. Severity is 1.

With a launch, every span, log line, and duration that the server still holds goes with it. Both the launch and its result stay in the database.

## Cause

- The collector isn't running, or a firewall drops the connection.
- The address is wrong, or it's the port for HTTP instead of the one for gRPC.
- The collector is so slow that it doesn't answer within the last half second of the command.
- Something kills the command before it can send. A closed terminal does that to a `create` without `--repo`, and to a `run` once its workload has started. The durations go out only at the end, so none of them arrive.

People close terminals all the time, so probability is 4. That cause comes from reading the code. The committed tests reproduced a collector that's gone, never answers, or refuses, at `02a9f9a5d` with a local stand-in.

For a launch, the server keeps records in memory and sends them in the background. Durations wait the longest, by default up to 60 seconds. A crash, a forced stop, or a power cut before then takes them along, and so does an end of the server between saving a result and recording it. No test covers this cause, which comes from reading the code.

## Prevention

afakt doesn't prevent it, and doesn't check the collector before a command starts.

## Detection

None from `afakt`. The records are missing at the collector.

For a launch, none either. A trace with `agent_launch.accept` and no `agent_launch.end`, for a launch that has its result, can be a sign of it.

## Handling

### What afakt does

It sends each batch of spans once, and the durations once at the end of the command. After a failure, it drops them. It doesn't print an error, because the command itself isn't affected. An address that isn't an `http` or `https` URL turns the records off.

The server doesn't record a launch again after a restart. An address that isn't such a URL stops its start.

### What to do

Check that the collector listens for gRPC at the address, and that the address includes the port, such as 4317. `afakt` doesn't keep the lost records. A later `create` or `run` sends new ones when it has to ask a registry. Don't repeat a `run` only for its records, because its command then does everything a second time. Parts of an image that are already in the cache don't leave a record. If a download failed, the reason is also on standard error.

For a launch, read its result from the server. Don't submit it again only for its records, because the agent then runs a second time.

### Not built yet

The plan is to count the records that afakt drops, and a detector that reads the count.
