---
type: Fault
title: The server isn't allowed to listen on an address
description: A setting has an address that the list of allowed addresses doesn't permit, so the server doesn't start.
x-afakt-id: 01mb2nz4edfgcarspke9ma1se9
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:15:00Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/config/config_test.go#TestServerBinds"
    shows: stand-in
  - test: "internal/bootstrap/server/server_internal_test.go#TestRunRefusesWildcard"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/config/binds.go
    names: [Validate, validateWeb, permits, allowed]
  - file: internal/bootstrap/server/server.go
    names: [run]
  - file: internal/platform/config/binds.go
    names: [Permits, assigned]
  - file: cmd/afakt-server-next/run.go
    names: [serve]
---

# The server isn't allowed to listen on an address

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

The server has no sign-in, so it listens only on addresses that [`unauthenticated_binds`](../../../manual/reference/commands/afakt/afakt.toml.5.md#the-server-table) permits. It checks `webhook_address`, the API's address, `web_addresses`, and the path of its socket before it starts anything.

## Effect

The server doesn't start, also if only the address for webhooks is the one that isn't permitted. Severity is 2, because a person has to change a setting, and no work or data is at risk.

## Cause

One of these settings:

- An address for all interfaces, such as `0.0.0.0`, or a public address. The server refuses both, even if the list names them.
- A private address that the list doesn't have. By default, it has the loopback addresses, Unix sockets, and `100.64.0.0/10`.
- A name instead of an IP address, such as `localhost`.
- A list without the entry for an address or a socket that the server needs. A list in a file or a variable replaces the default list.

Nobody has seen it in use, so probability is a guess. Reproduced at `abcd072b7` with the built server on Linux, with `webhook_address` set to `0.0.0.0`, a public address, and `localhost`. The API's address and `web_addresses` set to `0.0.0.0` stopped the start too.

## Prevention

None.

## Detection

The start fails with one line, and the server exits with status 1. For the address for webhooks, it has `unauthenticated-bind: server.webhook_address` and the address:

```text
error: failure: unauthenticated-bind: server.webhook_address "0.0.0.0"
```

For the other settings, it has `unauthenticated-bind: API`, `unauthenticated-bind: server.web_addresses`, or `unauthenticated-bind: socket`, followed by the value.

## Handling

### What afakt does

It stops before it opens the database or a port.

### What to do

1. Set the setting that the message names to an IP address that the server may listen on. For a proxy or tunnel on the same computer, set `webhook_address` to `127.0.0.1`.
2. To listen on a private address, add it to `unauthenticated_binds`, and keep the entries that you need. If the server has `AFAKT_SERVER_UNAUTHENTICATED_BINDS`, that variable replaces the list in the file, so change it instead.
3. Start the server again.

Don't try to open a public address. Put a proxy or tunnel in front of a permitted one, and pass on only what has to be public.

### Not built yet

Nothing.
