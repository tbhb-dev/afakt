---
type: Architecture
title: Network policies
description: The rules that allow or refuse a connection of a workload. Covers the rule table, its Cedar form, what a rule about a process may do, where each decision happens, how new rules get to a running workload, and what goes into the audit log.
x-afakt-id: 01mag7aztgf29vtpfavnya6qht
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:53:12Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:53:12Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 20}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/supervisor/allowed-destination.yaml
    - ../../../../../../requirements/supervisor/refused-connection.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network policies

A network policy is a set of rules. They say which connections a workload may make, and who may connect to its ports. By default, a workload can connect to the whole public internet, and nobody can connect to the workload. Rules change that. An agent that only needs one forge can get access to that and nothing else.

**The decision always happens outside the guest.** Whatever an agent, or root in its virtual machine, does inside the guest, the rules stay as they're written. Only a guest that [takes over the proxy](#where-decisions-happen) gets past them. The [workload proxy](supervision.md) makes the decision for connections to the outside, and the server for ports and its API. This page describes the approved design, and [In the first iteration](#in-the-first-iteration) says what `main` does today.

[Workload model](model.md) defines the terms. [Network egress](network-egress.md) and [Network ingress](network-ingress.md) describe the path of a connection. This page has the rules for both.

## Layers

A connection to the outside passes these checks in order. The first refusal ends it.

| Order | Layer | Who sets it | Where |
| --- | --- | --- | --- |
| 1 | Ports that a task may use. See [Container hardening](container-hardening.md) | Agent profile, or the request that creates the task or conversation | Guest |
| 2 | The [built-in deny list](network-egress.md#built-in-deny-list) | Nobody. It's in the code | Workload proxy |
| 3 | The rules on this page | Operator, agent profile | Workload proxy |

- **Layer 1 only helps against mistakes.** A hostile guest can remove it. The layers on the host then still apply.
- **Layer 2 always wins over Cedar rules.** A Cedar rule that allows `10.0.0.5` has no effect. Passing `--allow-private` allows a connection to a private IPv4 address (RFC 1918) and port in the worker's network (proposed). Anyone permitted to create a workload on the server can pass the option. In the first version, that's limited to the server's own user, since that user's programs open the socket. Once other people have access, the server refuses the option from them until a policy allows it. The proxy applies the exception, and the host's own addresses stay refused.
- **The security preset of a container** doesn't change any of these layers.

## Rule table

An operator writes rules as a table, like those of a firewall:

| Column | Values |
| --- | --- |
| Action | `permit` or `forbid` |
| Protocol | `tcp`, or `udp` for the User Datagram Protocol (UDP) |
| Destination | A name, a CIDR range, or both |
| Ports | Single ports or ranges |
| Process | Optional. Only in a `forbid` row. See [Rules about a process](#rules-about-a-process) |

- **A name is exact, or starts with `*.`** The wildcard stands for one or more whole labels. `*.github.com` matches `api.github.com`, but neither `github.com` nor `my-github.com`. Regular expressions aren't possible, because mistakes in them are hard to see.
- **A name says where a connection goes,** and not what's in it. With UDP, a program can send any data to an allowed name. See [UDP streams](network-egress.md#udp-streams).
- **`forbid` wins over `permit`,** whatever the order of the rows.
- **Without a matching `permit`, the answer is no.** The default set has one row that permits everything that isn't on the built-in deny list. Removing that row turns the table into an allowlist.

### Where rows come from

| Source | What it can do |
| --- | --- |
| The deployment's policy | Any row |
| The agent profile, in `sandbox.egress` | Any row, for agents with this profile |
| The request that creates a task or conversation | Add `forbid` rows for its agent (proposed) |

**A task's agent never gets more rights after its creation.** When somebody creates a task or conversation, the server creates the agent in the same step, and stores the rows with it. A connection has to pass these as well as the current ones. For that reason, a later change to a policy can only take rights away. That holds for both types. Approving a request during a launch doesn't widen them either.

**A conversation can gain rights only through a recorded [change of its profile](../agents/tasks-and-conversations.md#changes-of-a-conversations-profile).** The operator or the conversation's creator makes it, never the agent itself, and nobody can grant more than they have. The server never adds rights during a turn. It ends the instance after the turn, and the next one has them. Rights that the change takes away go at once.

## Cedar

afakt compiles each row into a rule in [Cedar](https://docs.cedarpolicy.com/), a language for policies with a small, fast evaluator. Cedar is the only engine for rules. With two engines, afakt would have to define an order between them, and an audit record would have to say which one decided.

- **Each row gets a stable policy ID.** An audit record contains the ID, and it leads back to the row.
- **A row with a process becomes a `forbid`,** and never a `permit`.
- **An operator can write Cedar directly** for rules that don't fit the table. The same checks apply.
- **A decision takes 1.5 to 9.3 microseconds** in a test. Opening a connection takes 239 microseconds to 1.8 milliseconds, so a check for each connection doesn't matter. There's never a check for each packet.
- **Ranges use Cedar's type for IP addresses,** with `isInRange`. Names use `like`, where `*` is the only wildcard.

**Each place that decides has a namespace of its own,** which keeps their types apart. This page has `Net`. The server's API, the LLM gateway, and the gateway for the Model Context Protocol follow with `Api`, `Llm`, and `Mcp` (proposed). They share the principals.

The types below are a proposal. Nobody has run them through Cedar's validator yet.

### Principals

| Type | Attributes | Parents |
| --- | --- | --- |
| `Workload` | `id`, `profile`, `transparent` (may open IP streams), `owner` (a `User`) | `Group` |
| `Launch` | `id`, `agent`, `harness` (`claude`, `codex`, or `agy`), `state` | `Workload`, `Agent` |
| `Agent` | `id`, `profile` | `Group` |
| `User` | `id`, `email` | `Group` |
| `Group` | `name` | `Group` |

While a launch runs, it's the principal for all traffic of the workload. Otherwise, the workload is. [Workload identity](identity.md) explains why the guest can't influence this.

### Actions and resources

| Action | Question | Resource | Decided by |
| --- | --- | --- | --- |
| `resolve` | May it look up this name? The answer comes before any query leaves the host | `Net::Name` | Proxy |
| `connect` | May it open this TCP connection? | `Net::Endpoint` | Proxy |
| `associate` | May it send UDP to this destination? | `Net::Endpoint` | Proxy |
| `route` | May it open an IP stream? Each connection in it then needs `connect` or `associate` | `Net::IpStream` | Proxy |
| `inspect` | Does afakt decrypt this traffic? | `Net::Endpoint` | Proxy |
| `inject` | May afakt add a credential here? | `Net::Endpoint` | Proxy |
| `publish`, `unpublish` | May somebody open this port to the outside, or close it? | `Net::Listener`, `Net::PublishedPort` | Server |
| `open` | May this person use the published port? | `Net::PublishedPort` | Server |
| `share` | May somebody else get access? | `Net::PublishedPort` | Server |

| Resource | Attributes |
| --- | --- |
| `Net::Name` | `name`, `record_type`, `internal` |
| `Net::Endpoint` | `protocol`, `name` (optional), `ip` (the address for the connection), `port`, `internal` |
| `Net::IpStream` | `workload` |
| `Net::Listener` | `workload`, `protocol`, `port`, `loopback_only`, `declared` (whether the spec has this port) |
| `Net::PublishedPort` | `workload`, `port`, `protocol`, `kind`, `created_by_user` or `created_by_launch`, `viewers`, `viewer_groups`, `state` |

`kind` is `preview`, `forward`, or `editor`. Later, there are also `service`, for another workload, and `mcp`, for a server that the gateway for the Model Context Protocol uses. Each `Net::PublishedPort` has one of the two attributes for the creator, and never both, because Cedar has no attribute with a choice of two types. `viewers` and `viewer_groups` have the owner and everybody with a valid share. The server calculates them again when a share begins or ends.

`internal` marks names under `afakt.internal`. A name and an endpoint are different types, so that a rule about a lookup can't ask for an address that nobody knows yet. The proxy makes both for each request and doesn't store them.

### Context

| Key | Present for | Meaning |
| --- | --- | --- |
| `now` | All | The time |
| `policy_version`, `entities_revision` | Proxy's decisions | Which rules and which data decided |
| `breaker` | `connect`, `associate` | The state of the circuit breaker: `closed`, `open`, or `half-open`. See [Containment](containment.md#circuit-breakers) |
| `process` | Proxy's decisions, if known | `path`, `sha256`, `ancestors`, `container`, `verified`. See [Process identity](process-identity.md) |
| `via` | `open` | `preview`, `forward`, or `editor`. Later also `service` and `mcp` |
| `audience`, `expires` | `share` | `signed-in`, `external`, or `public`, and until when |
| `listener` | `publish` | The `path` and `container` of the program behind the port, as the guest reports it |

**An error refuses.** That includes an attribute that's missing and data that doesn't fit the types. Cedar itself [skips a rule that fails](https://docs.cedarpolicy.com/auth/authorization.html). A broken `forbid` could then end in a permission. For that reason, afakt looks at the errors that Cedar reports with its answer, and refuses the connection if it finds one.

## Rules about a process

The guest's kernel reports which program opened a connection, but a guest under an attacker's control can lie. Such a report can take a right away. It never gives one:

1. **A connection needs a `permit` that doesn't ask about the process.** Without one, it fails.
2. **A condition about the process is only valid in a `forbid`,** including its `unless` part.
3. **afakt refuses a `permit` that reads `context.process` or `context.listener`,** when it loads the rules. This applies to rows and to Cedar alike, and to `inject` as well. The name of a program can never pick a secret.

A lie can then switch off a `forbid`, and the program gets what the workload may do anyway.

```text
// Any program may use GitHub.
permit (principal, action == Net::Action::"connect", resource)
when { resource has name && resource.name like "*.github.com" && resource.port == 443 };

// Only one known build of gh may use its API.
forbid (principal, action == Net::Action::"connect", resource)
when { resource has name && resource.name == "api.github.com" }
unless { context has process && context.process.verified
         && context.process.sha256 == "<hash of gh>" };

// UDP only to a name, and only on port 443.
forbid (principal, action == Net::Action::"associate", resource)
unless { resource has name && resource.port == 443 };
```

You need the first two rules together: without a report about the process, the second one refuses the API.

## Default rules for ports

[Network ingress](network-ingress.md#published-ports) explains published ports and shares. These rules come with afakt (proposed):

```text
// Owners control and use the ports of their own workloads.
permit (principal is User,
        action in [Net::Action::"publish", Net::Action::"unpublish", Net::Action::"open"],
        resource)
when { resource.workload.owner == principal };

// An agent may publish ports of its own workload.
permit (principal is Launch,
        action in [Net::Action::"publish", Net::Action::"unpublish"],
        resource)
when { principal in resource.workload };

// People with a valid share may look.
permit (principal is User, action == Net::Action::"open", resource)
when { (principal in resource.viewers || principal in resource.viewer_groups)
       && ["preview", "forward"].contains(context.via) };

// Owners share with signed-in people, for 7 days at most.
permit (principal is User, action == Net::Action::"share", resource)
when { resource.workload.owner == principal && context.audience == "signed-in"
       && context.expires < context.now.offset(duration("7d")) };

// An agent can't share.
forbid (principal is Launch, action == Net::Action::"share", resource);

// The program behind a port can only take a right away: never publish a database.
forbid (principal, action == Net::Action::"publish", resource)
when { context has listener && context.listener.container like "*postgres*" };
```

For the [editor](network-ingress.md#editor), there are three more `forbid` rules (proposed). Nobody can `share` an editor, and an agent can't `unpublish` it. `open` with `via` set to `editor` needs the permission `workloads.editor.start`. They come with the editor, and not before.

`external` and `public` shares have no rule here. To allow them, a deployment adds a `permit`.

Some checks for ports are in the code, like the built-in deny list, and no rule can change them. [Network ingress](network-ingress.md#decisions-and-records) lists them.

## Where decisions happen

| Where | Decides | For whom | When |
| --- | --- | --- | --- |
| Workload proxy | May this workload look up this name, or reach this name, address, and port? For an internal name, may it reach that service at all? | The running launch, or the workload | When a connection or stream starts |
| Server, at its API | May they do this with this object? That includes the workload's ports | People, launches, workloads, supervisors, and others | At each request |
| Gateways in the server (proposed) | Which profile an agent may use for models. Which tools it may call over the Model Context Protocol, later | The launch | At each request |

**For connections to the outside, it's the workload proxy.** It has a copy of the rules, and of the data about its workload. Asking the server for each connection would add a round trip, and stop all traffic whenever the server is away. The proxy also reads the guest's data, so a guest that takes it over can skip these rules. The operator [accepts that](../../../rfcs/0019-workload-trust-boundary/threat-model.md#accepted-risks). Until the proxy has a sandbox, such a guest has the rights of the user's account.

**For ports, and for all other requests, it's the server.** It evaluates rules in its own process. The LLM gateway uses the same evaluator (proposed).

**The worker doesn't decide anything here.** It has neither the rules nor an evaluator.

**A rule can forbid `llm.afakt.internal` too** (proposed). That ends the model access of a launch, and it's the operator's choice.

**The server doesn't run `open` for each HTTP request.** It does so when it makes the code for a preview, when a preview session starts, and for each new connection. A session can use an answer for up to 30 seconds. [Network ingress](network-ingress.md#decisions-and-records) has the points for each rule.

**When the server opens a connection to a port,** the proxy doesn't run a rule again. It applies the fixed limits that [Network ingress](network-ingress.md) describes.

## Rules for a running workload

![The server checks the rules and sends a revision to afakt-workload over the supervisor-server connection. That passes it on to afakt-workload-proxy, which checks it and then swaps the rules. For each connection, the proxy checks the built-in deny list first and the rules second. If both allow it, the proxy connects to the internet.](./network-policies.d2)

The server watches its store for changes, a [key-value bucket in NATS JetStream](https://docs.nats.io/nats-concepts/jetstream/key-value-store). Over the supervisor-server connection, it sends each supervisor the parts for its workload. The supervisor passes them on. Network rules in the proxy are a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), with a design of their own.

- **A revision is complete.** It has the rules together with their data, which means the workload with its groups and published ports, and the running launch. The proxy never mixes rules of one revision with data of another.
- **A workload only gets the parts for itself.** The server picks them by what [proves who the supervisor is](identity.md#from-the-workload-to-the-server), and not by anything else in a request. Neither process on the host has an account at the store.
- **Both ends check it.** Before sending, the server checks the rules against the types, and against the ban on `permit` rules about processes. The proxy repeats that before it uses them. If its check fails, it keeps the old revision and reports the error.
- **A revision isn't signed.** It comes over the encrypted connection that the supervisor opens. A signature would only guard against a proxy under the guest's control, and such a proxy could skip the rules anyway. Each revision has the workload's ID and a number. The proxy refuses a lower number.
- **The guest doesn't get the rules,** and has no connection to the store. It gets the answers to its requests. The answer to a name lookup includes the programs that may use the name, as [Process identity](process-identity.md) describes.

### Effect on open connections

When the proxy starts to use a new revision:

1. New connections and lookups follow it from now on. Saved answers from earlier lookups go through the check again.
2. Open connections and UDP streams go through the check again too, with what the guest asked for at their start. If a rule now refuses one, the proxy closes it, and its audit record has the reason and the version of the rules.
3. Then the workload reports its revision to the server, where an operator can see which ones are behind the others.

The end of a launch is such a change. Once the launch has disappeared from the data, no new connection counts as the launch's, and its open ones close.

**For ports, the server does the same with `open`.** It first closes the connections that a change no longer allows on its own side. When the revision arrives, the proxy closes the guest's side.

### Age limit of the rules

When an operator takes a right away, the news can't arrive over a broken supervisor-server connection. The workload mustn't keep the right forever. For this, rules have an age limit, as saved pages have in a web cache. It's 5 minutes (proposed). The supervisor's timer starts when the connection ends or HTTP/2's own `PING` on it has no answer, and not at the last message from the server. When the timer runs out, the supervisor tells the proxy. While the connection is up, a change applies as it arrives. The [values of entries](../../../rfcs/0019-workload-trust-boundary/credentials.md#while-the-server-is-away) have the same timer.

| Timer | External connections | Internal names |
| --- | --- | --- |
| Not started, or running | By the last rules | Work |
| Expired | New ones fail. Open ones close | Work, if the proxy-server connection does |

The same limit applies to saved answers from name lookups, and to connections into the workload.

**The timer never opens anything.** If a missing server meant open rules, an attacker would only have to cut the supervisor-server connection.

## Traffic that afakt decrypts

Encryption hides the contents of a connection from the rules. That leaves a gap: after connecting to an allowed address, a program can request another site from the same server. With UDP, the gap is wider, because afakt can't tell HTTP/3 from other data.

**For a destination with an entry of [`credentials`](network-credentials.md#entries-of-credentials),** the proxy decrypts the traffic, to add the credential. It signs a certificate for the name with the workload's authority, and [Network credentials](network-credentials.md#certificates-for-the-proxy) describes why the guest trusts it. Decryption also lets the circuit breaker see HTTP errors. Each request has to be for the connection's name, which the proxy checks. The entry is enough, without a rule of its own, because the default rules permit `inspect` and `inject` for it.

A policy can only take something away:

| Rule | Result at the destination |
| --- | --- |
| `forbid` on `connect` | The proxy refuses the connection |
| `forbid` on `inspect` | The connection passes unread, without the credential |
| `forbid` on `inject` | The request goes without the credential |

- **A rule can't add a name to the authority.** Its names are the internal ones and those of the entries. For that reason, a rule can't make afakt decrypt another destination.
- **A running instance can't get a new name.** The guest only trusts afakt's certificates for the names from its boot, and a new entry needs a new instance.
- **Some programs fail with it.** They accept only the real certificate of their site.
- **HTTP/3 to such a destination fails,** so that programs go back to TCP.

**A profile that has to keep data in** needs more than a list of names (proposed). [Containment](containment.md#a-profile-that-keeps-data-in) has the list. It asks the proxy to decrypt every allowed destination. The design of the network rules still has to say how the authority gets those names.

## Audit

| Record | When | If writing it fails |
| --- | --- | --- |
| The first lookup of a name in a launch, or while none runs. [Later ones](../audit/actions.md#network) have none | Before the query leaves the host | The lookup fails |
| A permitted connection | Before connecting. The host's disk has it by then | The connection fails |
| A refused lookup or connection | After the decision. The same one again [only counts](../audit/actions.md#refusals) | It's refused anyway |
| A connection that closes | At its end, with the number of bytes | It closes anyway |

**A missing record can stop a grant, and never a refusal.** A full disk would otherwise keep a connection open that an operator wants closed. Each record has the workload, the launch, the policy ID, and the version of the rules. A new revision doesn't have a record here, because the change of the rules has one in the server. If the guest has sent [process information](process-identity.md#process-information), that's in it too, as a [claim](../audit/claims.md) of the guest. Records never change later. [If somebody else changes one, it shows](../audit/integrity.md).

Each connection has two records: one from its start, and one from its end. Requests inside a connection only show up in telemetry, apart from the proxy's line for a request [with an entry](network-credentials.md#audit). The proxy gives the content of each record. The supervisor [numbers, stores, and sends it](../../../rfcs/0019-workload-trust-boundary/processes.md#records-and-logs). The server signs its own chain, and the supervisor doesn't sign. A connection doesn't close because the server lacks a record. [Record and effect](../audit/writing.md#from-a-supervisor-to-the-server) describes how the records get to the server.

## When something fails

| Failure | Result |
| --- | --- |
| A rule has a mistake | The server refuses it when an operator saves it |
| The proxy refuses a revision | It keeps the last one. The server shows the error |
| The supervisor-server connection ends, or a `PING` on it has no answer | The last rules apply for up to 5 minutes. After that, only internal names could work, over the proxy-server connection |
| A guest takes over the proxy | The guest can skip the rules, which the operator [accepts](../../../rfcs/0019-workload-trust-boundary/threat-model.md#accepted-risks) |
| Evaluating a rule fails | The connection fails |

## Tests that have to pass

- A rule about a process, without a process in the request. If the rule needs one, the connection has to fail.
- A `forbid` that fails while Cedar evaluates it, next to a matching `permit`. The connection has to fail.
- A wrong hash with the right path.
- `my-github.com` against `*.github.com`.
- Overlapping rows, with `permit` and `forbid` for the same destination.
- A request for another name on an open connection to a destination that afakt decrypts. The tests use another `Host`, a redirect to another site, and another name for the same server. Each has to fail.
- An HTTP/3 connection to such a destination has to fail. A connection to its bare address doesn't get a credential.
- A `permit` that reads `context.process`. Loading it has to fail.
- A `permit` for an address on the built-in deny list. The connection has to fail.
- A revision for another workload, and an older one.
- A launch that ends while it has open connections. They have to close.
- A request for the rules or the data of another workload. The server has to refuse it.
- A supervisor-server connection that stays open and no longer answers a `PING`. After 5 minutes, the external connections have to close.

## In the first iteration

On `main`, the first iteration has these differences:

- **A local workload connects to every public address over TCP and on any port.** That doesn't depend on an LLM profile. It gets to its model only if a person chose a profile for it.
- **The built-in deny list is the only rule.** There's nothing else to decide, and no setting turns the access off.
- **In the released programs, the supervisor applies it,** because they have no workload proxy. In the new programs of [RFC-0018](../../../rfcs/0018-module-layout/index.md), `afakt-workload-proxy-next` applies it.
- **Rows, Cedar, revisions, and audit records follow later.**

## Open questions

- **What's the age limit of the rules?** Recommendation: 5 minutes. A shorter one stops workloads during each update of the server.
- **What does a profile without `sandbox.egress` mean?** With the default set, such a profile gives open access, apart from the built-in deny list. Recommendation: keep it that way, and show it when somebody creates a task or conversation.
- **Does Cedar also decide which tools an agent may use over the Model Context Protocol?** Recommendation: yes, with `Mcp::Tool` and `Mcp::Server` as its types, when that gateway comes.
- **Do the types and the default rules pass Cedar's validator?** Recommendation: run them through the [Go version of Cedar](https://github.com/cedar-policy/cedar-go) before building on them. The calculation with `offset` needs a test of its own.
- **Does a grant wait for its audit record?** Recommendation: yes, with a record on the host's disk that goes to the server later. On Linux, writing to the disk [took between 0.4 and 6 ms](../audit/writing.md#cost-of-a-sync). A Mac needs a measurement too.
