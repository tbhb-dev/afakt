---
type: Fault
title: The running server is older than afakt
description: After an update, the server keeps its old version until someone starts it again.
x-afakt-id: 01mamxr852e03tmsfbz53qqpd0
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: call-server
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/serverapi/client_internal_test.go#TestErrorAnswers"
    shows: stand-in
  - test: "internal/adapter/outbound/serverapi/version_internal_test.go#TestOtherVersion"
    shows: stand-in
  - test: "internal/cmd/afakt/afakt/afakt_test.go#TestOlderServer"
    shows: stand-in
  - test: "cmd/afakt-next/server_test.go#TestOtherVersionWorkloadRun"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
  can-cause: [agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/outbound/serverapi/client.go
    names: [decode, send]
  - file: internal/adapter/outbound/serverapi/version.go
    names: [otherVersion]
  - file: internal/adapter/outbound/installation/installation.go
    names: [Clean, remove]
  - file: internal/platform/cli/serverfailure/otherversion.go
    names: [ExplainVersion]
---

# The running server is older than afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

An update replaces the programs on the disk. A server that's running doesn't notice, and goes on with its old version. The commands are new by then. The reverse happens after someone goes back to an earlier version.

## Effect

A command fails if the two versions don't agree about a request or an answer. The server itself goes on working. The command can't work until someone starts the server again. With the built-in Temporal, that can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Severity is 4, because people lose that work.

## Cause

Each update of a computer with a running server leads to this. Commands fail only if the update changed the API that they use, so probability is 3, a guess. An installed server also keeps its old version's folder, because `afaktup` [doesn't remove a version that runs](version-removed-while-running.md).

Reproduced with `afakt` at `ec5cdd0fe` and a real server built at `34fcbfc18`, which had no routes for LLM profiles yet and answered with an error page that the command couldn't read. At `00763aa28`, a real server kept answering after `current` led to another version. Only `afakt llm profile create` calls the server yet, and `afakt workload create` and `run` with `--llm-profile` or with [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image).

## Prevention

None. An update doesn't restart the server.

## Detection

After an answer that another version can explain, `afakt` asks the server for its version. If the versions differ, the error says so. It has `is older than this afakt`, `is older than the running afakt server`, or `have different versions`:

- **`version-mismatch`:** `afakt` can't read the answer, for example because the server doesn't have the route.
- **`invalid-request`, `unknown-provider`, or `unknown-type`:** the server refused a field or a value, and an older one refuses those that it doesn't know. The sentence about the versions follows the server's own text.

```text
error: version-mismatch: The running afakt server (v0.1.0-dev.3839+34fcbfc) is older than this afakt (v0.1.0-dev.4343+ec5cdd0). Stop the server, which is process 3736020, and start it again: afakt server start
```

A build from source has the version `dev`, which has no order. The error then says only that the versions differ. If both are `dev`, it says nothing. A server from before December 24, 2026 has no route for its version. The error is then `server-error`, for an answer `that this command can't read`, and the log that it mentions doesn't help.

For `afakt-next workload run` at `34d3ee340`, a stand-in test returns `not-found` for the workload route and reports an older version. `run` prints the error and restart advice and exits with 125.

`GET /api/v1/server` on the server's socket shows its version. `afakt version` shows the version of the commands.

## Handling

### What afakt does

The command fails and doesn't send its request again. It waits up to 4 seconds for the server's version. While the versions differ and nothing fails, it says nothing.

### What to do

- **The server is older, or the error doesn't say which one is:** the server has to restart. This breaks off open model requests. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Read the results that you need first. A worker that started before the update also keeps its old version, and [may refuse a launch](worker-older-than-server.md). A restart of a worker ends what it runs. Before you stop anything, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Then stop the server and start it again with `afakt server start`, and restart such a worker after it. With the built-in Temporal, also follow [the steps after a restart](agent-result-lost.md#what-to-do). The error has its process number, except for a server in a container.
- **`afakt` is older:** update it.

Then run the command again. The server may have saved something the first time. In that case, the command now says that the name exists already.

### Not built yet

The plan for macOS is that a service runs the server, and that an update restarts it.
