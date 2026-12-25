---
type: Architecture
title: Adding an audit event
description: How a new part of afakt records an event, and what an API operation states about its audit in each branch. Also the tests that show the record.
x-afakt-id: 01mangd2pjeatsehcz48bp25j6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, audit, architecture]
sidebar: {label: Adding an event, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Adding an audit event

A new part of afakt shouldn't have to invent how to audit. This page has the steps for people and agents who build one. tbhb-dev/afakt#308 builds the first half, the statement for each API operation. The whole page is a proposal.

## Steps

1. **Does it need an event?** [What gets in](events.md#what-gets-in-and-what-doesnt) has the four rules. If none fits, state why, and you're done.
2. **Search the list for one that exists.** An action keeps its event when it comes from another place. A terminal in the editor is `workloads.exec` too, with `via` set to `editor`.
3. **Choose the kind** with the [four questions](writing.md#kind-of-a-new-event).
4. **Add a new event to the list,** as in the next section. [Audited events](events.md#by-area) also needs a row for it.
5. **The package under `internal/app` that decides calls the log.** Handlers, commands, and workflows never call it.
6. **State it** in the API operation, if there's one.
7. **Tests need a case for it.**

## List of events

`api/audit/v1/events.yaml` has every event:

```yaml
workloads.exec:
  description: Somebody starts a command in a workload.
  writer: server
  kind: act
  object: workload_exec
  details: WorkloadsExec
  outcome: WorkloadsExecOutcome
```

Only an `act` has an `outcome`. The order, the stages, and what happens without a record all follow from the [kind](writing.md#one-rule-for-each-branch), so the file doesn't repeat them.

The types for `details` and `outcome` are JSON Schemas beside it, like those of the [server's API](../../../../../../../../api/server/v1/secret.json). Each field needs a description and a limit on its length. From this file, the build makes:

- Go types for the events,
- a check of the records that somebody reads or exports,
- the contents of each record, for the API reference,
- what the [tests](#tests) expect.

The [fault catalog](../fdir/responses.md#the-fault-catalog) works the same way: code can't use a name that isn't in it.

**If a field could contain a secret or free text, leave it out.** Reviews look for that. [What never gets in](record.md#what-never-gets-in) is the list to compare with.

## The interface in Go

The interface has one function for each kind, and one for refusals:

```go
// Log writes audit records.
type Log interface {
	// Change adds the record to the caller's transaction.
	Change(ctx context.Context, tx Tx, event Change) error
	// HandOver returns once the record is on disk. Without a Permit, nobody gets anything.
	HandOver(ctx context.Context, event HandOver) (Permit, error)
	// Begin returns once the intent is on disk. Without an Intent, there's no effect.
	Begin(ctx context.Context, event Act) (Intent, error)
	// After never fails and never waits, because it has happened.
	After(ctx context.Context, event After)
	// Refuse never fails and never waits. It takes an event of any kind.
	Refuse(ctx context.Context, event Event, reason Reason)
}

// Done writes the outcome. It never fails and never waits.
func (i Intent) Done(ctx context.Context, outcome Outcome)
```

- **The wrong order doesn't compile.** An event of the kind `act` isn't an `After`.
- **The function with the effect takes the `Intent` or the `Permit`.** Whoever wants to start a command has to have one, and it comes from the log. The [permits](../fdir/responses.md#restrictions) of the fault manager follow the same idea.
- **Actor, trace ID, and the policy's decision come from the context.** The code that checked them put them there. A caller can't state an actor.
- **The policy check calls `Refuse`,** so other code only does that for a missing proof.
- **The supervisor has the same interface,** with its file in place of the database, and without `Change`.

## Statement of an API operation

**Each operation has `x-afakt-audit` in its OpenAPI specification.** It says for each [branch](writing.md#one-rule-for-each-branch) which event the server writes, or why there's none:

```yaml
post:
  operationId: createWorkloadExec
  x-afakt-audit:
    done: {event: workloads.exec}
    refused: {event: workloads.exec}
```

An ordinary read audits nothing when it works, but the refusal of one still has a record:

```yaml
get:
  operationId: listWorkloads
  x-afakt-audit:
    done: {none: It only shows names and states.}
    refused: {event: workloads.list}
```

These are all the branches. An operation has to state each one that it can take:

| Branch | The call | Which operations state it |
| --- | --- | --- |
| `done` | Did its work | All without a stream |
| `refused` | Got a no, because of a rule or a missing proof | All. One that everybody may call says so under `none` |
| `dry-run` | Only checked something | Those with `dry_run` |
| `cached` | Got from memory what would need a grant otherwise | Those that can load a secret |
| `start`, `end`, `reconnect` | Opened, closed, or opened a stream again | Those with a WebSocket or server-sent events, in place of `done` |

A stream that shows a command's output:

```yaml
get:
  operationId: readWorkloadExecLogs
  x-afakt-audit:
    start: {event: workloads.execs.read}
    end: {none: The record at the start is enough.}
    reconnect: {event: workloads.execs.read}
    refused: {event: workloads.execs.read}
```

- **A call with a mistake in it isn't a branch here,** because it [never has a record](writing.md#branches-that-do-nothing). That's also true for something that doesn't exist, or an old revision.
- **The statement has no order in it.** For `done`, `start`, and `reconnect`, the event's kind decides. An `end` is the outcome of an `act`. For `refused`, the record always comes second.
- **An operation that returns a secret's value** has an event of the kind `hand-over` for `done`. The test for the statements fails without it. No operation on `main` returns one.

The API reference shows the whole answer for each branch. The build puts it together:

| Question | From |
| --- | --- |
| Which records does a call write? | The statement |
| When, compared to the effect? | The event's kind, and the branch |
| What do they hold? | The event's types |
| What do they never hold? | The [common list](record.md#what-never-gets-in), and the closed list of fields |
| What happens if the server can't write a record? | The event's kind, and the branch |

**The statement covers everything under `/api/v1`.** Endpoints for afakt's own programs have none: `/healthz` and `/readyz`, the one for model requests, and the one for the records of supervisors.

### The operations on main

| Operation | `done` | Other branches | Writes today |
| --- | --- | --- | --- |
| `POST /secrets` | `secrets.create` | `dry-run`: none, it only checks | `created` |
| `GET /secrets`, `GET /secrets/{id}` | None: names and states | | |
| `POST /llm-profiles` | `llm-profiles.create` | | Nothing |
| `PATCH /llm-profiles/{ref}`, `DELETE /llm-profiles/{ref}` | `llm-profiles.update`, `llm-profiles.delete` | | Nothing |
| `GET /llm-profiles` | None: names and states | | |
| `GET /llm-profiles/{ref}` | `secrets.grant`, because it loads the secret | `cached`: none, the grant exists already | `granted`, only when it loads |
| `GET /server` | None: the state of the server | | |
| `GET /health` | None: the state of the server | `refused`: none, everybody may call it | |

- **All the others need `refused` too,** with the operation's own permission as the event. Today, the server refuses other users of the computer without a record.
- **`GET /llm-profiles/{ref}` never fails because of the log.** If the server can't write the grant, it doesn't load the secret. The answer then has the state `unavailable` with the reason `audit-unavailable`.
- **They have no OpenAPI specification yet.** Only the bodies of their requests and answers have schemas.

## Tests

**A statement alone doesn't prove anything.** These tests connect it to what the code does:

| Test | What it does | What it catches |
| --- | --- | --- |
| Statements | Compares the routes of the server with the statements, and the events in them with the list | An operation or a branch without a statement, an unknown event, a `none` without a reason |
| Writers | Looks for each event of the list in the code | An event that nobody writes |
| [One case for each branch](#a-case-for-a-branch) | Calls the operation with a log in memory | A branch that states an event and doesn't write it, or writes one that it doesn't state |
| The log fails | Calls it again with a log that refuses everything | An effect without its record, and a stop that waits for one |
| No secrets | Puts made-up secrets into every input, and looks for them in each record | A secret in the log |
| The store | Runs the same cases against SQLite and PostgreSQL | A record that somebody can change, or a broken chain |

For `secret_audit_events`, the store's contract in `internal/adapter/outbound/store/storetest` checks two of these points today: nobody can change an entry, and no column holds a value. The new store keeps these cases, and adds the ones for chains, which nobody has written yet.

### A case for a branch

A helper package, `audittest`, runs the cases. A case says how to call the operation, and how to see whether its effect happened:

```go
audittest.Run(t, audittest.Case{
	Operation: "createWorkloadExec",
	Branch:    audittest.Done,
	Call:      func(ctx context.Context) error { return service.Exec(ctx, request) },
	Happened:  func() bool { return guest.Started("true") },
})
```

`Run` calls it once for each row of this table. What it expects follows from the statement and the kind:

| The log | `change`, `hand-over`, `act` | `after` | A refusal | A branch without an event |
| --- | --- | --- | --- | --- |
| Works | The effect, with the event's records in their order | The effect, and then the record | No effect, and one record with `denied` | No record |
| Refuses everything | No effect, and the answer has `audit-unavailable` | The effect, and the log has a gap | The same answer as before, and the log has a gap | The same as before |
| Hangs | No effect | The effect, within its usual time | The same answer, within its usual time | The same as before |

A test for the statements fails if a branch has no case. That way, a new operation can't forget its refusals.
