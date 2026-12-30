---
type: Threat
title: "Data sent out by a guest (R8)"
sidebar:
  order: 8
description: "A program in a workload sends what it can read to a server of its choice."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcksesqsz1kcea711321
x-afakt-label: R8
x-afakt-threat-severity: high
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: high
x-afakt-layers: [L1, L4, L6]
x-afakt-asi: [T2, T24]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
---

# Data sent out by a guest (R8)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| High | `Possible` | High | L1, L4, L6 | T2, T24 | [TA1](../actors/hostile-guest-code.md) |

## Attack

Hostile code reads the files in the workload and what the user types into it. With `create --repo`, these files include a copy of the repository. It then connects to a server on the internet and sends them there. A lookup of a name can also have data in the name.

With an LLM profile, model requests are another way out:

- With a credential of its own, the request goes to somebody else's account at the same provider.
- With the user's credential, the request can make the provider's servers open an address that the attacker chose, if the provider offers that. The server passes on such a request unchanged.

An agent sends what it reads to the provider in any case, because that's how it works. Text that the agent reads on a website or in a package can also trick it into sending data elsewhere.

In the design, an entry of [`credentials`](../../architecture/workloads/network-credentials.md#git) lets every program of the workload read the private repositories that it covers, for as long as the instance has it. Hostile code can then send out more than the copy in the workspace. The proxy also passes on requests that match no entry, without the token. A program can then use a sign-in of its own there.

## Controls

None stops the sending. A copied repository has one commit and its history, without other branches or uncommitted files ([C18](../controls/only-the-checked-out-commit.md)). A guest can send every earlier commit too. Any secret in them goes with it, as do the authors' names and email addresses.

## Residual

Any public server can get the data, and afakt doesn't check what a program sends. Treat everything in a workload as something that can get out, such as its copy of private source code.

With an LLM profile, the supervisor logs each [connection](../assets/connection-log.md), up to a limit. In a workload without one, only the connections that fail get into a log. For model requests, the server's log has the time, the workload, the path, and the size of each request, but not its text. The guest chooses the path.
