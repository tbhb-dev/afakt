---
type: Architecture
title: Audit record
description: The fields of an audit record, who its actor can be, how an intent and its outcome belong together, what never gets in, and why the format is afakt's own.
x-afakt-id: 01mang7tb8e57v6177q1fcf43y
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:24:50Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:24:50Z"
tags: [afakt, audit, architecture]
sidebar: {label: The record, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The audit record

An audit record is one line of JSON. It says who did what to which object, and whether a rule allowed it. This page is for people and agents who write records or read them. The whole page is a proposal.

## An example

An agent's program connects to a site. The supervisor writes this before it connects (with line breaks added here):

```json
{
  "format": 1,
  "id": "audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab",
  "chain_id": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
  "sequence": 17,
  "previous_hash": "9b0f…c41e",
  "occurred_at": "2026-12-25T02:14:07.318204Z",
  "event": "network.connect",
  "stage": "intent",
  "actor": {
    "type": "launch",
    "id": "agent_launch_01kd2y7b0hn3v8q5t2c6z4k9sf",
    "agent_id": "agent_01kd1m4t9ye2w7r5x3b8n6v0qh",
    "workload_id": "workload_01kd2y7a6fj1d4s8g3m9p5c2rt",
    "proof": "supervisor"
  },
  "object": {"type": "endpoint", "id": "api.github.com:443"},
  "decision": {
    "result": "allowed",
    "policy_ids": ["row-github"],
    "policy_version": 42,
    "entities_revision": 1893
  },
  "details": {"protocol": "tcp", "ip": "203.0.113.7"},
  "claims": {"process_path": "/usr/bin/gh"},
  "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736"
}
```

When the connection closes, a second record follows:

```json
{
  "format": 1,
  "id": "audit_record_01kd2y9r7tb4x1n6e8h2m5w3jc",
  "chain_id": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
  "sequence": 23,
  "previous_hash": "51d7…08aa",
  "occurred_at": "2026-12-25T02:14:52.007611Z",
  "event": "network.connect",
  "stage": "outcome",
  "intent_id": "audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab",
  "outcome": {
    "result": "succeeded",
    "reason": "closed-by-guest",
    "bytes_sent": 48211,
    "bytes_received": 90344,
    "duration_ms": 44689
  }
}
```

## Fields

| Field | Meaning |
| --- | --- |
| `format` | The version of the fields in this table |
| `id` | The record's own ID |
| `chain_id`, `sequence`, `previous_hash` | Its place in the [chain](integrity.md#the-chain) of its writer |
| `occurred_at` | The time on the writer's clock. The database also has the time when the server got the record |
| `event` | What it's about, from the [list of events](events.md) |
| `stage` | `intent`, `outcome`, or `complete`. See [Intent and outcome](#intent-and-outcome) |
| `intent_id` | In an outcome: the record that it belongs to |
| `actor` | [Who](#the-actor) |
| `object` | The type and ID of what somebody acts on. A changed object also has both revisions |
| `decision` | [Allowed or denied](#the-decision), and by which rule |
| `grant_id` | The grant of a credential that this action uses |
| `cause_id` | The record that led to this one, if the actor didn't start it alone |
| `details` | More fields, which the event defines |
| `claims` | What a guest or a command [says about itself](#claims) |
| `outcome` | In an outcome or a complete record: how it ended |
| `trace_id` | The [trace](../observability/index.md) of the request |

**An event has the name of the action that the policy decides about.** The permission for running a command is `workloads.exec`, and so is the event. That way, nobody has to learn two lists. The supervisor's actions in Cedar's namespace [`Net`](../workloads/network-policies.md#actions-and-resources) become `network.connect`, `network.resolve`, and so on.

**A name says what somebody wanted, and not what happened.** `network.connect` with `denied` is a connection that never opened.

## The actor

**The actor is who asked, as afakt has checked it.** Nobody can state their own actor.

| Type | Who | `proof`: how afakt knows |
| --- | --- | --- |
| `person` | Somebody who signed in. Until there's a sign-in, the user of the server's own computer | `session`, `token`, or `socket-user` |
| `launch` | An agent's run. The record also has the agent and the workload | `supervisor`: the connection and the server's own records |
| `workload` | A workload while no launch runs | The same |
| `worker`, `supervisor` | One of afakt's programs on another computer, for its own work | `certificate` |
| `server` | A part of the server that acts by itself, such as a refresh on a timer. `part` names it | `own-process` |
| `unknown` | Somebody without a valid proof. Only in a refusal | `none` |

- **A person's record also has the session,** which is the sign-in in the dashboard, or the token. `via` says how they came: `command`, `web`, `api`, or `editor`.
- **All programs in a workload count as one actor,** the launch. Agents that an agent starts inside its workload do too. [Workload identity](../workloads/identity.md#from-the-workload-to-the-server) has the reason.
- **The authority behind a launch is in the launch's own first record.** Its actor is whoever asked for the launch, such as a person or another launch. `afakt audit view` follows these records until it gets to a person.
- **Something that the server does because of an earlier record has a `cause_id`.** The third violation of a workload is the cause of its quarantine, for example.

**An agent outside a workload still looks like the person.** Both use the same user on the same computer, and the socket can only check the user. The `afakt` command says when it finds the variables that agents set, such as `CLAUDECODE`. That's a claim, because a program can remove them. To tell the two apart, afakt needs a sign-in with something that agents don't have.

## The decision

| Field | Meaning |
| --- | --- |
| `result` | `allowed` or `denied` |
| `policy_ids` | The rules that decided, as Cedar names them |
| `policy_version`, `entities_revision` | Which rules, and which data about users, agents, and workloads |
| `reason` | A code, if no rule decided: `built-in-deny-list`, `no-permit`, `evaluation-error`, `circuit-breaker`, `quarantined`, `not-signed-in` |
| `approved_by` | The record of a person's approval, if the action needed one |

**The server keeps the text of each version of the rules** for as long as a record refers to it. An ID alone would soon mean nothing.

## Intent and outcome

An effect outside the database can fail, or nobody may learn how it ended. One record can't cover that, because nobody changes it later. For that reason, such an action has two:

1. **The intent** comes before the effect. It says that afakt allowed this, and that it's about to happen.
2. **The outcome** comes afterward, with the intent's ID. Its result is `succeeded`, `failed`, `interrupted`, or `unknown`.

An intent alone never proves that something happened. If the writer crashes before the outcome, the server later adds one with `unknown`. An action inside the database has one record with the stage `complete`, and so does a refusal.

**A step that runs twice writes one record.** A workflow's activity can start again after a crash. To prevent a second record, the workflow picks the ID. The second try then finds the first one's record. If the contents differ, the server refuses it, and reports a fault.

## Claims

**A guest can lie, so nothing from it counts as a fact.** The path of a process, its hash, and its container come from the guest's kernel. They go into `claims`, and every view shows them with that label. They help an honest investigation. No decision to allow anything rests on them, as [Network policies](../workloads/network-policies.md#rules-about-a-process) says.

A command's own version and the variables of agents are claims too. The bytes, the times, and the addresses in the other fields are what the host itself saw.

## What never gets in

| Never | Instead |
| --- | --- |
| A secret's value, a part of it, or its hash | The secret's ID and version number |
| A prompt, an answer, or a transcript | The ID of the launch or the session |
| The body or the headers of a request | The operation, the object's ID, and the result |
| The path or the query of a URL | The host and the port |
| The value of an environment variable | Its name |
| Input and output of a command | Exit code, time, and number of bytes |
| The text of a commit, an issue, or a pull request | Its hash or number |
| The text of an error from a vendor | The error's code |

- **Each event has a Go type,** and code can't write a field that isn't in it.
- **Each text has a limit on its length.** IDs have a fixed form, and a whole record has at most 8 KiB.
- **Arguments of a command are the one risk.** `workloads.exec` records them, because they're what the person did. Somebody can type a password there. afakt replaces the token formats that it knows, such as GitHub's, and cuts the arguments at 2 KiB. If something still gets in, an operator can [remove the text of that record](storage.md#removing-the-text-of-one-record).

## Versions

**afakt never rewrites a record.** The database stores the bytes that the writer made, unchanged, because the hash is over those bytes. The other columns only make them easy to find.

- **An event can get new optional fields.** For an old record, the output says that it doesn't have them.
- **A field never changes its meaning.** If it has to, the event gets a new name.
- **A change to the fields above raises `format`.** As with every change of a format in afakt, the new release then starts with a new database. [Export](reading.md#export) the old log first. `verify` works on an export without a server.

## Comparison with a public format

The [Open Cybersecurity Schema Framework](https://schema.ocsf.io/) (OCSF) is a public format for security events, and tools for security teams can read it. afakt could write its records in it. NVIDIA's OpenShell, which also runs agents in sandboxes, [does that](https://github.com/NVIDIA/OpenShell/blob/e3a752827b8b9e517cd4ea49fd702d6095249b59/crates/openshell-ocsf/src/lib.rs).

| | afakt's own format | OCSF |
| --- | --- | --- |
| Finding the answer to a [question](index.md#the-questions) | Each field is there for one | A reader needs the numbers of classes and activities, such as `600301` for creating something [through an API](https://schema.ocsf.io/1.8.0/classes/api_activity) |
| Intent and outcome, grant, chain, claims | Built in | Not in the classes. They'd need an extension by afakt |
| Required fields without a use here | None | `severity_id`, `type_uid`, `category_uid`, and others |
| Tools that can read it | Only `afakt`, and anything that reads JSON | Most tools for collecting security events |
| Who decides when it changes | afakt | The project, with its own versions |
| Complete and unchanged? | afakt has to [take care of that](integrity.md) | The same. OCSF [describes](https://github.com/ocsf/ocsf-docs/blob/f9c89bb71d5decf804c49dd991a0dd52e55b918e/overview/understanding-ocsf.md) the form of an event, and leaves storage and collection open |

**Recommendation: afakt's own format, with an export to OCSF when somebody has a tool that needs it.** With OCSF, the most important fields would all be in the extension, and other tools wouldn't understand them either. The export is a small table. For the first events, it would be:

| Events | [OCSF class](https://schema.ocsf.io/1.8.0/classes) |
| --- | --- |
| `network.connect` | Network Activity, 4001 |
| `network.resolve` | DNS Activity, 4003 |
| `workloads.exec` | Process Activity, 1007 |
| Sign-ins | Authentication, 3002 |
| Policies, roles, secrets | Entity Management, 3004 |
| Every other operation of the API | API Activity, 6003 |

## Open questions

- **Do the arguments of a command belong in the record?** Recommendation: yes, with the limits above. Without them, the log says that somebody ran something, and not what. The other choice is the program's name and the number of arguments, as in [telemetry](../observability/instrumentation.md#values-of-flags-and-arguments).
