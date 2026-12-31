---
type: Architecture
title: Permission and access
description: Which changes may run without asking, and who decides about the others. Covers what's reserved for the operator, routine procedures, and the access for one attempt.
x-afakt-id: 01mayqehyqfhc98rsjqqze6x15
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:50:00Z"
tags: [afakt, change-management, permissions, architecture]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Permission and access

Most changes are small, happen often, and can be undone. They shouldn't have to wait for anybody. This page says which ones those are, and how an agent gets the access for one change and no more.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Who decides

Facts decide whether a change has to wait, and not how risky it sounds or how sure an agent is. The first row that fits is the one that counts:

| Fact | Who decides before the start |
| --- | --- |
| A step spends money | The operator |
| A step deletes something that nobody can bring back | The operator |
| A step alters what somebody may do or decide, such as a firewall rule | The operator |
| An agent [without the right to request changes](../work-management/agents.md#rights-of-each-kind) wrote the change | A reviewer, as in the last row |
| Every target is a [disposable](environments.md#environments) environment | Nobody |
| The change follows a [routine procedure](#routine-procedures) | Nobody |
| None of these | A [reviewer](../work-management/reviews.md) who had no part in writing the steps |

- **Reserved changes are those in the first three rows.** The operator gets one [question](../work-management/questions.md) for all its steps. It comes after the review and before the first step. The answer is for this version only.
- **A deletion is for the operator only if its [way back](changes.md#steps) is `none`.** A saved image, for example, is `remake`.
- **If a fact is unknown, the stricter row counts.** An agent can add a review or a question that a change doesn't need. It can't skip one.
- **[Containment](#containment) never waits.** To stop damage, an agent may stop, revoke, or isolate something at once. The review comes afterward.
- **There's no other rule for emergencies.** A review by an agent takes minutes, and changes for an incident go first.

The reviewer judges whether this version does what the change is for, what else uses its targets, and whether each way back would work.

## Routine procedures

A **procedure** describes one kind of change, such as bringing a release into a cluster. It has the steps with their checks and ways back, and the values to fill in. It also says which kinds of targets it's for, and which access it needs. It's a file in the [knowledge base](../project-management/products.md#knowledge-bases) of a product, so it changes through reviewed pulls.

A change that follows a procedure doesn't need new steps. Once the procedure is **routine**, it doesn't need a review either, because that has already happened. These conditions show that it can't do lasting harm:

1. Each step has the way back `undo` or `remake`.
2. If a check fails, a program starts the way back at once.
3. Its access ends at its targets, so it can't break anything else.
4. Both directions have worked with this version. One attempt succeeded, and another one went back. A drill in a disposable environment is enough for that.
5. It doesn't alter or delete data, credentials, networks, or firewall rules. DNS records belong to the network.
6. The operator has said yes to it, before the first change without a review. No agent can give that yes. It's needed again if a new version gets more access or more kinds of targets, or if the procedure stopped being routine. For the deployment of a release, and for going back to an earlier one, the operator has already given it.

**A merge alone never makes a procedure routine.** In the pull, another agent judges the steps, the ways back, and the access. Only the operator decides that it may run alone.

After two changes of the same kind, an agent proposes a procedure for the next ones. The number is a guess.

**Each change still has to fit.** Suppose that a release converts the data, and the one before it can't read the new form. Then the way back is missing, and this deployment needs a review although the procedure is routine.

### When it stops being routine

A procedure is routine because its safety net works. If that turns out to be wrong, afakt takes the permission away by itself, for every target:

- a way back didn't work,
- every check passed, and the change still turned out to be the cause of an incident,
- it altered something that isn't in its steps.

Its changes then need a review again. That ends when a pull has corrected the procedure, and the operator has said yes again. The new version has to meet the other conditions too.

**A failed check alone isn't a reason.** If the way back worked, the procedure did what it's for. A release with a defect says nothing about how afakt deploys releases.

## Access for one attempt

**An agent never gets a secret,** as everywhere [in afakt](../secrets/access.md#who-can-do-what). Without an attempt, the server does for it only the actions that an alarm allows, and [contains damage](#containment).

When an attempt starts, the part of the server that makes the attempt's own requests gets a [grant](../secrets/access.md#grants) for it:

| Part | Meaning |
| --- | --- |
| Attempt | What it's for |
| Targets | Where it counts |
| Operations | Which requests it allows, from the steps |
| End | With the attempt, or at a time limit. The way back is a part of the attempt |

**`operate` always gets a new agent,** which afakt creates once the change may start. The agent that wrote the steps can't execute them. The grant authorizes the separate `operate` agent for this attempt only. To try a step again, the same agent gets another launch.

- **A grant adds nothing to the workload's own traffic.** There, a request gets a credential only from the workload's approved [entries of `credentials`](../../../rfcs/0009-credential-brokering/index.md), which its proxy matches. What the agent can do that way depends on the entries and their tokens, and not on the attempt's steps.
- **The server's own operations are apart.** The server compares each request that it makes for the attempt with the grant. If it fits, the server records it and adds the credential.
- **A new secret never passes through an agent.** If the answer to a request contains a key, a program in the server makes that request. It stores the value, and the agent gets only the name.
- **For `prepare`, the grant covers only reading.**
- **A refusal is final.** The agent doesn't look for another way. The attempt goes back, and the steps get a new version that includes the access.

## Containment

To stop damage, the server has a fixed list of operations (proposed). At the request of a responder, it does one of them itself, but only at the targets of the incident. The incident shows each one, and a review follows.

| Operation | Who undoes it |
| --- | --- |
| Cancel a task, interrupt a conversation, stop a one-off workload, or end an attempt | Nobody. The work starts again after the [pause](../work-management/waiting.md#pauses) |
| End the grants of a launch, and take the values of its workload's entries back, so that its requests don't get a credential any more. Until [renewal and withdrawal](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) exist, only the end of the workload takes an entry's value back | Nobody. A new launch gets its own |
| [Block the network](../workloads/containment.md#steps) of a workload, or put it in quarantine | The operator |
| Put a [hold](environments.md#holds) on a target | Whoever ends the incident |
| [Withdraw a release](../release-management/publishing.md#withdrawals) | The operator, or a change with its review |
| Turn a product off in an environment | A [routine change](#routine-procedures), or one with its review |
| Start [safe mode](../fdir/responses.md#safe-mode) | The operator |

**To revoke means to end afakt's own grants.** No agent deletes or replaces a secret, and afakt can't revoke a credential at its vendor. Only the operator can.

## Missing parts

For models, afakt has this pattern already. For everything else that a change can alter, these parts are missing:

| Part | Today |
| --- | --- |
| Secrets for other services, such as a DNS provider or a cluster | The types that work today cover models and GitHub. afakt plans [types for other sites](../secrets/types.md#types) |
| A way to add them to requests | For a workload, its proxy with an [`http` entry](../../../rfcs/0009-credential-brokering/rules.md#http) (planned). For the server's operations, nothing |
| Limits for single requests | A [network policy](../workloads/network-policies.md) allows or refuses a connection. It has no rules for what a request does there |
| Grants for an attempt | They're for model requests and image pulls |
| Programs that make and delete a credential at a service | A person brings each value |
| Credentials that a product uses, and a way to bring them into its environment | A secret is only for afakt's own calls and for entries of workloads |
| Access that isn't HTTPS, such as SSH to a computer | None |

Until they exist, agents write and review the steps. Outside systems such as Argo CD carry them out with access of their own, and a person does the rest.

## Open questions

1. **Who decides about other steps that nobody can undo,** such as a message to all users? In the table, that's up to a reviewer. If the step reaches people outside the project, the proposal is to ask the operator.
2. **Do changes and alarms share one scale?** A response to an alarm has an [authority level](../../../terms/authority-level.md). The proposal is to use these here too. A change that doesn't wait would be `act-alone`, and one for the operator `ask-first` or `reserved`. The review by another agent would be a new level between them.
