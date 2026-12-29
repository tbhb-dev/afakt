---
type: Fault
title: The server uses another cache
description: The server downloads afakt's private image into a cache that the command doesn't read.
x-afakt-id: 01maq3ne6jfrrvc4mcec2y1bp3
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-25T17:23:33Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPrivateImageRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchPrivate]
---

# The server uses another cache

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

For [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image), the server downloads into the cache under its own `HOME`, and `create` or `run` reads the one under theirs. Those are different folders.

## Effect

The workload doesn't start from that image. Other images aren't affected. Severity is 2, because work stops until a person runs the command again with another setting.

## Cause

The server and the command run with different values of `HOME`, and the command still reaches the server, such as through a socket that the key `server.socket` names for both. With the default socket, a command with another `HOME` doesn't find the server at all. Somebody can also delete the cache between the download and the start. Probability is 1, because it takes a setting that nobody needs for ordinary use.

Reproduced at `5603c3700` on a Mac with a real server and command, a stand-in registry, and a command with a second `HOME` whose `server.socket` named the server's socket.

## Prevention

None. The server's answer has no path, so the command learns of it only when the image isn't there.

## Detection

`create` and `run` fail with `image-cache-differs`: `The server downloaded the image, but it isn't in this command's cache`, with that folder's name.

## Handling

### What afakt does

The command fails before a virtual machine starts. It doesn't ask the registry for the image itself. The server's download stays in its own cache.

### What to do

Run the command again with the same `HOME` as the server. The server can go on running.

Don't restart the server with the command's `HOME` instead. It would use another database there, and that one doesn't have your secrets and profiles. The built-in Temporal would also have [another history](agent-result-lost.md) there, without your agent launches.

### Not built yet

Nothing.
