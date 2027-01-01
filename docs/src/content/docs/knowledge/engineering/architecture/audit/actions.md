---
type: Architecture
title: Audited actions
description: The actions that afakt records in each area, with their writers and kinds, how refusals count together, and the number of records on a normal day.
x-afakt-id: 01mang7tc3fmbb5q8c4rwraa2k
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
sidebar: {label: Actions, order: 3}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/audit-refusals.yaml
    - ../../../../../../requirements/audit-repeated-refusals.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Audited actions

This page lists what gets into the audit log, area by area. It's for people and agents who build a part of afakt and want to know what it has to record. The page is a proposal, except for the actions that [exist today](index.md#today).

## What gets in, and what doesn't

**An action is on the list if one of the [questions](index.md#the-questions) needs it.** That gives four rules:

1. **Every change by somebody** to what others can do. Examples are a policy, a role, a secret, and a published port.
2. **Every use of a right** that has an effect outside afakt, such as a connection, a command, or a push to a forge.
3. **Every look at private content,** such as a workspace's files or a transcript.
4. **Every refusal,** with a [limit](#refusals) on the number of records.

These stay out:

- **Ordinary reads,** such as `list` and `view`. They show names and states, and no question needs them.
- **What afakt does alone and nobody decided,** such as a retry, a health check, or a circuit breaker that opens. If a breaker refuses a connection, the refusal says so.
- **Requests inside a connection.** afakt sees them only where the proxy decrypts: at a destination with an entry of [`credentials`](../../../rfcs/0009-credential-brokering/rules.md), or where a rule says [`inspect`](../workloads/network-policies.md#traffic-that-afakt-decrypts). Even there, they don't get an audit record. For each request that gets a credential, the proxy's [ordinary log has a line](../../../rfcs/0009-credential-brokering/requests.md#records).
- **Single model requests and tool calls.** Each has a row in the table of its gateway, which the gateway writes before it sends anything on. The row has the launch. It also has the [grant](record.md#the-grant-of-a-credential) and the record of the approval, if the call needed them. The gateway first checks that the grant is still valid. A row stays for [30 days](../08-crosscutting-concepts.md).

## By area

**Kind** says whether the record or the effect comes first. [Record and effect](writing.md#one-rule-for-each-branch) explains the four. An `act` has two records, an intent and an outcome, and each other kind has one. The exception is a `change` with a long list, which can have [more than one part](#life-of-a-workload), each in a record of its own.

**A refusal is one record with the action `Denied` in the terms of the Open Cybersecurity Schema Framework (OCSF),** always after the refusal, whatever the kind. It has the name of the permission that was missing. For an ordinary read, such as `workloads.list`, this page has no row.

The server writes everything, except where the table says supervisor.

### Secrets and credentials

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `secrets.create`, `secrets.rotate` | Somebody stores a value, or a refresh brings a new one | `act` | Secret, type, version |
| `secrets.update` | Somebody changes the description or the date | `change` | Which fields, and the old date |
| `secrets.delete` | Somebody deletes a secret | `after` | Secret, and the number of grants that ended |
| `secrets.grant` | A part of afakt may use a secret for one [purpose](record.md#the-grant-of-a-credential) | `hand-over` | Secret, version, purpose, grant ID, and for whom |
| `secrets.reveal` | A person wants to see a value | `hand-over` | How they proved that they're there, and terminal or pipe |
| `certificates.issue` | A workload's instance gets its first certificate, or a worker proves its [lasting key](../../../rfcs/0023-spiffe-identities/security.md#records) | `hand-over` | Party, serial number, network address, and run. A renewal has no record |

**For an entry of `credentials`, each time that the server gives its value out is a new grant,** also when it sends the value again after a broken connection. The record has the [instance, entry, host name, secret, and version](../../../rfcs/0009-credential-brokering/requests.md#records). These records come with a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) than the first version of brokering.

### Operations of the API

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| The operation's permission, such as `llm-profiles.create` or `subscriptions.create` | An operation changes something | `change`, or `act` | Object, changed fields, revisions |
| `workspaces.files.read`, `agent-sessions.read`, `workloads.execs.read` | Somebody looks at files, transcripts, or output | `hand-over` | Object |
| `tool-calls.approve` | A person approves what an agent asked for. If they don't, that's a refusal | `change` | Launch, tool, and the approval's end |

Each operation [states](adding-an-action.md#statement-of-an-api-operation) which of these it writes. A decision has no record of its own beside the action, because it's in the [action's own record](record.md#the-decision).

### Commands in workloads

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `workloads.exec`, `workloads.debug`, `workloads.editor.start` | A command, a debug container, or an editor starts | `act` | Command ID, program, number of arguments, names of variables, and a running launch. At the end, the time that it took, and the exit code as a [claim](claims.md) |
| `workloads.execs.attach` | Somebody watches or types | `hand-over` | Command ID, and whether they can type |
| `workloads.execs.signal` | Somebody sends a signal | `after` | Command ID, and the signal |
| `workspaces.files.write`, `workspaces.git.write` | Somebody changes the workspace from outside | `act` | Path, size, and kind |

What an agent runs inside its own workload isn't here. afakt can't see it reliably, because the guest would have to report it.

### Network

| Action | Writer | When | Kind | Holds |
| --- | --- | --- | --- | --- |
| `network.resolve` | Supervisor | The first lookup of a name in a launch, or while none runs | `hand-over` | Name and type |
| `network.connect`, `network.associate` | Supervisor | A connection or a stream of UDP packets starts | `act` | Name, address, port, protocol. At the end, the bytes and the reason, such as a new version of the rules |
| `ports.publish`, `ports.share` | Server | A port opens to others, or follows a program to a new socket | `change` | Port, kind, for whom, until when |
| `ports.unpublish`, `ports.unshare` | Server | It closes again, also by itself when its time is over | `after` | Port, and the reason |
| `ports.open` | Server | Somebody gets the cookie of a preview, or connects through a port forward. Later, also another workload | `act` | Port, `via`, generation. At the end, the bytes, and as a [claim](claims.md) what happened in the guest |

- **A name lookup counts as something that leaves the workload.** A program can put data into the name itself, and somebody's name server then gets it.
- **Only the first lookup of a name has a record.** Later ones send the same name again, once its [saved answer](../workloads/network-egress.md#saved-answers) is too old. While no launch runs, the workload is the actor, as in the [rules](../workloads/network-policies.md#principals). At the start and the end of a launch, the names count anew.
- **A preview has one pair of records for its whole session,** and none for each connection of the browser. The one-time code before it has none, because it doesn't open anything alone.

### Life of a workload

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `agent-tasks.create`, `agent-conversations.create` (proposed) | A caller creates a [task or conversation](../agents/tasks-and-conversations.md), and the server creates the internal agent behind it. For a new task, the server also creates its first launch, whose history has its end | `change` | Task or conversation, internal agent, launch (for a task), `llmProfiles`, repository |
| `agent-conversations.message` (proposed) | Somebody sends a [message to a conversation](../agents/tasks-and-conversations.md#routes). An instance and launch start if none is open | `change` | Conversation, internal agent, launch, and the message's ID, but not its text |
| `agent-tasks.cancel` (proposed) | Somebody cancels a [task](../agents/tasks-and-conversations.md#routes) | `after` | Task, internal agent, the instance and launch that ended, and the reason |
| `agent-conversations.interrupt` (proposed) | Somebody interrupts a [conversation](../agents/tasks-and-conversations.md#routes) | `after` | Conversation, internal agent, the instance and launch that ended, and the reason |
| `agent-tasks.delete`, `agent-conversations.delete` (proposed) | Somebody [deletes a task or conversation](../agents/execution.md#launches-in-the-servers-database), with the internal agent behind it | `change` | Task or conversation, internal agent, the IDs of its launches and sessions, and its workspace. A long list has more than one part |
| `workloads.create`, `workloads.start`, `workloads.unpause` | A workload begins or goes on | `act` | Image digest, [security level](../workloads/security-presets.md), agent. For `workloads.create` of a workload [from a snapshot](../workloads/snapshots.md#starting-from-one), also the snapshot, and the workload and instance that it came from |
| `workloads.stop`, `workloads.kill`, `workloads.pause`, `workloads.delete` | It ends or stands still | `after` | The reason |
| `workloads.violate-protocol` | The guest [breaks the rules of its connection](../workloads/vm-control-api.md#mistakes-and-attacks). Written by the supervisor | `after` | Kind of violation, and the count |
| `workloads.block-egress`, `workloads.quarantine` | [Containment](../workloads/containment.md) has cut the workload off | `after` | The reason, and which steps worked |
| `workloads.unblock-egress`, `workloads.lift-quarantine` | An operator ends it | `act` | Which data they looked at |
| `workloads.examine` | An operator has a [claim checked](claims.md#a-copy-of-the-disks) with a copy of the disks | `act` | The record with the claim. At the end, the claim with its check |

If the supervisor starts a quarantine by itself, it writes the record. The server writes one more when it closes the ports and revokes the launch, with the supervisor's as its cause. That one stays for a year.

**`agent-tasks.delete` and `agent-conversations.delete` are `change`, and not `after` like `workloads.delete`** (proposed). They destroy the record of what the internal agent did, so they must not happen without an audit record. Later, IDs in other records lead nowhere, and the record of the deletion explains why. The stored content goes after the transaction has committed.

**A long list of IDs needs more than one record** (proposed), as in [`audit.expire`](storage.md#expiry). The IDs of 1,000 launches alone take 39 KB, and one record has [at most 8 KiB](writing.md#limits). Without parts, nobody could ever delete such a task or conversation.

- **All parts and the deletion are in one transaction.** If the server can't write one part, the task or conversation and its internal agent stay.
- **Each part has the task's or conversation's ID, the internal agent's ID, its own number, and the number of all parts.** That way, a reader notices a missing one. A short list has one part.
- **Each launch ID and each session ID is in one part, and in no other.** The workspace is in the first one.
- **The IDs are objects of their part,** like the commits of a [push](#github). A search for a launch or a session then finds its deletion.
- **A test deletes a conversation with 1,000 launches.** Afterward, the database no longer has the conversation or its internal agent, and each of its launch and session IDs is in one part and in no other.

### Policy, configuration, and updates

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `policies.update` | Somebody changes a rule, a role, or an agent's profile | `change` | Old and new version, and the SHA-256 of the new text |
| `configuration.load` | The server finds other settings than last time | `after` | Hash of the settings, and the names of those that changed |
| `afakt.update` | A new version replaces the server's program. The new one writes the outcome | `act` | Both versions, the digest, the signature's check, and who or what asked |
| `afakt.start` | The server starts | `after` | Version, when and how it last ended, and the version and SHA-256 of the rules in force |
| `workers.update` | A worker connects with another version than last time | `after` | Both versions |

A person can edit the server's configuration file with any editor. afakt can't record that moment, so it records what it finds when it reads the file.

### Sign-ins

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `sessions.create`, `tokens.create` | A person signs in, or makes a token | `change` | Method, computer, for what, and until when |
| `sessions.delete`, `tokens.delete` | A sign-in ends, or somebody withdraws a token | `after` | Session or token ID |
| `auth-tokens.create` | Somebody creates a sign-in token of `af` | `change` | Token's ID, when it ends, and who did it |
| `auth-tokens.delete` | Somebody ends such a token that nobody used | `after` | Token's ID, when it ends, and who did it |
| `auth.login` | `af` exchanges a sign-in token for a certificate, also when it repeats | `change` | Token's ID, the sign-in's ID, the kind `superuser`, the computer's name, network address, a hash of the public key, and the certificate's serial number |
| `af-api.request` | A certificate of `af` proves a request to an allowed route | `hand-over` | Operator, sign-in ID, kind, computer, address, route, and proof |
| `auth.delete` | Somebody ends a sign-in of `af` | `after` | The sign-in's ID, the computer's name, and who did it |
| `worker-tokens.create` | Somebody creates a [worker token](../../../rfcs/0023-spiffe-identities/joining.md#the-worker-token) | `change` | Token's ID, and who did it |
| `worker-tokens.delete` | Somebody ends a worker token | `after` | Token's ID, and who did it |
| `workers.join` | A worker joins | `change` | Token's ID, worker, name, network address, and a hash of the lasting public key |
| `workers.remove` | Somebody removes a worker | `after` | Worker, and who did it |
| `certificates.check` | A certificate that the server didn't issue shows up | `after` | Worker, serial number, and address |
| `workload-tokens.reissue` | A worker gets a token for the supervisor of an instance that it claimed | `hand-over` | Worker, instance, the token's `jti`, and address. A supervisor's own renewal has no record |

### GitHub

afakt writes on GitHub for an agent with its own token. Commits and pulls follow a launch, and questions and comments can go out while it runs. An agent whose workload has a [`githubPersonalAccessToken`](../../../rfcs/0009-credential-brokering/rules.md#githubs-api) entry can also call GitHub's API itself, with all rights of that token. The audit log then has the grant of the token, and not each request.

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `forge.push` | A one-off workload from the maker's [snapshot](../workloads/snapshots.md#the-build-workflow) pushes the commits that the maker made | `act` | Branch, the old commit, and each new one |
| `forge.open-pull-request`, `forge.comment`, `forge.review` | afakt writes on GitHub for an agent | `act` | Repository, kind, and the number |
| `forge.merge` | afakt asks the forge to merge a pull | `act` | Repository, pull, head, and the verdicts and checks that allowed it |
| `forge.withdraw-merge` | afakt takes a pull out of the merge queue | `after` | Repository, pull, and the reason |

- **For something that afakt writes for an agent, the actor is the launch.** `afakt.grant_uid` leads to the credential.
- **For a push, the actor is the workload that pushes,** because [no launch runs](record.md#the-actor) in it. `afakt.grant_uid` leads to the credential, and `cause_uid` to the `workloads.create` of this workload, where the record also has the snapshot and its origin.
- **For a merge, the actor is [the server](record.md#the-actor),** which decides about it by its rules. No launch has a part in that. If the operator takes a pull out of the queue, they're the actor, and otherwise the server is.
- **A push changes one branch once, even if it has more than one new commit.** The record has these commits as objects, so a search for one of them finds it. With more than 50, it only has the latest 50, and the number of all. Otherwise, the record would get [too large](writing.md#limits). For an older one, search for the branch, which is an object too.
- **GitHub's own log, where there's one, shows afakt's app, or the owner of a stored token, as the actor.** Only afakt knows the workload behind a push, and the maker behind that one.

### Changes, releases, and incidents

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `changes.run-step` | A step or a way back alters a target | `act` | Change, attempt, step, target, and the grant |
| `releases.publish` | An attempt starts at a destination | `act` | Release, destination, channel, and the digests |
| `releases.withdraw` | A release leaves a destination, or afakt marks it as bad there | `after` | Release, destination, and the reason |
| `questions.answer` | The operator's answer allows a change or a publication that needs their yes | `change` | Question, the version that it allows, and how they proved that they're there |
| `incidents.contain` | The server stops, revokes, or isolates something for an incident | `after` | Incident, operation, target, and who asked |
| `product-logs.read` | Somebody gets logs of a product | `hand-over` | Product, environment, the time that they cover, and the incident or problem |
| `safe-mode.start` | Somebody or a fault puts afakt into [safe mode](../fdir/responses.md#safe-mode) | `after` | The reason |
| `safe-mode.end` | The operator ends it. The switch is a file outside the database | `act` | What was still active, and how they proved that they're there |

**A stop never waits for its record,** so each action here that takes something away is an `after`. A merge, a step, and a publication give something to others, and they wait.

### The audit log itself

| Action | Writer | When | Kind | Holds |
| --- | --- | --- | --- | --- |
| `audit.read` | Server | An operator queries or exports | [`after`](writing.md#kind-of-a-new-action) | Filter, and list, view, or export |
| `audit.expire` | Server | Records go because of their age | `change` | [Where the log begins now](storage.md#expiry), and the hashes of the rules that other records refer to |
| `audit.gap` | Both | A record is missing | `after` | Chain, start, end, number, and reason |
| `audit.close` | Both | A supervisor's chain ends, or the server ends cleanly | `after` | The reason |

## Classes

**Each action is of a class that the Open Cybersecurity Schema Framework (OCSF) already has.** A tool that knows OCSF finds a connection where it finds everybody's connections. The class and the activity come from the action's name, and a caller can't choose them.

| Actions | Class | Activity |
| --- | --- | --- |
| `network.connect`, `network.associate`, `ports.open` | [Network Activity](https://schema.ocsf.io/1.10.0/classes/network_activity) (4001) | `Open` for the intent, `Close` for the outcome, `Fail` if nothing opened, `Refuse` for a refusal |
| `network.resolve` | [DNS Activity](https://schema.ocsf.io/1.10.0/classes/dns_activity) (4003) | `Query` |
| `workloads.exec`, `workloads.debug`, `workloads.editor.start` | [Process Activity](https://schema.ocsf.io/1.10.0/classes/process_activity) (1007) | `Launch` for the intent, and for the outcome of something that never started. Otherwise, `Terminate` for the outcome |
| `sessions.create`, `sessions.delete` | [Authentication](https://schema.ocsf.io/1.10.0/classes/authentication) (3002) | `Logon`, `Logoff` |
| `afakt.start`, `afakt.update`, `workers.update` | [Application Lifecycle](https://schema.ocsf.io/1.10.0/classes/application_lifecycle) (6002) | `Start`, `Update` |
| `audit.expire`, `audit.gap`, `audit.close` | [Event Log Activity](https://schema.ocsf.io/1.10.0/classes/event_log_actvity) (1008) | `Delete`, `Other` with the text `gap`, `Stop` |
| Everything else, also `audit.read` | [API Activity](https://schema.ocsf.io/1.10.0/classes/api_activity) (6003) | `Create`, `Read`, `List`, `Update`, or `Delete`. The full name is in `api.operation` |

- **API Activity is for everything that somebody asks of afakt,** also when the request doesn't come over the API, such as a grant for the model gateway. OCSF has narrower classes for some of it. For example, the ones for accounts describe users and groups, and those for files describe files on a computer that the writer can see.
- **In a refusal, the activity is what somebody wanted,** except for connections, where OCSF has `Refuse`.
- **A refusal by the server is API Activity,** also for a command, because Process Activity needs a process. Only a refused sign-in keeps its class, Authentication.
- **Application Lifecycle needs `application`.** That's the program that starts or changes. Event Log Activity needs `log_name`, which is `afakt-audit`. In Authentication, `service` is afakt's server.
- **[`actions.yaml`](adding-an-action.md#list-of-actions) has the class and the activity of each action.**

## Refusals

A program can try the same forbidden address 64 times a second, all day. One record each would be 5.5 million (64 × 86,400), and would fill the disk that everyone shares.

- **The first refusal gets a record at once.**

- **The same one again only counts.** Same means the same action, actor, object, and rule or reason. For an unknown actor, the address counts as the actor. Once a minute, one record has the last refusal, the number of refusals, and the time of the first:

  ```json
  "count": 412,
  "start_time": 1766628840000,
  "end_time": 1766628900000
  ```

- **Each actor gets at most 100 records of refusals a minute,** the ones with a `count` included. After that, one `audit.gap` a minute has the number of the rest, with the reason `too-many`. All unknown actors share one limit.

- **`secrets.reveal` never counts together.** Each call has a record of its own, also a refused one. The answer to a refused call comes at once, and the next call waits a second.

## A normal day

These numbers are assumptions about one operator, with 100 launches a day of half an hour each, and each in a workload of its own. Each launch is the maker of a [build](../workloads/snapshots.md#the-build-workflow) that ends in a push. The numbers leave out the [record of each signature](../../../rfcs/0009-credential-brokering/signing.md#meaning-of-a-signature). Nobody has measured a real day.

**One launch, in the server's chain:**

| What | Records |
| --- | --- |
| `agent-tasks.create` or `agent-conversations.message` (proposed), and `certificates.issue` for its workload | 2 |
| The maker's workload: create with its outcome, and delete | 3 |
| For the hooks, and for the push, a workload from its snapshot: create with its outcome, delete, and `certificates.issue`, each | 8 |
| Grants of the secrets for the model, the maker's reading, and the push | 3 |
| GitHub: push and pull request, with an outcome each | 4 |
| **Sum** | **20** |

**One launch, in the chains of its supervisors:**

| What | Records |
| --- | --- |
| The maker: 30 names, looked up for the first time | 30 |
| The maker: 60 connections, with an outcome each | 120 |
| The maker: 5 different refusals, and 2 records for repeated ones | 7 |
| The other two workloads: 10 names, and 10 connections with an outcome each | 30 |
| The end of each of the three chains | 3 |
| **Sum** | **190** |

**Everything else in a day, in the server's chain:**

| What | Records |
| --- | --- |
| Commands by people: 50, with an outcome each | 100 |
| Changes through the API | 150 |
| Looks at files, transcripts, and output | 200 |
| Refreshes of two sign-ins, 24 each: a grant, and `secrets.rotate` with its outcome | 144 |
| A grant for each usage report: two accounts, 24 each | 48 |
| Values sent again after 5 restarts of the server, to 2 running workloads with one entry each | 10 |
| Previews and port forwards: 20, with an outcome each | 40 |
| Updates: 5 of the server (`afakt.update` with its outcome, `afakt.start`, `configuration.load`), and `workers.update` 5 times on 3 workers | 35 |
| Sign-ins, policies, settings, and queries of the log | 55 |
| Expiry | 1 |
| **Sum** | **783** |

**Together:**

| | Calculation | Records a day |
| --- | --- | --- |
| Supervisors | 100 × 190 | 19,000 |
| Launches | 100 × 20 | 2,000 |
| Everything else | | 783 |
| **Sum** | | **21,783** |

Nearly nine of ten records come from supervisors. [Storage](storage.md#growth) turns this into gigabytes.

## Open questions

- **Does afakt record every permitted connection of a workload?** Recommendation: yes. "What left this workload?" is the question that people ask after a break-in, and no other source answers it. The cheaper choice is one record for each destination and launch, with sums. It makes fewer records, and loses the times and the addresses.
- **Is the first lookup of a name enough?** Recommendation: yes. The connections have the times. A record for each lookup would only add how often a program asked.
