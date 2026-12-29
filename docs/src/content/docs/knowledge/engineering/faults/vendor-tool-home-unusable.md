---
type: Fault
title: The server can't prepare a folder for a vendor's tool
description: The server can't make or write the temporary folder, or a file in it, that a check or renewal needs.
x-afakt-id: 01maykzj8de8xv2r07bhvq276g
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:24:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/secrets/creator_test.go#TestCreatorPreconditions"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorPrepare"
    shows: stand-in
  - test: "internal/adapter/outbound/vendortool/signins_test.go#TestPrepareSignIns"
    shows: stand-in
  - test: "internal/adapter/outbound/vendortool/tool_test.go#TestOutput"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [sign-in-not-renewed.md]
x-afakt-code:
  - file: internal/adapter/outbound/vendortool/homes.go
    names: [Make]
  - file: internal/adapter/outbound/vendortool/signins.go
    names: [PrepareSignIns]
  - file: internal/adapter/outbound/vendortool/tool.go
    names: [command, start, record]
  - file: internal/adapter/outbound/secretprovider/claudecode/check.go
    names: [Check, writeSettings]
  - file: internal/adapter/outbound/secretprovider/agylogin/agylogin.go
    names: [Refresh, writeSignIn]
  - file: internal/app/secrets/creator.go
    names: [Prepare, validateNew, refreshGrant]
---

# The server can't prepare a folder for a vendor's tool

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

For each check of a new secret, and each renewal of a sign-in, the server makes a temporary folder in `sign-ins`, beside its database. The vendor's program runs with that folder as its home. The server also writes down which process it started there, so that it can end it after a crash.

## Effect

Nobody can add a secret whose type needs a check, and the server can't renew an `agy` or Codex sign-in. Secrets that are there still work until their sign-in ends. Severity is 3, because a person has to repair the folder or the disk.

## Cause

Someone changes the rights on `sign-ins` or a folder above it, puts a file where a folder belongs, or [the disk fills up](mac-disk-full.md). A vendor's program can change its own home too. Probability is 2, a guess, as for a full disk.

Reproduced at `f4a7102c8` on Linux with a real server, a stand-in for the keychain, and a stand-in for `claude`:

- A `sign-ins` folder without write access, at a request.
- A file in place of `sign-ins`, when the server started.
- A data folder that other users could write to, when the server started.
- A home that the stand-in made read-only when it said its version.
- A file where the home's `work` folder goes, and a folder where the process record goes.

The last two also ran against the code that runs the tool alone. Nobody has tried a full disk, or a process that the system can't describe.

## Prevention

At its start, the server checks that no other user can change `sign-ins` or a folder above it.

## Detection

Each step fails with its own message:

- **The server can't make the folder:** `internal-error`, status 500, with `the server's log says what failed`. The log has `create secret: create home` or `prepare secret: create home`, with the path. `create homes root` means the folder `sign-ins` itself.
- **`sign-ins` was unusable when the server started:** `secret-store-unavailable`, status 503, with `the store failed, see the server's log`. The log has `the server can't create secrets` with the reason, at the start only. It isn't the keychain.
- **Another user could change a folder:** `secret-store-unavailable` with `another user could change its data folder`.
- **The tool's own folders:** `tool-failed`, with `could not prepare tool home`.
- **The record of the process:** `tool-failed`, with `could not record tool process`.
- **The settings of Claude:** `check-failed`, with `could not create a new folder for Claude's settings` or `could not write Claude's settings`.

`claude` runs twice: once to say its version, and once to check. A failure of the second run to start, to prepare its folders, or to record its process gets `check-failed`, with `the server couldn't check the value`. That message and the log don't say why, and the token isn't the problem.

In a renewal, the reason is in the log line [`sign-in-not-renewed`](sign-in-not-renewed.md#detection), such as `could not write agy's sign-in` or `could not write Codex's sign-in`. Nobody has triggered that one.

## Handling

### What afakt does

The server fails the request, and doesn't store a secret. The next request gets a new folder.

### What to do

Look in the server's log for the path. Check that the server's user owns `sign-ins`, that no other user can write to it or to a folder above it, and that the disk has space. Folders above it can belong to `root`, as `/Users` does. Repair only the one that's wrong. If the server started with the folder unusable, start it again after the repair, because it looks only at its start. With the built-in Temporal, save [the results of your agent launches](agent-result-lost.md) first. After `check-failed` with `the server couldn't check the value`, check these before you blame the token or the network.

### Not built yet

Nobody has decided whether a failure in the second run of `claude` should reach the answer and the log.
