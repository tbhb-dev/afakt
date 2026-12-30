---
type: Fault
title: Adding a repository fails
description: The store returns an error when it adds a repository, and a second try is safe.
x-afakt-id: 01mb2g87vyf5xr5kapse8dxy8p
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T03:35:11Z"
x-afakt-fault-step: add-repository
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/store/sqlite/store_test.go#TestRepositories"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/store/projects/repository.go
    names: [AddRepository, insertRepository, add]
  - file: internal/adapter/outbound/store/projects/history.go
    names: [recordChange, insertRevision, insertMessage]
  - file: internal/adapter/outbound/store/dialect/dialect.go
    names: [Transaction]
---

# Adding a repository fails

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

The store can't finish when it adds a repository to a project. No route or command adds one yet.

## Effect

The caller gets an error, and the database doesn't keep the repository or any new connection, installation, or integration. The exception is a lost answer to the commit, where the database has them although the caller got an error. Severity is 1, because a second try shows which of the two happened.

## Cause

- **The database is busy or away.** Another program holds the SQLite database for more than 5 seconds, or PostgreSQL doesn't accept the connection. On PostgreSQL, an add also waits for another add to the same project, until the caller gives up.
- **The database refuses a history row or an event,** such as on a full disk.
- **Nobody knows whether the commit went through,** because the connection to the database ended while it ran.

A one-time test of the add on top of `6e6147c9e` reproduced a busy SQLite database, and a history row and an event that a trigger refused. Each add failed and didn't keep any record, and the next one worked. The other causes come from reading the code. Probability is 2, a guess.

## Prevention

None.

## Detection

The error of the add says which step failed:

- A busy SQLite database gives `begin transaction` and `database is locked (5) (SQLITE_BUSY)`.
- A refused history row gives `write revision`, and a refused event gives `write event`.
- A commit that failed, or whose answer got lost, gives `commit transaction`.

## Handling

### What afakt does

The add writes all its records, with their history and events, in one transaction. If a step fails, it rolls back and returns the error. It doesn't try again.

### What to do

Fix what the error names, and add the repository again. A second try is safe, also if nobody knows whether the first one went through, because it doesn't make a second copy of any record. It either adds the repository, or says `a project already has the repository`. If that project is yours, the first try worked, and you can find the repository by its forge's address and ID.

### Not built yet

Nobody has decided what a route or command shows for these errors, since none of them calls the add yet.
