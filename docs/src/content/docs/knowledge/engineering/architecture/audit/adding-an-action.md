---
type: Architecture
title: Adding an audited action
description: How a new part of afakt records an action, and how an API operation states which actions its calls record. Also the tests that show the record.
x-afakt-id: 01mangd2pjeatsehcz48bp25j6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:53:12Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:53:12Z"
tags: [afakt, audit, architecture]
sidebar: {label: Adding an action, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Adding an audited action

This page has the steps for people and agents who build a new part of afakt. On `main`, the generator for the API checks a part of the [statement for each API operation](#statement-of-an-api-operation). Everything else here is a proposal.

## Steps

1. **Does it need a record?** [What gets in](actions.md#what-gets-in-and-what-doesnt) has the four rules. If none fits, state why, and you're done.
2. **Search the list for one that exists.** An action keeps its name when it comes from another place. A terminal in the editor is `workloads.exec` too, with `via` set to `editor`.
3. **Choose the kind** with the [four questions](writing.md#kind-of-a-new-action).
4. **Add a new action to the list,** as in the next section. [Audited actions](actions.md#by-area) also needs a row for it.
5. **The code that decides calls the log.** For a refusal, that's the policy check. For everything else, it's the package under `internal/app`, also when a step of a workflow calls it. Handlers never do.
6. **State it** in the API operation, if there's one.
7. **Tests need a case for it.**

## List of actions

`api/audit/v1/actions.yaml` has every action:

```yaml
workloads.exec:
  description: Somebody starts a command in a workload.
  writer: server
  kind: act
  class: process_activity
  activity: {intent: launch, outcome: terminate}
  object: workload_exec
  details: WorkloadsExec
  outcome: WorkloadsExecOutcome
```

- **The [kind](writing.md#one-rule-for-each-branch)** decides about the order and the stages, so only an `act` has an `outcome`.
- **The [class](actions.md#classes) and the activity** come from the Open Cybersecurity Schema Framework (OCSF).
- **`details` and `outcome` are types.** JSON Schemas beside the list define them, like those of the [server's API](../../../../../../../../api/server/v1/secret.json). For each field, the schema has a description, a limit on its length, and its place in the record, which is a field of OCSF if one fits and `afakt.event_data` if none does.
- **What a guest or a command says goes into [`afakt.claims`](claims.md#in-the-record),** and never to another place.

afakt's [extension of OCSF](record.md#afakts-extension) is beside the list too, in `api/audit/v1/ocsf/`. From all this, the build makes the Go types, a check for each record, and the text for the API reference. As in the [fault catalog](../fdir/responses.md#the-fault-catalog), code can't use a name that isn't in it.

**A refusal doesn't need an entry here.** Its name is the missing permission, such as `workloads.list`, and it only has the common fields. It has no `details`. Its class is API Activity, except for a refused sign-in and for the supervisor's refusals, which have the [class](actions.md#classes) of their action.

**If a field could contain a secret or free text, leave it out.** Reviews look for that, and compare the fields with the list of [what never gets in](record.md#what-never-gets-in).

## The interface in Go

The interface has one function for each kind, and one for refusals:

```go
// Log writes audit records.
type Log interface {
	// Change adds the record to the caller's transaction.
	Change(ctx context.Context, tx Tx, action Change) error
	// HandOver returns once the record is on disk. Without a Permit, nobody gets anything.
	HandOver(ctx context.Context, action HandOver) (Permit, error)
	// Begin returns once the intent is on disk. Without an Intent, there's no effect.
	Begin(ctx context.Context, action Act) (Intent, error)
	// After never fails and never waits, because it has happened.
	After(ctx context.Context, action After)
	// Refuse never fails and never waits.
	Refuse(ctx context.Context, permission Permission, reason Reason, objects ...Object)
}

// Done writes the outcome. It never fails and never waits.
func (i Intent) Done(ctx context.Context, outcome Outcome)
```

- **The function with the effect takes the `Intent` or the `Permit`.** Whoever wants to start a command has to have one, and it comes from the log. The [permits](../fdir/responses.md#restrictions) of the fault manager follow the same idea.
- **The compiler finds some mistakes,** such as an `act` in `After`. Only the [tests](#tests) show that an effect waits.
- **Actor, trace ID, and the policy's decision come from the context.** The code that checked them put them there. A caller can't state an actor.
- **The supervisor has the same interface,** with its file in place of the database, and without `Change`.

## Statement of an API operation

**Each operation has `x-afakt-audit` in its OpenAPI specification.** It says which actions a call can record, in their order:

| Field | Meaning | Needed |
| --- | --- | --- |
| `permission` | What the caller needs, or `none` if everybody may call it. Also at an action that needs another one | Always |
| `records` | The actions that a call can record, each with its name in `action` | Always. An ordinary read has an empty list |
| `when` | The case in which a call records this action | If some calls work without it |
| `on_failure` | What the call does if the server can't record this action | If its [kind](writing.md#one-rule-for-each-branch) says something else |
| `why` | The reason, if a call works and doesn't write a record | If the list is empty, or each action in it has a `when` |

An ordinary read:

```yaml
get:
  operationId: listWorkloads
  x-afakt-audit:
    permission: workloads.list
    records: []
    why: It only shows names and states.
```

A new secret, where `main` also allows a dry run:

```yaml
post:
  operationId: createSecret
  x-afakt-audit:
    permission: secrets.create
    records:
      - action: secrets.create
        when: The call isn't a dry run.
    why: A dry run stores nothing.
```

A look at an LLM profile, also on `main`:

```yaml
get:
  operationId: getLLMProfile
  x-afakt-audit:
    permission: llm-profiles.view
    records:
      - action: secrets.grant
        when: The call starts loading the secret.
        on_failure: The profile, with the state `unavailable`.
    why: The secret is in memory, already loading, or can't load now.
```

Somebody confirms [another program](../workloads/network-ingress.md#a-new-program-on-the-port) on a published port, and a new port replaces the old one:

```yaml
post:
  operationId: confirmPublishedPort
  x-afakt-audit:
    permission: ports.publish
    records:
      - action: ports.publish
      - action: ports.unpublish
```

**What happens without a record depends on the kind.** For a `change`, a `hand-over`, or the intent of an `act`, the call stops with `audit-unavailable`, unless `on_failure` says otherwise. Earlier actions and their records stay. An `after` happens anyway, and the call goes on. In the last example, no new port opens without the first record, and the old one goes even without the second.

A statement leaves out what's the same for all operations:

- **A refusal has one record,** always with the name of the missing `permission`. It comes after the answer, and never holds it up.
- **Some calls [never have a record](writing.md#branches-that-do-nothing),** such as one with a mistake in it. Only a dry run is in the statement, because not every operation has one.
- **A stream is a call like any other.** The record comes at its start. For an `act`, the end is the outcome. A client that connects again makes a new call.
- **The API reference shows the kind and the types of an action** beside the statement.

An operation that returns a secret's value needs a `hand-over` without a `when`. No operation on `main` returns one.

**The statement covers everything under `/api/v1`.** Other endpoints have none, such as `/healthz`, GitHub's webhook, and the ones for afakt's own programs. On `main`, the generator for the API refuses an operation without a `records` list, and one with an empty list and no `why`. Other fields differ there: the whole statement has one `when` and one `on_failure`, and it says in `holds` and `never_holds` what a record contains. The [list of actions](actions.md) takes over those two, and `permission` is new.

## Tests

These tests connect a statement to what the code does:

| Test | What it does | What it catches |
| --- | --- | --- |
| Statements | Compares the server's routes with the statements, and the actions in them with the list | An operation without a statement, an unknown action, a missing `why` |
| Format | Makes a record of each action, one of each stage, and one refusal. Checks them against the pinned version of the OCSF schema, together with afakt's extension | A field that OCSF doesn't know, a missing one that a class needs, a claim in the wrong place |
| Writers | Looks for each action of the list in the code | An action that nobody records |
| Refusals | Calls every operation as somebody who may not | A refusal without a record or with another name, or one that waits |
| [Cases](#a-case) | Calls the operation with a log in memory | A difference between the stated actions and the recorded ones, and an effect without its record |
| No secrets | Puts made-up secrets into every input, and looks for them in each record | A secret in the log |
| The store | Runs the same cases against SQLite and PostgreSQL | A record that somebody can change, or a broken chain |

For `secret_audit_events`, the store's contract in `internal/adapter/outbound/store/storetest` checks two of these points today: nobody can change an entry, and no column holds a value.

### A case

A helper package, `audittest`, runs the cases. A case says how to call the operation, and for each action how to see its effect. That has to be the real one. This case looks into the guest, and ignores what the service returns:

```go
audittest.Run(t, audittest.Case{
	Operation: "createWorkloadExec",
	Call:      func(ctx context.Context) error { return service.Exec(ctx, request) },
	Effects: []audittest.Effect{
		{"workloads.exec", func() bool { return guest.Started("true") }},
	},
})
```

`Run` calls it once with a log that works. Then, for each action, it calls it twice more, with a log that fails or hangs from this record on:

| The log | `change`, `hand-over`, `act` | `after` |
| --- | --- | --- |
| Works | The effect, with the records in their order | The effect, and then the record |
| Fails | No effect, and the answer from `on_failure` or `audit-unavailable` | The effect, and the log has a gap |
| Hangs | No effect | The effect, within its usual time |

An operation with a `why` also needs a case without actions, which must not write a record. A test for the statements fails if a case is missing.
