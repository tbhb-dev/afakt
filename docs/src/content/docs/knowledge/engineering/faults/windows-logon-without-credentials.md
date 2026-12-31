---
type: Fault
title: The Windows logon has no credentials
description: The server runs in a logon without a credential set, such as one over a network, so it can't read or keep secrets.
x-afakt-id: 01mb53ncq3fz6a6yx76myewfj4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T03:55:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/secrets/internal/adapters/secretstore/osdrivers/windows/credentials_windows_internal_test.go#TestFailureKinds"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/modules/secrets/internal/adapters/secretstore/osdrivers/windows/wincred_windows.go
    names: [failure]
  - file: internal/modules/secrets/internal/adapters/secretstore/osdrivers/windows/credentials_windows.go
    names: [Status]
---

# The Windows logon has no credentials

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

On Windows, `afakt-server-next` without a key file keeps the values of secrets in the Credential Manager of its user. A logon over a network has no [credential set](https://learn.microsoft.com/en-us/windows/win32/api/wincred/nf-wincred-credreadw), so there is nothing to keep them in.

## Effect

The server starts, and can't create a secret or give one out. The values stay in the user's credential set, where another logon reads them. Severity is 2, because work with secrets stops until a person starts the server in another logon.

## Cause

Someone started the server in a logon over a network, such as over SSH. Probability is 2, a guess. This comes from reading the code and Microsoft's documentation. Nobody has started a server in such a logon.

## Prevention

None.

## Detection

A new secret fails with `secret-store-unavailable` and status 503, with the message `this server can't create secrets, because it has no store for them`. The server's log has `no secret store on this system`, followed by the Windows error, which should be `A specified logon session does not exist`. At its start, the log can have `secret recovery incomplete` with the same text.

## Handling

### What afakt does

The server starts anyway, and refuses each use of a value. It skips the cleanup of half-created secrets until a later start.

### What to do

Stop the server, which breaks off open requests. Then start it from a logon at the computer. Without one, give it a key file with `--secrets-key-file`. A key file starts an empty store of its own, so save the secrets again. The message names `AFAKT_SECRET_KEY_FILE`, but `afakt-server-next` reads `AFAKT_NEXT_SECRETS_KEY_FILE`.

### Not built yet

Nobody has decided how the message should tell this apart from a system without a store.
