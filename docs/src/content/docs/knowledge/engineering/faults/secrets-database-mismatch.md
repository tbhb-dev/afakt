---
type: Fault
title: The database and the keychain don't match
description: The server's database lists secrets whose values are gone, or the keychain has values that the database doesn't know.
x-afakt-id: 01mam1k3zffwdt88e7pckq76ce
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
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
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/service.go
    names: [Recover, sweep, grantGateway]
  - file: internal/app/llmprofiles/resolve.go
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
- **A second server uses the same keychain:** someone started one with a folder of its own, such as for a test. Its database lacks the first server's secrets, but it looks for them under the same names.
- **The values are missing:** someone deleted them from the keychain, or moved the database to another Mac.

Reproduced at `8b067635d` with a real SQLite database and a stand-in for the keychain, in both directions. At `00763aa28`, a second `afakt server start` on Linux warned about each value of the first one, with a stand-in for the keychain. Probability is 2, a guess.

## Prevention

None.

## Detection

At each start, the server logs `kept a secret value without a record` for each value that it can't explain. It doesn't log a missing value. That shows only when an agent sends a model request:

- `secret-missing`, with `its secret has no stored value`
- `profile-not-found`, because a new database has no LLM profiles either

## Handling

### What afakt does

The server starts and keeps unknown values, because they may belong to a newer copy of the database. It deletes a value only if its own audit log shows that a create stopped halfway. A secret without a value keeps its old state in the database.

### What to do

If you have the database that fits the keychain, stop the server and put it back.

Otherwise look at what the database still lists:

- If the database is new, it lists nothing. Create the secrets and the LLM profiles again.
- For a secret whose value the keychain lacks, use new names. Create the secret and its LLM profile again, and use the new profile. Old names give `secret-exists` and `profile-exists`, because afakt can't delete either yet.

**Don't delete a value only because the log names it.** It can belong to another server of yours that still uses it, and nothing brings it back. The names of all values start with `afakt/default/`, whichever server wrote them.

To find out whether you can delete one:

1. Start the server of each database that you still have, one after the other.
2. Ask each for its list of secrets, with `GET /api/v1/secrets` over its socket.
3. Compare the IDs. An ID starts with `secret_`, and it's part of the value's name in the Keychain Access app.

If every server answered with status 200 and a list, and you're sure that these are all your databases, you can delete a value whose ID is in none of the lists. Otherwise keep it.

### Not built yet

The plan is that the server compares both at each start, and gives a secret without a value the state `missing`. `afakt secret rotate` then repairs it. The design also gives each database its own name in the keychain.
