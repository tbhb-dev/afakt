---
type: Fault
title: A command refuses the server's socket
description: A command sends nothing to the afakt server, because its socket or its process belongs to another user.
x-afakt-id: 01may2jafwf7nbwgk2586136yb
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T10:20:03Z"
x-afakt-fault-step: call-server
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/serverapi/client_internal_test.go#TestSocketPath"
    shows: stand-in
  - test: "internal/adapter/outbound/serverapi/client_internal_test.go#TestPeer"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/command-line-tool.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/serverapi/client.go
    names: [connect, untrusted]
---

# A command refuses the server's socket

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Command-line tool](../../../../../systems/command-line-tool.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

Some commands need the afakt server, such as `afakt llm profile create`, and `create` or `run` with [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image). They only talk to a server that runs as the same user, because a request can contain a secret.

## Effect

The command does nothing. The server and running workloads aren't affected. Severity is 2, because work stops until a person corrects the setting or starts another server.

## Cause

- The server runs as another user.
- The key `server.socket` has a relative path, or the path of a link or a file that isn't a socket.
- Another user put a socket of their own at that path.

Probability is 1, a guess, because the default socket is in the home folder of the user. Reproduced at `f97e62200` on a Mac with the committed tests, whose server is a stand-in.

## Prevention

None.

## Detection

The command fails with `server-not-trusted`, and `afakt doesn't use the socket` with its path and one of these reasons:

- `the path isn't absolute`
- `it's a link or isn't a socket`
- `it belongs to another user`
- `the server there doesn't run as your user`. The reason is the same if afakt can't find out whose process that is

The error is `server-unreachable` instead if there's no path, if nothing is there, if no server listens, or if the command may not look into the folder. A Mac's default folder of another user is such a case.

## Handling

### What afakt does

The command checks the path and the owner of the socket before it connects. Then it asks the system which user runs the process at the other end, because somebody can replace the socket after the first check. If that's another user, it closes the connection and hasn't sent anything.

### What to do

1. Look at the path in the message. If it isn't your server's, correct [`server.socket`](../../../manual/reference/commands/afakt/afakt.toml.5.md) in your configuration, or remove the key on a Mac, which has a default. On Linux, there's no socket without the key.
2. If the server runs as another user, run the command as that user, or start a server of your own. Beside another server, it needs its own port and `server.socket`.
3. If you don't know who made the socket, find out first: `ls -l` shows the owner. If it's yours and no server uses it, it's [a socket that a server left behind](socket-left-behind.md#what-to-do).

### Not built yet

The plan has [access for a system group](../architecture/secrets/access.md) where the server runs as a user of its own.
