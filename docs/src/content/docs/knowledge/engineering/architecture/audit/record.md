---
type: Architecture
title: Audit record
description: The format of an audit record, an event in a public schema with a small extension by afakt. How it states the actor, the decision, and the outcome, and what never gets in.
x-afakt-id: 01mang7tb8e57v6177q1fcf43y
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
sidebar: {label: The record, order: 1}
x-afakt-paths:
  - internal/modules/audit/action.go
  - internal/modules/audit/record.go
  - internal/domain/secret/audit.go
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/audit-public-format.yaml
    - ../../../../../../requirements/audit-guest-claims.yaml
    - ../../../../../../requirements/audit-no-content.yaml
    - ../../../../../../constraints/ocsf-no-intent.yaml
    - ../../../../../../constraints/json-numbers-in-hashes.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The audit record

An audit record is one event in the [Open Cybersecurity Schema Framework (OCSF)](https://schema.ocsf.io/), a public format for security events. It says who did what to which object, and whether a rule allowed that. Some of what afakt needs is missing there, such as a place for what a guest says about itself, and a small extension by afakt adds it. This page is for people and agents who write records or read them. It's a proposal, except for [what's settled](index.md#whats-settled).

## An example

An agent's program connects to a site. The workload proxy gives the supervisor the content of this record, and the supervisor writes it before the proxy connects (with line breaks added here):

```json
{
  "category_uid": 4, "class_uid": 4001, "activity_id": 1, "type_uid": 400101,
  "severity_id": 1,
  "time": 1766628847318,
  "status_id": 99, "status": "intent",
  "metadata": {
    "uid": "audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab",
    "sequence": 17,
    "event_code": "network.connect",
    "version": "1.10.0",
    "product": {"name": "afakt", "version": "0.9.0"},
    "profiles": ["afakt/audit", "ai_operation", "record_integrity", "security_control", "trace"],
    "extensions": [{"name": "afakt", "version": "1.0.0"}]
  },
  "ai_agent": {
    "uid": "agent_01kd2y5q8rm4x7b2n6v9t3w1hz",
    "instance_uid": "agent_launch_01kd2y7b0hn3v8q5t2c6z4k9sf"
  },
  "src_endpoint": {"uid": "workload_01kd2y7a6fj1d4s8g3m9p5c2rt", "type_id": 6},
  "dst_endpoint": {"hostname": "api.github.com", "ip": "203.0.113.7", "port": 443},
  "connection_info": {"direction_id": 2, "protocol_num": 6},
  "action_id": 1,
  "authorizations": [
    {"decision": "allowed", "policy": {"uid": "row-github", "version": "42"}}
  ],
  "trace": {"uid": "4bf92f3577b34da6a3ce929d0e0e4736"},
  "afakt": {
    "proof": "supervisor",
    "claims": [
      {
        "name": "process.path", "value": "/usr/bin/gh",
        "source_name": "guest",
        "claim_checks": [{
          "checker": "supervisor", "method": "file-list", "result": "matches",
          "compared_with": "sha256:1d9a4c6e8f02b7358ae1c5d90f3b7246e8a1d5c3b9f07264ce8d1a3b5f7092e4"
        }]
      },
      {
        "name": "process.sha256", "value": "5f0c3b7a9e2d4816c7b05a3f9d1e8264ab70c95e3d2f1b6884e7a0c9d3b5f162",
        "source_name": "guest",
        "claim_checks": [{
          "checker": "supervisor", "method": "file-list", "result": "matches",
          "compared_with": "sha256:1d9a4c6e8f02b7358ae1c5d90f3b7246e8a1d5c3b9f07264ce8d1a3b5f7092e4"
        }]
      }
    ]
  },
  "attestation_list": [{
    "chain_uid": "audit_chain_01kd2y7c1xe8r4m2j9w5p3h6dg",
    "prev_event": {
      "uid": "audit_record_01kd2y8m2wq6t8r1k5c3v7b9np",
      "type_uid": 400301,
      "fingerprint": {
        "algorithm_id": 3, "encoding_id": 1, "serialization_id": 2,
        "value": "abf4fed9093ff28acaab8981590a75c32ed74e48588982541454b7c8af2170f4"
      }
    },
    "fingerprint": {
      "algorithm_id": 3, "encoding_id": 1, "serialization_id": 2,
      "value": "6977ee0372a75798413a61e8f5dc390441ce7eec055d6d625e49c9c1461b48ea"
    }
  }]
}
```

**The program is what the workload said.** Before the record, the supervisor compared the path and the hash with the [list of files](claims.md#list-of-files) of the workload's image, whose digest is in `compared_with`. The image has such a file. That doesn't prove that this program opened the connection.

When the connection closes, a second record follows. These are the fields that say something new:

```json
{
  "activity_id": 2, "type_uid": 400102,
  "time": 1766628892007,
  "status_id": 1, "status": "Success", "status_code": "closed-by-guest",
  "metadata": {
    "uid": "audit_record_01kd2y9r7tb4x1n6e8h2m5w3jc",
    "sequence": 23,
    "event_code": "network.connect",
    "correlation_uid": "audit_record_01kd2y8m3zf5s9q7v4x6n0t1ab"
  },
  "traffic": {
    "data_bytes_out": 48211, "data_bytes_in": 90344,
    "timespan": {"duration": 44689}
  }
}
```

## Fields

**afakt pins OCSF 1.10.0.** Each record names that version. The [Agent Identity](https://schema.ocsf.io/1.10.0/objects/ai_agent) object and the profile for [record integrity](https://schema.ocsf.io/1.10.0/profiles/record_integrity) are why it can't be an older one than 1.9.0.

| Meaning | Field |
| --- | --- |
| The record's own ID | `metadata.uid` |
| Its place in the [chain](integrity.md#the-chain) of its writer | `metadata.sequence`, and in `attestation_list` the chain's ID and the hash of the record before |
| The time on the writer's clock, in milliseconds. The number says the order. The database also has the time when the server got the record | `time` |
| What it's about, from the [list of actions](actions.md). In a refusal, the missing permission | `metadata.event_code`. The [class and the activity](actions.md#classes) say the same in the terms of OCSF |
| How it ended. See [Intent and outcome](#intent-and-outcome) | `status_id`, `status`, and a code in `status_code` |
| In an outcome: the intent that it belongs to | `metadata.correlation_uid` |
| [Who](#the-actor) | `ai_agent`, `actor`, and `afakt.proof` |
| The workload | `src_endpoint.uid`, or `device.uid` for a command in it |
| What somebody acts on | `resources`, `dst_endpoint`, `query`, or `process`, by class. The first one is the main object. A push also has its commits in `resources` |
| The bytes of a connection, as the workload proxy counts them at its own end. The `bytes_in` and `bytes_out` of OCSF include the headers of packets, which it doesn't see | `traffic.data_bytes_in`, `traffic.data_bytes_out` |
| How long something took, in milliseconds. The `duration` at the top of a record is only for [more than one event](actions.md#refusals) in OCSF | `traffic.timespan.duration` for a connection, `afakt.event_data.duration` for anything else |
| [Allowed or denied](#the-decision), and by which rule | `action_id`, and `authorizations` |
| In a refusal that [stands for more than one](actions.md#refusals): the count, and from when until when | `count`, `start_time`, `end_time` |
| The [trace](../observability/index.md) of the request | `trace.uid` |

**An audited action has the name of the action that the policy decides about.** The permission for running a command is `workloads.exec`, and so is the audited action. That way, nobody has to learn two lists. The supervisor's actions in Cedar's namespace [`Net`](../workloads/network-policies.md#actions-and-resources) become `network.connect`, `network.resolve`, and so on.

**A name says what somebody wanted, and not what happened.** `network.connect` with a denied action is a connection that never opened.

## afakt's extension

OCSF lets others [add fields to it](https://github.com/ocsf/ocsf-docs/blob/f9c89bb71d5decf804c49dd991a0dd52e55b918e/articles/patching-core-using-extensions.md). afakt's extension has one profile, `afakt/audit`, and that has one object, `afakt`:

| Field in `afakt` | Meaning | Why no field of OCSF fits |
| --- | --- | --- |
| `proof` | How afakt knows [the actor](#the-actor) | They describe a sign-in, and not the other ways to know somebody |
| `grant_uid` | The [grant of a credential](#the-grant-of-a-credential) that this action uses | `delegation` is the authority of the agent. A record has only one, and such a grant doesn't give an agent any right |
| `cause_uid` | The record that led to this one, if the actor didn't start it alone | `correlation_uid` already leads from an outcome to its intent |
| `approval_uid` | The record of a person's approval, if the action needed one | There's no field for it |
| `event_data` | More fields, which the action defines | They're different for each action |
| `claims` | What a guest or a command says, and [who checked it and how](claims.md#in-the-record) | The fields for programs in OCSF say what the reporter knows |

The extension also allows the OCSF profile `trace` in every class. Without that, API Activity would be the only one of afakt's classes with a trace.

- **It doesn't add a class.** Any tool that knows OCSF can sort afakt's records. It shows the extension's fields, or skips them.
- **It doesn't have a registered number.** The compiler needs one, so the files have 900, which only counts inside afakt. OCSF keeps a [public list](https://github.com/ocsf/ocsf-schema/blob/2d209039d9c476ab76e83fb58b6f99374d40a994/extensions.md) of numbers, so that two extensions don't collide. A number becomes part of the ID of each class that an extension adds, and afakt doesn't add any. In a record, it's [only recommended](https://schema.ocsf.io/1.10.0/objects/extension), so records have the name and the version. To load the extension into a tool next to others, somebody may have to register it first. The records stay the same.
- **The definition is part of the repository** (proposed), in `api/audit/v1/ocsf/`, as files in the form that OCSF uses. The OCSF compiler joins them with the pinned version, and [a test](adding-an-action.md#tests) checks an example of each action against the result.

## The actor

**The actor is who asked, as afakt has checked it.** Nobody can state their own actor.

| Who | Fields | `proof`: how afakt knows |
| --- | --- | --- |
| Somebody who signed in. Until there's a sign-in, the user of the server's own computer | `actor.user` and `actor.session` | `session`, `token`, or `socket-user` |
| An agent's run, the launch | `ai_agent`, with the agent in `uid` and the launch in `instance_uid`. The record also has the workload | `supervisor`: the connection and the server's own records |
| A workload while no launch runs | Only the workload | The same |
| One of afakt's programs on another computer, for its own work | `actor.application.name`, such as `afakt-worker` | `certificate` |
| A part of the server that acts by itself, such as a refresh on a timer | `actor.application.name` is `afakt-server`, and `event_data.part` names the part | `own-process` |
| Somebody without a valid proof. Only in a refusal | `src_endpoint`, with their address. OCSF needs an actor too, so `actor.user.name` is `unknown` | `none` |

**With `ai_agent` in a record, the launch is the actor.** OCSF asks for that. Some of its classes need an `actor` as well, and that's the part of afakt that acts for the launch. Without `ai_agent`, the actor is the user, or the app if there's no user.

- **Some classes have `actor` only with the profile `host` of OCSF.** These are Network Activity, DNS Activity, and Application Lifecycle. If such a record has an `actor`, its `metadata.profiles` also lists `host`.
- **A person's record also has the session,** which is the sign-in in the dashboard, or the token. The name of `src_endpoint` says how they came: `socket`, `web`, `api`, or `editor`.
- **All programs in a workload count as one actor,** the launch. Agents that an agent starts inside its workload do too. [Workload identity](../workloads/identity.md#from-the-workload-to-the-server) has the reason.
- **The launch's own first record has the authority behind it.** Its actor is whoever created the task or conversation, or sent the message that led to this launch, such as a person or another agent. OCSF calls such an authority a [`delegation`](https://schema.ocsf.io/1.10.0/objects/delegation). Here, it has the launch's ID, the start, the end if there's a limit, and in `parent_uid` the launch of the agent that asked for it. `afakt audit view` follows these records until it gets to a person, or to one that has [expired](storage.md#expiry).
- **Later records don't repeat the `delegation`,** because its ID is the launch's, and they have that already.
- **Something that the server does because of an earlier record has a `cause_uid`.** The third violation of a workload is the cause of its quarantine, for example.

**An agent outside a workload still looks like the person.** Both use the same user on the same computer, and the socket can only check the user. The `afakt` command says when it finds the variables that agents set, such as `CLAUDECODE`. That's a claim, because a program can remove them. To tell the two apart, afakt needs a sign-in with something that agents don't have.

## The decision

| Meaning | Field |
| --- | --- |
| Allowed or denied | `action_id`: 1 or 2 |
| The rules that decided, as Cedar names them, and the version of all rules at that moment | One entry in `authorizations` for each rule, with its `policy.uid` and `policy.version` |
| A code, if no rule decided. Examples are `built-in-deny-list`, `no-permit`, `rules-expired`, `circuit-breaker`, `quarantined`, `not-signed-in`, and `refused-by-person` | `status_code` |
| The record of a person's approval, if the action needed one | `afakt.approval_uid` |

A refusal also has the status `Failure`, because what somebody wanted didn't happen.

**The server keeps the text of each version of the rules** for as long as a record refers to it. An ID alone would soon mean nothing. The SHA-256 of each text is in its `policies.update` record, and `afakt.start` repeats the one of the rules in force. Those records go after a year. For that reason, each [`audit.expire`](storage.md#expiry) repeats the hashes of all versions that a remaining record refers to. `afakt audit verify` compares them with the texts. The server doesn't keep the data that a rule looked at, such as somebody's groups, and `afakt audit view` says so.

## Intent and outcome

**Most actions have one record.** That's enough for a change in the database, unless it has a [long list](writing.md#limits), and for a refusal, an end, or something that afakt hands over.

**An action outside the database has two.** It can fail, or nobody may learn how it ended. One record can't cover that, because nobody changes it later:

1. **The intent** comes before the effect. It says that afakt allowed this, and that it's about to happen.
2. **The outcome** comes afterward, with the intent's ID in `correlation_uid`.

| Record | `status_id` | `status` |
| --- | --- | --- |
| An action with one record | 1, or 2 for a refusal | `Success` or `Failure` |
| Intent | 99 | `intent` |
| Outcome | 1 or 2 | `Success` or `Failure` |
| Outcome of something that stopped halfway | 99 | `interrupted` |

**OCSF has no word for an intent.** Its value 99 stands for a status that it doesn't know, with a text by the writer. A tool that only looks at the activity could take an intent for something that happened, such as an open connection. The status is what tells them apart, so an export's readers have to look at it.

An intent alone never proves that something happened. If the outcome never comes, the action [counts as `unknown`](reading.md#the-questions-as-commands). [Record and effect](writing.md#one-rule-for-each-branch) has the rule for both, and says what happens [on a second try](writing.md#trying-again).

## The grant of a credential

**A grant has one record, `secrets.grant`, and never a second.** It says that one part of afakt may use one version of a secret, for one purpose. The server writes it before it hands out the value. That record allows the use, and it doesn't get an outcome.

Here a launch sends its first request to a model:

1. The server makes an ID for the grant, such as `grant_01kd2y7d…`. It writes the record with this ID, the secret, its version, the purpose `model-requests`, and the launch.
2. The gateway gets the value. If another launch has used the same version, that's in memory already. Otherwise, the server loads it from the store. **Loading isn't a grant of its own.**
3. From then on, each request of the launch has the grant's ID in the [gateway's table](actions.md#what-gets-in-and-what-doesnt).

| What happens | The grant |
| --- | --- |
| The value doesn't load | It ends, and no request ever has its ID. The next try gets a new one, after the [pause](../workloads/network-credentials.md#when-something-fails). The server's log has the reason |
| The secret gets a new version | The next request needs a new grant. An answer that's under way keeps the ID of the value that it started with |
| The server starts again | The next request of a running launch needs a new grant |
| The launch ends | It ends too. The launch's history has the time |
| Somebody deletes the secret | It ends at once. `secrets.delete` has the number of grants that ended |
| A person looks at an LLM profile whose secret isn't loaded | A grant with the purpose `profile-load` and this person as its actor. No model request ever has its ID |

**A grant only says that a launch could have the value.** The log can list one that never got it, but it never misses one that did. After a leak, that's the safe side.

A refresh, a check, a report about usage, a token for an image, and access to a forge each have a grant with a purpose of their own.

**Each delivery of a value for a workload's entry has a grant of its own,** with its own ID. It has the [instance, entry, host, secret, and version](../../../rfcs/0009-credential-brokering/requests.md#records). The server writes it before the value goes to the supervisor, and keeps the value if it can't. A second delivery, such as after a lost connection, is a new grant. Requests that use the value don't go through the server. A push still has its own record, a `forge.push` with the grant's ID in it. Other requests are only in the proxy's ordinary log, one line for each, without the query, the headers, or the body. These records come with the [step for renewal](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), and not with the first version.

**Each signature has a record,** written before the server answers. It has the instance, its agent if there is one, the secret's version, and the [full hash](../../../rfcs/0009-credential-brokering/signing.md#meaning-of-a-signature) of the data. Without the record, the server doesn't sign.

## Claims

**A guest can lie, so nothing from it counts as a fact.** The path of a process, its hash, and its container come from the guest's kernel, as does the exit code of a command. They go into `afakt.claims`, and every view shows them with that label.

**A claim never goes into a field that OCSF defines,** such as `actor.process` or `process.file`. Another tool would take it for something that afakt saw itself.

The host can check some claims from outside, and [Claims of a workload](claims.md) says which ones. A rule may refuse something because of a claim. It never allows anything because of one, even after a check. [Network policies](../workloads/network-policies.md#rules-about-a-process) has the reason. If such a rule decided, the record has both the rule and the claim.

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

- **afakt never fills these fields of OCSF,** even where OCSF recommends them: `raw_data`, `unmapped`, `process.cmd_line`, `api.request.data`, `api.response.data`, `http_request`, and `http_response`.
- **Each action has a Go type,** and code can't write a field that isn't in it.
- **Each text has a limit on its length.** IDs have a fixed form, and a whole record has at most 8 KiB.
- **A guest can still put a secret or any other text into a name that it chooses,** such as a site that it looks up or the path of a program. Nobody can tell that from a real name. Only the limit on its length applies then. It's always [marked as a claim](claims.md#in-the-record) or as what the guest asked for.
- **Names of sites, paths, and rules can be private too.** The log needs them for its answers, so they're only in [its copies](index.md#copies-of-the-log). A fault report or an alarm has the ID of a record, and never its contents.

**Arguments stay out because somebody can type a password there.** Replacing known token formats would miss some, and removing one later would come too late for backups and exports. The command's own row in the database has the arguments as long as the workload exists. The record has its ID.

## The bytes of a record

**The writer puts each record into one fixed form,** which [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785) defines for JSON. It orders the fields and leaves out all spaces. Anybody with the same record gets the same bytes, and so the same hash.

- **The stored bytes are the record without its own `fingerprint`,** as OCSF defines it. The fingerprint is the SHA-256 of these bytes, and has a [column of its own](storage.md#tables).
- **Commands and exports put it in,** because an entry in `attestation_list` needs one to be valid. Before a check, `afakt audit verify` takes it out again.
- **Numbers stay below 2 to the power of 53.** The fixed form writes them like JavaScript does, and that can't tell larger ones apart. The writer refuses a larger one.

## A new version of the format

afakt never rewrites a record, because the hash is over its exact bytes. One log can have records in more than one version, and each says which.

| What changes | What happens |
| --- | --- |
| OCSF to a newer `1.x` | The new release writes the newer version from its start on. The same code reads the older records, because OCSF [keeps these versions compatible](https://github.com/ocsf/ocsf-docs/blob/f9c89bb71d5decf804c49dd991a0dd52e55b918e/overview/understanding-ocsf.md) |
| afakt's extension gets a field | The same, with a higher version of the extension |
| OCSF 2, or a field of afakt goes or gets another meaning | The new release starts with a new database, as with every change of a format in afakt |

Before a new database:

1. [Export](reading.md#export) the log with the old release.
2. Keep the archive for as long as you want to look something up. Its `chains.json` has the version of afakt that wrote it.
3. To check it later, run `afakt audit verify FILE` with that version, on any computer. Other tools can read the records as OCSF.

## What lost

- **A format of afakt's own.** Its records were half as large, and easier to read without a tool. But no other tool would know what they mean, and afakt would define again what OCSF has already: actors, agents, decisions, delegated authority, and chains of records.
- **An own format with an export to OCSF.** The proof would then only fit the records in afakt's format, and not the ones that another tool reads.
- **Classes of afakt's own.** A tool that doesn't know them can't sort such records, and each needs a registered number.
- **A grant as a `delegation`.** The table of the [extension](#afakts-extension) has the reason.
