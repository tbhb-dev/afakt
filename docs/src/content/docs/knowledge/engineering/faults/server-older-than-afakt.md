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
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/serverapi/client_internal_test.go#TestErrorAnswers"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/serverapi/client.go
    names: [decode, send]
  - file: internal/adapter/outbound/installation/installation.go
    names: [Clean, remove]
---

# The running server is older than afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

An update replaces the programs on the disk. A server that's running doesn't notice, and goes on with its old version. The commands are new by then. The reverse happens after someone goes back to an earlier version.

## Effect

A command fails if the two versions don't agree about a request or an answer. The server itself goes on working. Severity is 2, because the command can't work until someone starts the server again.

## Cause

Each update of a computer with a running server leads to this. Commands fail only if the update changed the API that they use, so probability is 3, a guess. An installed server also keeps its old version's folder, because `afaktup` [doesn't remove a version that runs](version-removed-while-running.md).

Reproduced at `00763aa28` with a stand-in for the server, which sent a field that `afakt` doesn't know, and an error page that it can't read. A real server kept answering after `current` led to another version. Only `afakt llm profile create` calls the server yet.

## Prevention

None. `afakt` doesn't compare the versions.

## Detection

The command says `server-error: The afakt server gave an answer with status 404 that this command can't read. The server's log can say why.` If the server is newer, the status can be 200. The advice is wrong, because the log has nothing about it.

`GET /api/v1/server` on the server's socket shows its version. `afakt version` shows the version of the commands.

## Handling

### What afakt does

The command fails and doesn't try again.

### What to do

Compare the two versions. If they differ, stop the server and start it again. Stopping it ends the jobs in the built-in Temporal and breaks off open model requests.

### Not built yet

Nobody has decided whether an update restarts the server, or whether the error should show both versions.
