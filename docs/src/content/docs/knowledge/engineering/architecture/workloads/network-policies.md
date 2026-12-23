---
type: Architecture
title: Network policies
description: The rules that allow or refuse a connection of a workload. Covers the rule table, its Cedar form, what a rule about a process may do, where each decision happens, and how new rules get to a running workload.
x-afakt-id: 01mag7aztgf29vtpfavnya6qht
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:27:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:27:19Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network policies

A network policy is a set of rules. They say which connections a workload may make, and who may connect to its ports. By default, a workload can connect to the whole public internet, and nobody can connect to the workload. Rules change that. An agent that only needs one forge can get access to that and nothing else.

**The decision always happens outside the guest.** An agent, or root in its virtual machine, can't change a rule or skip the check.

[Workload model](model.md) defines the terms. [Network egress](network-egress.md) and [Network ingress](network-ingress.md) describe the way of a connection. This page has the rules for both.

## Layers

A connection to the outside passes these checks in order. The first refusal ends it.

| Order | Layer | Who sets it | Where |
| --- | --- | --- | --- |
| 1 | Ports that a task may use. See [Container hardening](container-hardening.md) | Agent profile or launch | Guest |
| 2 | The floor of forbidden addresses. See [Network egress](network-egress.md) | Nobody. It's in the code | Supervisor |
| 3 | The rules on this page | Operator, agent profile | Supervisor |

- **Layer 1 only helps against mistakes.** A hostile guest can remove it. The layers on the host then still apply.
- **Layer 2 always wins.** A rule that allows `10.0.0.5` has no effect.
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
- **`forbid` wins over `permit`,** whatever the order of the rows.
- **Without a matching `permit`, the answer is no.** The default set has one row that permits everything above the floor. Removing that row turns the table into an allowlist.

### Where rows come from

| Source | What it can do |
| --- | --- |
| The deployment's policy | Any row |
| The agent profile, in `sandbox.egress` | Any row, for agents with this profile |
| A launch | Add `forbid` rows (proposed) |

**An agent never gets more rights after its creation.** At that moment, the server stores the rows with the agent. A connection has to pass these as well as the current ones. For that reason, a later change to a policy can only take rights away. Approving a request during a launch doesn't widen them either.

## Cedar

afakt compiles each row into a rule in [Cedar](https://docs.cedarpolicy.com/), a language for policies with a small, fast evaluator. Cedar is the only engine for rules. With two engines, afakt would have to define an order between them, and an audit record would have to say which one decided.

- **Each row gets a stable policy ID.** An audit record contains the ID, and it leads back to the row.
- **An operator can write Cedar directly** for rules that don't fit the table. The same checks apply.
- **A decision takes 1.5 to 9.3 microseconds.** Opening a connection takes at least 239, so a check for each connection doesn't matter. There's never a check for each packet.

The types below are a proposal. Nobody has run them through Cedar's validator yet.

### Principals

| Type | Attributes | Parents |
| --- | --- | --- |
| `Workload` | `id`, `profile`, `transparent` (may open IP streams), `owner` (a `User`) | `Group` |
| `Launch` | `id`, `agent`, `harness`, `state` | `Workload`, `Agent` |
| `Agent` | `id`, `profile` | `Group` |
| `User` | `id`, `email` | `Group` |
| `Group` | `name` | `Group` |

While a launch runs, it's the principal for all traffic of the workload. Otherwise, the workload is. [Workload identity](identity.md) explains why the guest can't influence this.

### Actions and resources

| Action | Question | Resource | Decided by |
| --- | --- | --- | --- |
| `resolve` | May it look up this name? | `Net::Name` | Supervisor |
| `connect` | May it open this TCP connection? | `Net::Endpoint` | Supervisor |
| `associate` | May it send UDP to this destination? | `Net::Endpoint` | Supervisor |
| `route` | May it open an IP stream? Each connection in it then needs `connect` or `associate` | `Net::Tunnel` | Supervisor |
| `inspect` | Does afakt decrypt this traffic? | `Net::Endpoint` | Supervisor |
| `inject` | May afakt add a credential here? | `Net::Endpoint` | Server (proposed) |
| `publish`, `unpublish` | May somebody open this port to the outside, or close it? | `Net::Listener`, `Net::Publication` | Server |
| `open` | May this person use the published port? | `Net::Publication` | Server |
| `share` | May somebody else get access? | `Net::Publication` | Server |

| Resource | Attributes |
| --- | --- |
| `Net::Name` | `name`, `record_type`, `internal` |
| `Net::Endpoint` | `protocol`, `name` (optional), `ip` (the address for the connection), `port`, `internal` |
| `Net::Tunnel` | `workload` |
| `Net::Listener` | `workload`, `protocol`, `port`, `loopback_only`, `declared` (whether the spec has this port) |
| `Net::Publication` | `workload`, `port`, `protocol`, `kind`, `created_by_user` or `created_by_launch`, `viewers`, `viewer_groups`, `state` |

`internal` marks names under `afakt.internal`. A name and an endpoint are different types, so that a rule about a lookup can't ask for an address that nobody knows yet.

### Context

| Key | Present for | Meaning |
| --- | --- | --- |
| `now` | All | The time |
| `policy_version`, `entities_revision` | Supervisor's decisions | Which rules and which data decided |
| `breaker` | `connect`, `associate` | `closed`, `open`, or `half-open`. See [Containment](containment.md) |
| `process` | Supervisor's decisions, if known | `path`, `sha256`, `ancestors`, `container`, `verified`. See [Process identity](process-identity.md) |
| `via` | `open` | `preview`, `forward`, or another kind of publication |
| `audience`, `expires` | `share` | For whom, and until when |
| `listener` | `publish` | The `path` and `container` of the program behind the port, as the guest reports it |

**An error refuses.** That includes an attribute that's missing and data that doesn't fit the types. Cedar itself [skips a rule that fails](https://docs.cedarpolicy.com/auth/authorization.html). A broken `forbid` could then end in a permission. For that reason, afakt looks at the errors that Cedar reports with its answer, and refuses the connection if it finds one.

## Rules about a process

The guest's kernel reports which program opened a connection, but a guest under an attacker's control can lie. Such a report can take a right away. It never gives one:

1. **A connection needs a `permit` that doesn't ask about the process.** Without one, it fails.
2. **A condition about the process is only valid in a `forbid`,** including its `unless` part.
3. **afakt refuses a `permit` that reads `context.process` or `context.listener`,** when it loads the rules. This applies to rows and to Cedar alike.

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

The first two rules belong together: without a report about the process, the second one refuses the API.

## Default rules for ports

[Network ingress](network-ingress.md) explains publications and shares. These rules come with afakt (proposed):

```text
// Owners control and use the ports of their own workloads.
permit (principal is User,
        action in [Net::Action::"publish", Net::Action::"unpublish", Net::Action::"open"],
        resource)
when { resource.workload.owner == principal };

// A launch may publish ports of its own workload.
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

// A launch can't share.
forbid (principal is Launch, action == Net::Action::"share", resource);
```

Some checks for ports are in the code, like the floor, and no rule can change them:

- A port doesn't open if its workload is in quarantine or released, or if afakt has suspended its publication.
- Public shares don't work unless the installation allows them.
- Each share has an end.
- A publication's address never belongs to another one later.

## Where decisions happen

**For connections to the outside, it's the supervisor.** It has its own copy of the rules, and of the data about its workload. Asking the server for each connection would add a round trip, and stop all traffic whenever the server is away. The proxy never decides, because it reads the guest's data and could be under the guest's control.

**For ports, and for all other requests, it's the server.** It evaluates rules for its API in its own process. The gateway for models uses the same evaluator.

**When the server opens a connection to a port,** the supervisor doesn't run a rule again. It applies the fixed limits that [Network ingress](network-ingress.md) describes.

## Rules for a running workload

![The server checks and signs the rules, and sends the signed revision to afakt-workload-proxy, which passes it to afakt-workload. That process checks the signature and then swaps the rules. Later, the proxy sends it a name, port, and protocol. The supervisor checks the floor first and the rules second. If both allow it, the supervisor connects to the internet. In either case, the proxy gets the result.](./network-policies.d2)

The server watches its store for changes, a [key-value bucket in NATS JetStream](https://docs.nats.io/nats-concepts/jetstream/key-value-store). It sends each supervisor the parts for its workload over the supervisor link (proposed).

- **A revision is complete.** It contains the rules together with their data, which means the workload with its groups and publications, and the running launch. The supervisor never mixes rules of one revision with data of another.
- **Both ends check it.** Before sending, the server checks the rules against the types, and against the ban on `permit` rules about processes. The supervisor repeats that before it uses them. If its check fails, it keeps the old revision and reports the error.
- **The server signs each revision** (proposed). The link ends in the proxy, which could be under the guest's control. With a signature, the proxy can hold back a revision but can't forge one. The signature covers the workload's ID, the number of the revision, and the time. The supervisor refuses a lower number than the one it has.
- **The guest doesn't see the rules,** and has no connection to the store. It only learns results. One of them is the list of programs that may use a name, which [Process identity](process-identity.md) describes.

### Effect on open connections

1. New connections follow it from now on.
2. Open connections go through the check again. The supervisor closes those that a rule now refuses, and writes an audit record with both revisions.
3. Then it reports its revision to the server, where an operator can see which supervisors are behind the others.

The end of a launch is such a change. The launch disappears from the data, and its connections close.

### Freshness

When an operator takes a right away, the news might not arrive, because the link is down or the proxy doesn't pass it on. The workload must not keep the right forever. For this, the supervisor has a timer, the **freshness lease**. It lasts 5 minutes (proposed). Each signed revision restarts it, as does a signed heartbeat from the server every minute (proposed).

| Timer | External connections | Internal names |
| --- | --- | --- |
| Running | By the current rules | Work |
| Expired | New ones fail. Open ones close | Work, if the link does |

The same limit applies to saved answers from name lookups, and to connections into the workload.

**The timer never opens anything.** If a missing server meant open rules, an attacker would only have to cut the link.

**With `--local`, there's no timer.** A local workload doesn't get rules from a server. Only the floor applies, and it can't go out of date. If a local workload uses the server's gateway for models, the rules for that are in the server.

## Traffic that afakt decrypts

Encryption hides the contents of a connection from the rules. That leaves a gap: after connecting to an allowed address, a program can request another site from the same server.

**For a destination with `inspect`,** the proxy decrypts the traffic. To do that, it gets a certificate for the name from the supervisor, and [Network credentials](network-credentials.md) describes why the guest trusts it. Now the breaker can see HTTP errors, and the proxy checks that each request is for the name that the rule allows.

- **It's off by default,** and each destination needs its own rule.
- **A running workload can't get a new name** (proposed). The guest only trusts afakt's certificates for the names from its boot. If a revision adds `inspect` for another name, the supervisor refuses connections to it. A new workload can use it.
- **Some programs fail with it.** They accept only the real certificate of their site.
- **HTTP/3 to such a destination fails,** so that programs go back to TCP.

**A profile that has to keep data in** needs more than a list of names (proposed). It turns on `inspect` for each allowed name, and refuses connections to plain addresses, UDP, IP streams, and public DNS services. Even then, an allowed site can receive data.

## Audit

| Record | When | If writing it fails |
| --- | --- | --- |
| A permitted connection | Before connecting | The connection fails |
| A refused connection | After the decision | It's refused anyway |
| A connection that closes | At its end, with the number of bytes | It closes anyway |
| A new revision | When the supervisor starts to use it | The change happens anyway |

**A missing record can stop a grant, and never a refusal.** Otherwise, a full disk would keep a connection open that an operator wants closed. Each record has the workload, the launch, the policy ID, and both version numbers.

There's one record for each connection. Requests inside a connection only show up in telemetry.

## When something fails

| Failure | Result |
| --- | --- |
| A rule has a mistake | The server refuses it when an operator saves it |
| The supervisor refuses a revision | It keeps the last one until the freshness lease ends. The server shows the error |
| The link to the server breaks | The last rules apply for up to 5 minutes. After that, only internal names could work, and they need the link too |
| The proxy holds back or changes a revision | The same |
| Evaluating a rule fails | The connection fails |

## Tests that have to pass

- A rule about a process, without a process in the request.
- A `forbid` that fails while Cedar evaluates it, next to a matching `permit`. The connection has to fail.
- A wrong hash with the right path.
- `my-github.com` against `*.github.com`.
- Overlapping rows, with `permit` and `forbid` for the same destination.
- A `permit` that reads `context.process`. Loading it has to fail.
- A `permit` for an address on the floor. The connection has to fail.
- A revision with a wrong signature, one for another workload, and an older one.
- A launch that ends while it has open connections.

## In the first iteration

**A workload has no network,** so there's nothing to decide. [No network](../../security/guarantees/no-network.md) has the guarantee.

When networking comes, the floor is its only rule. Rows, Cedar, and revisions follow later. For `--local`, the floor alone is the final design.

## Open questions

- **How do new rules get to the supervisor?** Recommendation: the server watches the store and sends them over the supervisor link, as this page describes. If each supervisor watched the store itself, it would need an account there, with rights that keep it away from the data of other workloads.
- **How does the supervisor know that a revision is real?** Recommendation: a signature by the server. As the alternative, revisions could come through the worker and the control socket, but then no rule could change while the worker is down.
- **How long is the freshness lease?** Recommendation: 5 minutes. A shorter one stops workloads during each update of the server.
- **What does a profile without `sandbox.egress` mean?** Today's answer is open access above the floor. Recommendation: keep that, and show it when somebody creates an agent.
- **Does Cedar also decide which tools an agent may use over the Model Context Protocol?** Recommendation: yes, with types of its own, when that gateway comes.
- **Do the types and the default rules pass Cedar's validator?** Recommendation: run them through the [Go version of Cedar](https://github.com/cedar-policy/cedar-go) before building on them. The calculation with `offset` needs a test of its own.
- **Does a grant wait for its audit record?** Recommendation: yes, with a record on the host's disk that goes to the server later. Measure first how much time that adds to a connection.
