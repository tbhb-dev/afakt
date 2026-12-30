---
type: Fault
title: Adding a repository fails
description: The forge module returns an error when it adds a repository, and a second try is safe.
x-afakt-id: 01mb2g87vyf5xr5kapse8dxy8p
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T13:06:47Z"
x-afakt-fault-step: add-repository
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/modules/forge/internal/store/store_test.go#TestSQLite"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/modules/forge/internal/app/repository.go
    names: [Add, add]
  - file: internal/modules/forge/internal/store/integration_repo.go
    names: [AddIntegration]
  - file: internal/modules/forge/internal/store/repository_repo.go
    names: [AddRepository]
  - file: internal/platform/events/record.go
    names: [RecordChange, insertRevision, insertMessage]
  - file: internal/platform/database/transaction.go
    names: [InTx]
---

# Adding a repository fails

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

The module `forge` can't finish when it adds a repository to a project. No route or command adds one yet.

## Effect

The caller gets an error, and the database doesn't keep the repository or a new integration. The exception is a lost answer to the commit, where the database has them although the caller got an error. Severity is 1, because a second try shows which of the two happened.

## Cause

- **The database is busy or away.** Another program holds the SQLite database for more than 5 seconds, or PostgreSQL doesn't accept the connection. On PostgreSQL, an add also waits for a save or another add that uses the same installation, until the caller gives up.
- **The database refuses a history row or an event,** such as on a full disk.
- **Nobody knows whether the commit went through,** because the connection to the database ended while it ran.
- **The projects can't say whether the project exists.** The add asks before its transaction, so it doesn't write anything.

The store's contract makes the outbox refuse the event of an integration and of a repository on SQLite. Each add fails and doesn't keep any record, and the next one works. The other causes come from reading the code. Probability is 2, a guess.

## Prevention

None.

## Detection

The error of the add says which step failed:

- A busy SQLite database gives `begin transaction` and `database is locked (5) (SQLITE_BUSY)`.
- A refused history row gives `write revision`, and a refused event gives `write event`.
- A commit that failed, or whose answer got lost, gives `commit transaction`.
- Projects that don't answer give `find project`.

## Handling

### What afakt does

The add writes the integration and the repository, with their history and events, in one transaction. If a step fails, it rolls back and returns the error. It doesn't try again.

### What to do

Fix what the error names, and add the repository again. A second try is safe, also if nobody knows whether the first one went through, because it doesn't make a second copy of any record. It either adds the repository, or says `a project already has the repository`. If that project is yours, the first try worked, and you can find the repository by its forge's address and ID.

### Not built yet

Nobody has decided what a route or command shows for these errors, since none of them calls the add yet.
