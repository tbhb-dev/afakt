---
type: Fault
title: The server can't delete a vendor tool's folder
description: The server can't delete the temporary folder of a check or renewal, and it can still hold a sign-in.
x-afakt-id: 01maykzj8peddrqrc6vwp2ghc4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:24:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: not-cleaned-up
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 1
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/secrets/creator_test.go#TestCreatorPreconditions"
    shows: stand-in
  - test: "internal/adapter/outbound/vendortool/homes_test.go#TestHomesSweep"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vendortool/homes.go
    names: [Remove, Sweep, sweepProcess]
  - file: internal/app/secrets/creator.go
    names: [removeHome]
---

# The server can't delete a vendor tool's folder

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 1 | 1 | Reproduced | Stand in |

After a check of a new secret, or a renewal of a sign-in, the server deletes the temporary folder in `sign-ins`. It can't delete a file in a folder that it may not write to.

## Effect

The folder stays, with whatever the vendor's program wrote. In a renewal of an `agy` or Codex sign-in, it holds the whole sign-in. A check of a Claude token deletes its own settings file with the token, but a program can keep a copy. Only the server's user can open the folder. Severity is 1, because it's a leftover that only the server's user can open.

## Cause

A vendor's program changes the rights on a folder that it made, or one of its processes still writes there after 2 seconds. Nobody has seen either, so probability is 1, a guess.

Reproduced at `f4a7102c8` on Linux with a real server, a stand-in for the keychain, and a stand-in for `claude` that copied its settings into a folder without write access. The request succeeded, the copy stayed, and a new start couldn't delete it. Nobody has seen the real program do this.

## Prevention

None.

## Detection

Look for the warning `remove home` in the server's log. It has the file that the server couldn't delete, and the request succeeds or fails for its own reason. At each start, the server tries again. If the folder still can't go, it logs `cleanup of old sign-ins incomplete`.

Before it deletes the folder, the server also ends a vendor's program that it recorded and that still runs. From reading the code, a program goes on running if the server can't read its record.

## Handling

### What afakt does

The server tries for about 2 seconds, and then logs. It doesn't fail the request.

### What to do

Treat the folder like a token. It can have one in it. Make the folders in it writable with `chmod -R u+w`, and delete the `home-` folder in the path from the log. Stop the server first, so that you don't delete the folder of a check that runs. With the built-in Temporal, that can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Save the results that you need before you stop it. If someone else may have read the folder, [revoke the token](provider-refuses-secret.md#what-to-do).

### Not built yet

Nobody has decided whether the server should restore its rights before it deletes.
