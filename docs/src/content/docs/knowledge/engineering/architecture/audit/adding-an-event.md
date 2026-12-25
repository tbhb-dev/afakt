---
type: Architecture
title: Adding an audit event
description: How a new part of afakt records an event, and what an API operation states about its audit. Also the tests that show the record.
x-afakt-id: 01mangd2pjeatsehcz48bp25j6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:27:42Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:27:42Z"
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
3. **Choose the order** with the [three questions](writing.md#three-orders).
4. **A new event goes on the list,** as in the next section.
5. **The package under `internal/app` that decides calls the log.** Handlers, commands, and workflows never call it.
6. **State it** in the API operation, if there's one.
7. **Tests need a case for it.**
8. **Then add a row** to [Audited events](events.md#by-area).

## List of events

One file, `api/audit/v1/events.yaml`, has every event:

```yaml
workloads.exec:
  description: Somebody starts a command in a workload.
  writer: server
  order: record-first
  object: workload_exec
  details: WorkloadsExec
  outcome: WorkloadsExecOutcome
```

The types for `details` and `outcome` are JSON Schemas beside it, like those of the [server's API](../../../../../../../../api/server/v1/secret.json). Each field needs a description and a limit on its length. The build makes these from the file:

- a Go type for each event,
- the check of a record when somebody reads or exports it,
- the part of the API reference about the contents of each record.

The [fault catalog](../fdir/responses.md#the-fault-catalog) works the same way: code can't use a name that isn't in it.

**If somebody could put a secret or free text into a field, its description gives the reason for the field.** The review looks for that. [What never gets in](record.md#what-never-gets-in) is the list to compare with.

## The interface in Go

The interface has one function for each order:

```go
// Log writes audit records.
type Log interface {
	// Together adds the record to the caller's transaction.
	Together(ctx context.Context, tx Tx, event TogetherEvent) error
	// First returns when the intent is on disk. Without an Intent, there's no effect.
	First(ctx context.Context, event FirstEvent) (Intent, error)
	// After never fails and never waits, because the effect has happened.
	After(ctx context.Context, event AfterEvent)
}

// Done writes the outcome.
func (i Intent) Done(ctx context.Context, outcome Outcome)
```

- **The wrong order doesn't compile.** An event with the order Record first isn't an `AfterEvent`.
- **The function with the effect takes the `Intent`.** Whoever wants to start a command has to have one, and only `First` makes it. The [permits](../fdir/responses.md#restrictions) of the fault manager follow the same idea.
- **Actor, trace ID, and the policy's decision come from the context.** The code that checked them put them there. A caller can't state an actor.
- **The supervisor has the same interface,** with its file in place of the database.
- **The policy check writes each refusal,** so other code doesn't have to.

## Statement of an API operation

**Each operation has `x-afakt-audit` in its OpenAPI specification.** It lists the events, and says when the server writes each one. For most operations, that's one line:

```yaml
post:
  operationId: createWorkloadExec
  x-afakt-audit:
    events:
      - name: workloads.exec
        when: Before the command starts, and after it ends.
```

An operation that audits nothing gives the reason:

```yaml
get:
  operationId: listWorkloads
  x-afakt-audit:
    events: []
    reason: It only shows names and states.
```

The API reference then answers all questions about an operation's audit. The statement gives only the first of them, and the rest comes from the list of events:

| Question | From |
| --- | --- |
| Which records does a call write? | The statement |
| When, compared to the effect? | The event's order, and `when` |
| What do they hold? | The event's types |
| What do they never hold? | The [common list](record.md#what-never-gets-in), and the closed list of fields |
| What happens if the server can't write a record? | The event's order |

**Streams state it too.** For a WebSocket or server-sent events, `when` says whether the record comes at the start, at the end, or both.

**An operation that returns a secret's value** always has an event with the order Record first. That covers refused calls too. The test for the statements fails without it. No operation on `main` returns one.

### The operations on main

| Operation | Would state | Writes today |
| --- | --- | --- |
| `POST /secrets` | `secrets.create` | `created` |
| `POST /secrets?dry_run=true` | None: it only checks | |
| `GET /secrets`, `GET /secrets/{id}` | None: names and states | |
| `POST /llm-profiles` | `llm-profiles.create` | Nothing |
| `PATCH /llm-profiles/{ref}`, `DELETE /llm-profiles/{ref}` | `llm-profiles.update`, `llm-profiles.delete` | Nothing |
| `GET /llm-profiles` | None: names and states | |
| `GET /llm-profiles/{ref}` | `secrets.grant`, when it loads the secret | `granted` |
| `GET /server`, `GET /health`, `/healthz`, `/readyz` | None: the state of the server | |

They have no OpenAPI specification yet. Only the bodies of their requests and answers have schemas.

## Tests

**A statement alone doesn't prove anything.** These tests connect it to what the code does:

| Test | What it does | What it catches |
| --- | --- | --- |
| Statements | Compares the routes of the server with the statements, and the events in them with the list | An operation without a statement, an unknown event, an empty list without a reason |
| Writers | Looks for each event of the list in the code | An event that nobody writes |
| [One case for each operation](#a-case-for-an-operation) | Calls the operation with a log in memory | An operation that states an event and doesn't write it, or writes one that it doesn't state |
| The log fails | Calls it again with a log that refuses everything | An effect without its record, and a stop that waits for one |
| No secrets | Puts made-up secrets into every input, and looks for them in each record | A secret in the log |
| The store | Runs the same cases against SQLite and PostgreSQL | A record that somebody can change, or a broken chain |

The last two exist for `secret_audit_events` today, in `internal/adapter/outbound/store/storetest`.

### A case for an operation

A helper package, `audittest`, runs the cases. A case says how to call the operation, and how to see whether its effect happened:

```go
audittest.Run(t, audittest.Case{
	Operation: "createWorkloadExec",
	Call:      func(ctx context.Context) error { return service.Exec(ctx, request) },
	Happened:  func() bool { return guest.Started("true") },
})
```

`Run` calls it once for each row of this table, and compares the result with the event's order:

| The log | Together, and Record first | Effect first |
| --- | --- | --- |
| Works | The effect happened, after the record. The events are those of the statement | The effect happened, and then the record |
| Refuses everything | No effect, and the error `audit-unavailable` | The effect happened, and the log has a gap |
| Hangs | No effect | The effect happened within its usual time |

A test for the statements fails if an operation has no case. That way, a new operation can't forget it.
