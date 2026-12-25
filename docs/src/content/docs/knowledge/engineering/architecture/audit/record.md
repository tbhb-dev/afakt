---
type: Architecture
title: Audit record
description: The fields of an audit record, who its actor can be, how an intent and its outcome belong together, the one record of a credential's grant, and what never gets in.
x-afakt-id: 01mang7tb8e57v6177q1fcf43y
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:30:10Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:30:10Z"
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
  "id": "audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab",
  "chain_id": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
  "sequence": 17,
  "occurred_at": "2026-12-25T02:14:07.318204Z",
  "event": "network.connect",
  "stage": "intent",
  "actor": {
    "type": "launch",
    "id": "agent_launch_01kd2y7b0hn3v8q5t2c6z4k9sf",
    "workload_id": "workload_01kd2y7a6fj1d4s8g3m9p5c2rt",
    "proof": "supervisor"
  },
  "objects": [{"type": "endpoint", "id": "api.github.com:443"}],
  "decision": {
    "result": "allowed",
    "policy_ids": ["row-github"],
    "policy_version": 42
  },
  "details": {"protocol": "tcp", "ip": "203.0.113.7"},
  "claims": {"process_path": "/usr/bin/gh"},
  "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736"
}
```

When the connection closes, a second record follows:

```json
{
  "id": "audit_record_01kd2y9r7tb4x1n6e8h2m5w3jc",
  "chain_id": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
  "sequence": 23,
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
| `id` | The record's own ID |
| `chain_id`, `sequence` | Its place in the [chain](integrity.md#the-chain) of its writer |
| `occurred_at` | The time on the writer's clock. The database also has the time when the server got the record |
| `event` | What it's about, from the [list of events](events.md). In a refusal, the missing permission |
| `stage` | `complete`, or `intent` and `outcome`. See [Intent and outcome](#intent-and-outcome) |
| `intent_id` | In an outcome: the record that it belongs to |
| `actor` | [Who](#the-actor) |
| `objects` | The type and ID of what somebody acts on. The first one is the main object. A push also has its commits here |
| `decision` | [Allowed or denied](#the-decision), and by which rule |
| `grant_id` | The [grant of a credential](#the-grant-of-a-credential) that this action uses. In `secrets.grant`, the grant itself |
| `cause_id` | The record that led to this one, if the actor didn't start it alone |
| `repeats` | In a refusal that [stands for more than one](events.md#refusals): the count, and from when until when |
| `details` | More fields, which the event defines |
| `claims` | What a guest or a command [says about itself](#claims) |
| `outcome` | In an outcome: the result, and more fields from the event |
| `trace_id` | The [trace](../observability/index.md) of the request |

Each record has the first five. An outcome only adds `intent_id` and `outcome`. Any other record has at least an actor, an object, and a decision.

**An event has the name of the action that the policy decides about.** The permission for running a command is `workloads.exec`, and so is the event. That way, nobody has to learn two lists. The supervisor's actions in Cedar's namespace [`Net`](../workloads/network-policies.md#actions-and-resources) become `network.connect`, `network.resolve`, and so on.

**A name says what somebody wanted, and not what happened.** `network.connect` with `denied` is a connection that never opened.

## The actor

**The actor is who asked, as afakt has checked it.** Nobody can state their own actor.

| Type | Who | `proof`: how afakt knows |
| --- | --- | --- |
| `person` | Somebody who signed in. Until there's a sign-in, the user of the server's own computer | `session`, `token`, or `socket-user` |
| `launch` | An agent's run. The record also has the workload | `supervisor`: the connection and the server's own records |
| `workload` | A workload while no launch runs | The same |
| `worker`, `supervisor` | One of afakt's programs on another computer, for its own work | `certificate` |
| `server` | A part of the server that acts by itself, such as a refresh on a timer. `part` names it | `own-process` |
| `unknown` | Somebody without a valid proof, with their address. Only in a refusal | `none` |

- **A person's record also has the session,** which is the sign-in in the dashboard, or the token. `via` says how they came: `command`, `web`, `api`, or `editor`.
- **All programs in a workload count as one actor,** the launch. Agents that an agent starts inside its workload do too. [Workload identity](../workloads/identity.md#from-the-workload-to-the-server) has the reason.
- **The launch's own first record has the authority behind it.** Its actor is whoever asked for the launch, such as a person or another launch. `afakt audit view` follows these records until it gets to a person, or to one that has [expired](storage.md#expiry).
- **Something that the server does because of an earlier record has a `cause_id`.** The third violation of a workload is the cause of its quarantine, for example.

**An agent outside a workload still looks like the person.** Both use the same user on the same computer, and the socket can only check the user. The `afakt` command says when it finds the variables that agents set, such as `CLAUDECODE`. That's a claim, because a program can remove them. To tell the two apart, afakt needs a sign-in with something that agents don't have.

## The decision

| Field | Meaning |
| --- | --- |
| `result` | `allowed` or `denied` |
| `policy_ids` | The rules that decided, as Cedar names them |
| `policy_version` | The version of all rules at that moment |
| `reason` | A code, if no rule decided. Examples are `built-in-deny-list`, `no-permit`, `rules-expired`, `circuit-breaker`, `quarantined`, `not-signed-in`, and `refused-by-person` |
| `approved_by` | The record of a person's approval, if the action needed one |

**The server keeps the text of each version of the rules** for as long as a record refers to it. An ID alone would soon mean nothing. It doesn't keep the data that a rule looked at, such as somebody's groups, and `afakt audit view` says so.

## Intent and outcome

**Most actions have one record,** with the stage `complete`. That's enough for a change in the database, a refusal, an end, or something that afakt hands over.

**An action outside the database has two.** It can fail, or nobody may learn how it ended. One record can't cover that, because nobody changes it later:

1. **The intent** comes before the effect. It says that afakt allowed this, and that it's about to happen.
2. **The outcome** comes afterward, with the intent's ID. Its result is `succeeded`, `failed`, or `interrupted`.

An intent alone never proves that something happened. If the outcome never comes, the action [counts as `unknown`](reading.md#the-questions-as-commands). [Record and effect](writing.md#one-rule-for-each-branch) has the rule for both, and says what happens [on a second try](writing.md#trying-again).

## The grant of a credential

**A grant has one record, `secrets.grant`, and never a second.** It says that one part of afakt may use one version of a secret, for one purpose. The server writes it before it hands out the value. That record allows the use, and it doesn't get an outcome.

Here a launch sends its first request to a model:

1. The server makes an ID for the grant, such as `grant_01kd2y7d…`. It writes the record with this ID, the secret, its version, the purpose `model-requests`, and the launch.
2. The gateway gets the value. If another launch has used the same version, that's in memory already. Otherwise, the server loads it from the store. **Loading isn't a grant of its own.**
3. From then on, each request of the launch has the grant's ID in the [gateway's table](events.md#what-gets-in-and-what-doesnt).

| What happens | The grant |
| --- | --- |
| The value doesn't load | It ends, and no request ever has its ID. The next try gets a new one, after the [pause](../workloads/network-credentials.md#when-something-fails). The server's log has the reason |
| The secret gets a new version | The next request needs a new grant. An answer that's under way keeps the ID of the value that it started with |
| The server starts again | The next request of a running launch needs a new grant |
| The launch ends | It ends too. The launch's history has the time |
| Somebody deletes the secret | It ends at once. `secrets.delete` has the number of grants that ended |
| A person looks at an LLM profile whose secret isn't loaded | A grant with the purpose `profile-load` and this person as its actor. No model request ever has its ID |

**A grant only says that a launch could have the value.** The log can list one that never got it, but it never misses one that did. After a leak, that's the safe side.

A refresh, a check, a report about usage, a token for an image, and access to a forge each have a grant with a purpose of their own. The use itself can have records too. A push is a `forge.push`, with the grant's ID in it.

## Claims

**A guest can lie, so nothing from it counts as a fact.** The path of a process, its hash, and its container come from the guest's kernel. They go into `claims`, and every view shows them with that label.

A rule may refuse something because of a claim, and never allow it. [Network policies](../workloads/network-policies.md#rules-about-a-process) has the reason. If such a rule decided, the record names it, and the claim is in the same record.

A command's own version and the variables of agents are claims too. The bytes, the times, and the addresses in the other fields are what the host itself saw. They say what the workload did, and not which of its programs or agents.

## What never gets in

| Never | Instead |
| --- | --- |
| A secret's value, a part of it, or its hash | The secret's ID and version number |
| A prompt, an answer, or a transcript | The ID of the launch or the session |
| The body or the headers of a request | The operation, the object's ID, and the result |
| The path or the query of a URL | The host and the port |
| The arguments of a command | The program's name without its folder, and the number of arguments |
| The value of an environment variable | Its name |
| Input and output of a command | Exit code, time, and number of bytes |
| The text of a commit, an issue, or a pull request | Its hash or number |
| The text of an error from a vendor | The error's code |

- **Each event has a Go type,** and code can't write a field that isn't in it.
- **Each text has a limit on its length.** IDs have a fixed form, and a whole record has at most 8 KiB.
- **Names of sites, paths, and rules can be private too.** The log needs them for its answers, so they're only in [its copies](index.md#copies-of-the-log). A fault report or an alarm has the ID of a record, and never its contents.

**Arguments stay out because somebody can type a password there.** Replacing known token formats would miss some, and removing one later would come too late for backups and exports. The command's own row in the database has the arguments as long as the workload exists. The record has its ID.

## A new format

afakt never rewrites a record, because the hash is over its exact bytes. If the fields change, the new release starts with a new database, as with every change of a format in afakt.

1. [Export](reading.md#export) the log with the old release.
2. Keep the archive for as long as you want to look something up. Its `chains.json` has the version of afakt that wrote it.
3. To check it later, run `afakt audit verify FILE` with that version, on any computer. The records themselves are plain JSON.

## Comparison with a public format

The [Open Cybersecurity Schema Framework](https://schema.ocsf.io/) (OCSF) is a public format for security events, and tools for security teams can read it. afakt could write its records in it:

| | afakt's own format | OCSF |
| --- | --- | --- |
| Finding the answer to a [question](index.md#the-questions) | Each field is there for one | A reader needs the numbers of classes and activities, such as `600301` for creating something [through an API](https://schema.ocsf.io/1.8.0/classes/api_activity) |
| Actor, action, and result | Built in | Built in |
| Link from an outcome to its intent, grant, chain, claims | Built in | They'd need an extension by afakt |
| Tools that can read it | Only `afakt`, and anything that reads JSON | Most tools for collecting security events |

**Recommendation: afakt's own format.** With OCSF, the fields that connect records would all be in the extension, and other tools wouldn't understand them either. An export to OCSF [can come later](index.md#left-for-later).
