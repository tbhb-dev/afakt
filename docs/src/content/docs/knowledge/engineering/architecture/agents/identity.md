---
type: Architecture
title: Agent identity
description: Which identities afakt has for agents and their launches, how each is proven, what a request from a workload counts as, which rights an agent has and when they change, and what main lacks.
x-afakt-id: 01mayhaqjmfg8aekfsw6zwv85z
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-28T14:38:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      effort: high
      at: "2026-12-28T14:38:00Z"
tags: [afakt, agents, architecture]
sidebar: {order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/launch-of-a-stream.yaml
    - ../../../../../../requirements/server/request-without-launch.yaml
    - ../../../../../../requirements/server/other-agent-new-workload.yaml
    - ../../../../../../requirements/server/token-after-launch.yaml
    - ../../../../../../requirements/supervisor/launch-token-outside-guest.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent identity

For a request from a workload, the server needs to know the workload and the launch that runs there. It also needs the launch's agent. [Workload identity](../workloads/identity.md) covers the workload. This page covers the launch, the agent, and what the request may do.

**The workload never knows its launch or its agent.** It proves which workload and which boot a request comes from. The agents layer looks up the rest in the server's own records.

## Identities

The server, the worker, and the workload have [SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/) IDs, which they [prove with certificates or tokens](../../../rfcs/0023-spiffe-identities/index.md#parties-and-identities). The agents layer adds two parties, in the same trust domain, `example.com` here:

| Party | ID | Proven by |
| --- | --- | --- |
| Agent | `spiffe://example.com/agent/ID` (proposed) | The server's records. A process never has a credential for it |
| Launch | `spiffe://example.com/agent/ID/launch/ID` (proposed) | The server's records, checked at each stream. The launch isn't in any certificate or token |

- **An agent is durable.** Its ID stays the same from one launch to the next, also for a retry. A permission on the agent's path follows it from launch to launch and from workload to workload.
- **A launch has no certificate and no token.** The server binds it to a stream when the stream opens, from its own records. A workload only shows [its own token](#the-workloads-token).

## Attribution of a request

Requests from the guest go to the server over the proxy's [connection](../../../terms/proxy-server-connection.md). With [tokens](#the-workloads-token), each request proves the workload and its instance, which is one boot. The agents layer adds these rules:

1. **A request belongs to the launch that's [bound](execution.md#the-binding) to its boot,** and to the agent of that launch. The launch's state may still say `Queued`, because it changes to `Running` a moment after the harness has started. See [launch of a stream](../../../../../../requirements/server/launch-of-a-stream.yaml).
2. **Without a bound launch, a workload that an agent has used gets `403 launch-not-running`.** That holds before the binding, after its end, and when the server doesn't find a launch. Only reports of its ports and its telemetry still go through. A leftover program would otherwise use the model for whoever created the workload, which would change the principal within one boot. See [request without a launch](../../../../../../requirements/server/request-without-launch.yaml).
3. **The server looks up the launch at each new stream.** The guest can't influence that lookup. When the launch ends, the server cancels its streams.
4. **A workload never gets more than its launch.** Only a workload that no agent has ever used makes requests of its own, which count for whoever created it. It has access to models through the LLM profile from its creation, as [Layers](index.md#layers) decides. After the end of a launch, what still runs in its last moments gains nothing.
5. **All programs in the guest count as one party.** During a launch, a command from `exec` acts as that launch too. The guest's kernel could tell them apart, but afakt doesn't trust the guest.
6. **Agents that an agent starts share its identity.** afakt shows which subagent did something if the harness reports it, and never grants a permission because of it.

The [rules for every request from a workload](../workloads/identity.md#from-the-workload-to-the-server) apply too. For example, afakt removes the guest's own credentials before a request goes on.

## Who is calling

In the web UI's design, `architecture/web-ui/auth.md` gives the server one small type for whoever sends a request. It has a kind and an ID. Each way in sets it, never the request. For agents, it looks like this (proposed):

| Way in | Kind | ID |
| --- | --- | --- |
| A workload's token | `workload` | The workload's ID and instance number, after the server has checked the token |

**A launch isn't a kind of caller.** For a route that needs it, such as the model gateway, the gateway for tools, or a call of `af` to the API, the agents layer looks up the launch that's bound to the caller's workload and boot. Its answer has the launch and its agent, and the route checks their rights too. That keeps launches out of the type. Only the agents layer knows them.

**A model request gets its launch this way.** The proxy sends it with its token for models, so the way in sets `workload` and the ID. Then the agents layer looks up the launch for the gateway. With one, the gateway records the launch with the use of the secret. Without one, the gateway refuses the request with `403 launch-not-running`, unless no agent has ever used the workload. Then it counts for the workload alone.

## Rights fixed at creation

afakt fixes an agent's rights when it creates the agent. It stores the agent's policy and grants, whom the agent acts for, and the providers that it may use, as a list of the IDs of LLM profiles (proposed). An ID, and not a name, keeps a profile that somebody deletes and creates again under the same name off the list. For a task, the rights can only shrink from then on. A revocation shrinks them. An alarm or a change to a policy that removes access does too. A conversation is the exception, because a [change of its profile](tasks-and-conversations.md#changes-of-a-conversations-profile) can add rights or take them away.

- **Each check allows only what both sets allow:** the stored one and the current policy. A later change to a policy never widens a running agent's rights.
- **An approval doesn't add a right.** Somebody who approves a request during a launch fulfills a condition that was already in the stored rights.
- **A retry, or a continuation after a pause, is a new launch of the same agent,** with the same rights. For a task, anything that needs wider rights is a new agent. Acting for somebody else always needs one.
- **[Network policies](../workloads/network-policies.md) has the rule for connections.** A connection has to pass the stored rules and the current ones.

## Providers

An agent may use more than one provider over its instances, and stays the same agent.

- **The list of accounts is one of the agent's rights.** It's `llmProfiles` in the [agent's profile](tasks-and-conversations.md#llm-profiles). A task's can only shrink. A conversation's changes with its profile.
- **Each instance has one account,** which [the server picks](execution.md#an-account-at-its-limit) from the list. Another account needs a new instance of the same workload, with the same files.
- **Each launch records its harness and provider, with its model.** The agent's ID alone no longer says who wrote something. The record takes the models from the requests that the LLM gateway sees (proposed), because a harness also uses others than the one in its [spec](spec/fields.md).
- **A review compares agents and providers.** The reviewer is another agent, on a provider that didn't help write the change. If one agent uses all three providers on a change, each of them helped write it, which leaves the review without a provider. The rules that the operator accepted recommend two at most for each change.
- **No harness loads another one's conversation.** After a switch, the new one gets what [the continuation policy](tasks-and-conversations.md#continuation-policy) says.

## One principal for each boot

A boot of a workload's virtual machine serves one agent from its start to its end, or no agent at all. The agents layer keeps this rule, and the workload doesn't need to know:

- **The server fixes the boot's principal in its own records.** It binds the launch to one instance of the workload before the boot, and the boot's first stream ties the boot to that launch. The server only ties a boot whose instance number is higher than any that it knew for this workload when it bound the launch. A late first stream of an older boot can't take the new launch. The host starts the virtual machine without knowing the agent, and only knows the instance's number.
- **Each launch gets a new instance.** The instance ends with the launch's program, and runs one launch at most. A resume from memory continues the same instance and launch. For a warm virtual machine, the agents layer's claim of the workload determines which agent the machine serves, because nothing of a workload has run in it before.
- **An agent's workload serves that agent alone.** Each new instance serves the same agent, also with [another account, user, or security level](../workloads/instances.md#provider-user-and-security-level). No process of an earlier launch remains, because the virtual machine is new. If its files are hostile, the agent only attacks itself. A conversation that [gains rights](../workloads/kept-files.md#added-rights) gives them to what's on its disks too.
- **Another agent always gets a new workload,** as [new workload for another agent](../../../../../../requirements/server/other-agent-new-workload.yaml) requires. The first agent of a workload that has run without one gets a new workload too. A process from that time would otherwise gain the agent's access.
- **Another agent gets only `/workspace`,** as a copy from a [snapshot](../workloads/snapshots.md#starting-from-one), with a new home folder from the image. The home folder has the harness's settings, its hooks, which run before the first turn, and the conversations. A hostile first agent could otherwise run code with the second one's rights, and a reviewer would get the maker's context. A new launch of the same agent keeps its home folder, and afakt [replaces its own files](../workloads/kept-files.md#files-that-a-boot-takes-fresh) there at each boot.
- **afakt treats the files from a snapshot as input that nobody has checked.**

The workload layer only has to number its boots, and to refuse streams from an older boot before a new one gets any access. Controls inside the guest, such as Landlock, keep honest launches tidy. They don't count against a hostile guest, root included.

## The workload's token

A token has the workload's ID and the number of its instance. [It doesn't say which launch or agent](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#claims) is asking. It comes with a [step after RFC-0019's first version](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps).

- **The supervisor gets the tokens from the server.** Each is for one service. It keeps the one for the workload API, and gives its proxy those that it needs, such as the one for models or for afakt's API. Only an instance with a `gitSigning` entry gets one for signatures.
- **The server checks each request's token,** its audience and whether the instance is current. Then it finds the launch that's [bound](execution.md#the-binding) to that instance in its own records.
- **The guest never gets a token.** [Launch token outside the guest](../../../../../../requirements/supervisor/launch-token-outside-guest.yaml) is the requirement for that, which RFC-0023 [widens to each token of a workload](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#requirements-and-controls).
- **After a launch ends,** the server refuses the workload's requests with `403 launch-not-running`. After an instance ends, its tokens stop working whatever their expiry says, and the server closes its open requests. RFC-0023 [changes the requirement](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#requirements-and-controls) [token after its launch](../../../../../../requirements/server/token-after-launch.yaml) to match.
- **Until tokens come, the server's records alone identify a launch.**

### The launch token

There's no launch token. The server [finds the launch](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#from-a-token-to-an-agent) in its record of the instance, if there is one.

## Telemetry

The supervisor's telemetry only has [the workload's ID](../workloads/identity.md#telemetry). The agents layer hands the workload a [trace context](https://www.w3.org/TR/trace-context/) when it requests the workload (proposed). That way, the supervisor's spans join the launch's trace without the launch's ID. The server adds `afakt.agent.id` and `afakt.agent_launch.id` to its own records of each stream.

## What main lacks

These come from the code on `main`:

- **The server takes a workload's ID from a header, without proof.** `internal/adapter/inbound/supervisorlink/serve.go` reads `Afakt-Workload-Id` and `Afakt-Profile` from each model request. Its only check is that the peer of `link.sock` runs as the server's own user (`sockets.SameUser`, wired in `internal/bootstrap/server/server.go`). `Gateway.Serve` in `internal/app/llmgateway/gateway.go` says that the caller vouches for the ID. Any program of that user can send any workload's ID with any LLM profile.
- **No model request belongs to a launch.** `llm.ModelScope` in `internal/domain/llm` has the workload's ID, the secret, and the provider's host. The gateway gets its secret through `GrantForProfile`, which doesn't record a launch. `GrantModelRequests`, which would record one in the audit log, has callers only in tests.
- **Launches live only in Temporal.** `AgentStarter` in `internal/adapter/outbound/temporalserver/agent.go` reads each launch from the workflow's history. No table in the server's database has launches. Migration `0019` dropped `workload_execs`, with its unused column `agent_launch_id`.
- **Agents have no ID,** and nobody has a SPIFFE ID or a token yet. Each boot already gets two self-signed certificates for the guest-supervisor connection, the host's and the guest's, from `guestconn.New` in `internal/support/guestconn/credentials.go`. In `afakt-next`, only the host has a certificate, which the server signs with the workload's SPIFFE ID. [Workload identity](../workloads/identity.md#in-the-first-iteration) lists what `main` has today.

## When something fails

| Failure | Result |
| --- | --- |
| A launch ends while a stream is open | The server closes the stream. New requests get `403 launch-not-running` |
| A late request of an earlier launch arrives on the same connection | The server checks the launch at each request. The request never gets the next launch's secret |
| The server doesn't find a bound launch for a stream | `403 launch-not-running`, unless no agent has ever used the workload. Reports of ports and telemetry still go through |
| The agents layer would put a second agent into a workload | It creates a new workload instead |
| A launch needs another account than the running instance has | It runs in a new instance of the same workload, with the same files |

## Tests that have to pass

- A launch ends while it has an open stream. The server closes the stream.
- A workload has two launches, in two instances. A late request on the first one's connection never gets the secret of the second.
- A change to a policy that would widen a running agent's rights changes nothing for it, and a change that narrows them applies at the next check.
- A launch of an agent with an LLM profile that isn't on the agent's list is refused before a workload starts.
- A model request arrives while the launch still shows as `Queued`, after its binding. It gets the launch's secret.
- A program that keeps running after its launch's end gets `403 launch-not-running` for a model request.
- A second agent on a snapshot of the first one's workspace finds none of the first one's home folder.
