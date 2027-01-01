---
type: Fault
title: The database and the keychain don't match
description: The server's database lists secrets whose values are gone, or the keychain has values that the database doesn't know.
x-afakt-id: 01mam1k3zffwdt88e7pckq76ce
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/secrets/service_test.go#TestRecover"
    shows: stand-in
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayRefuses"
    shows: stand-in
  - test: "internal/app/secrets/imagepull_test.go#TestGrantImagePullFails"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/service.go
    names: [Recover, sweep, grantHeld, GrantImagePull]
  - file: internal/app/llmprofiles/resolve.go
    names: [load]
  - file: internal/modules/secrets/internal/app/secret.go
    names: [Recover, sweep, grantHeld, GrantImagePull]
  - file: internal/modules/models/internal/app/llmprofile_resolve.go
    names: [load]
---

# The database and the keychain don't match

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

The server keeps the list of secrets in its database and their values in the keychain. Something can replace one without the other.

## Effect

Agents don't get the secrets that are missing on either side. Severity is 3, because a person has to create each one again.

## Cause

- **The database is new or older:** someone restored a backup, or moved [a damaged database](database-file-damaged.md) away.
- **The values are missing:** someone deleted them from the keychain, or moved the database to another Mac.

Reproduced at `8b067635d` with a real SQLite database and a stand-in for the keychain, in both directions. Probability is 2, a guess.

## Prevention

None.

## Detection

With a restored database, the server logs `kept a secret value without a record` at each start, for each value that it can't explain. With a new database, it logs nothing about the old values, because their names have the ID of the old one. It doesn't log a missing value either. That shows only when something uses the LLM profile:

- **`afakt workload create` or `run` with `--llm-profile`:** `profile-not-ready`, with `isn't ready: needs-rotation, secret-missing`. The API shows the same state and reason for the profile. An agent launch gives only the code.
- **A model request from a running workload:** `secret-missing`, with `its secret has no stored value`.

A new database has no LLM profiles either. Both then fail with `profile-not-found`, and the commands add `The afakt server has no LLM profile`.

If the token for afakt's private image has no value, a start from it with `create` or `run` fails with `image-token-missing`.

## Handling

### What afakt does

The server starts, and looks only at values whose names have the ID of its own database. It keeps the unknown ones, because they may belong to a newer copy of the database. It deletes a value only if its own audit log shows that a create stopped halfway. A secret without a value keeps its old state in the database. The private image is no exception. If the newest token has no value, the server never falls back to an older one, because a person may have stored the newest to replace it.

### What to do

If you have the database that fits the keychain, you can put it back. The server then no longer knows the secrets and LLM profiles that you created since. Stopping it breaks off open model requests. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Read the results that you need first.

Then stop the server, move `server.db` and any `server.db-journal` to another folder, and put the old database in their place. Keep the files that you moved, because afakt has no other copy.

Otherwise look at what the database still lists:

- If the database is new, it lists nothing. Create the secrets and the LLM profiles again.
- For a secret whose value the keychain lacks, create a secret with a new name. The old name gives `secret-exists`, because afakt can't delete a secret yet. If an LLM profile uses the old secret, point it to the new one, as for [a secret that the provider refuses](provider-refuses-secret.md#what-to-do). Running workloads use the new secret from their next model request.

Before you delete old values, find out which server each one belongs to. afakt can't restore a value that you delete.

1. Get the ID of each server's database. By default, that's:

   ```sh
   sqlite3 -readonly ~/Library/Application\ Support/dev.afakt/run/server.db \
     'SELECT id FROM deployments'
   ```

   For a server with `AFAKT_STORAGE_ASSETS`, the file is `run/server.db` in that folder. PostgreSQL stores the ID in another form. For a server with `--postgres-url`, compare the IDs of its secrets instead, which `GET /api/v1/secrets` returns.

2. Search for `afakt` in the Keychain Access app. The name of each value starts with `afakt/`, the ID of its database, and the ID of its secret, such as `afakt/deployment_01kd2y8m3zf5s9q7v4x6n0t1ab/secret_01kd2y9c5xe8t1r6w3z7m2q4hn/1`.

3. Keep each value with the ID of a database that a server still uses. The exception is a value from the warning in that server's log. A copy of a database has the same ID as the original. With a copy, first check that the secret isn't in the list that the other server returns for `GET /api/v1/secrets`.

4. Delete a value with any other ID only if you don't want its database back.

### Not built yet

The plan is that the server compares both at each start, and gives a secret without a value the state `missing`. `afakt secret rotate` then repairs it.
