---
type: RFC Page
title: The proxy
description: How a value gets to the proxy that adds it, which code the proxy shares with the LLM gateway, what gets built first, and the alternatives with their prices.
x-afakt-id: 01mb1eqq5ret2r5f761xpq4bfz
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets]
sidebar: {label: The proxy, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The proxy

## Who adds the credential

**The proxy does, and it calls the site itself.** It ends the session of a program and compares each request with the instance's entries. A matching one gets the credential.

1. At the start, the supervisor requests the values of its instance from the server.
2. afakt finds the instance in the server's own record. For each secret, it checks the right to use it and its host names. From the step with [renewal and withdrawal](../0019-workload-trust-boundary/steps.md#the-steps) on, it also writes the audit record of the grant.
3. With the answer, the supervisor passes the values on to the proxy, through the supervisor-proxy pipe. It doesn't keep a copy.
4. In the proxy, a value is only in memory, and only for requests that match its entry.

- **Requests don't go through the server,** also the matching ones. A private clone goes straight from the proxy to the site.
- **The proxy is on the trusted side.** A guest that compromises it anyway gets the values of its own workload. The operator [accepts that](../0019-workload-trust-boundary/threat-model.md#accepted-risks).
- **Not every site has short-lived credentials.** A stored token is then as dangerous as its own rights and its end date make it. [The kinds for GitHub](../0019-workload-trust-boundary/credentials.md#kinds-for-github) compares the two there.

[RFC-0019](../0019-workload-trust-boundary/index.md) describes the two processes and their connections, and also [renewal, withdrawal, and an outage of the server](../0019-workload-trust-boundary/credentials.md#renewal).

## One proxy with the LLM gateway

**All brokered traffic uses one listener with one certificate authority.** The LLM gateway remains a handler of its own. Its requests go on to the server, because it does [more than add a credential](rules.md#model-accounts-and-llmprofile).

| Today | Then |
| --- | --- |
| The model endpoint of the supervisor: the certificate authority, `Dial` with its limits, the encryption, and the loop that reads and answers requests | One brokering proxy with a table of host names, each with its handler. `llm.afakt.internal` is one of them. For the names in entries, it accepts version 1.2 of the protocol too |
| The client of the server's socket, with its checks of stalls | The same, for model requests |
| The parser of a request's head, and the one of a body in the LLM gateway | One shared parser of requests |
| The rest of the LLM gateway | Unchanged |
| The client to the sites of model providers | The proxy gets one of its own. It keeps connections apart by entry and secret version |
| The dialer of the supervisor | A dialer in the proxy that sends the names in entries to their handler, and everything else to the site |
| Matching a path | A package without I/O |

New names for the packages follow their new jobs, and the old ones go.

## First build

**The first version proves one thing.** An agent in a workload has an `llmProfile` and one `githubPersonalAccessToken`. It calls GitHub's API and gets an answer that needs the token. afakt doesn't give it to the guest. If GitHub repeats it in an answer, the guest does get it, because [redaction](../0019-workload-trust-boundary/steps.md#the-steps) comes in a later step and never covers a body. [RFC-0019](../0019-workload-trust-boundary/steps.md) has this step and the ones after it.

| Order | Content |
| --- | --- |
| 1 | `githubPersonalAccessToken` for [GitHub's API](rules.md#githubs-api), with the type `github-token` |
| 2 | Matching, as a package with tests for each row of the [table of unusual paths](requests.md#matching-a-path), and the kind `http` with its two types |
| 3 | Reading with Git, and the clone of a `git` volume with an error for a missing entry |
| 4 | The kind `githubAppInstallationToken`, with the type `github-app` |

[Signing and pushing](signing.md) come after these. How a commit leaves a workload is decided, in the [build workflow](../../engineering/architecture/workloads/snapshots.md#the-build-workflow), and building them waits for snapshots.

## Alternatives

| Who adds the credential | Token on the host | Price |
| --- | --- | --- |
| **The proxy** (chosen) | Yes, in its memory | A guest that compromises the proxy gets it |
| The server, which calls the site | No | All matching traffic crosses the server. That's more code against a compromise, and the operator accepts that risk instead |
| The supervisor, with the value from the server | Yes, in its memory | It has to read requests that a guest wrote |

**Other choices:**

- **Envoy as the proxy.** It added credentials over HTTP/1 and HTTP/2 in a trial. The same trial found [gaps in its rules](trials.md#earlier-trials), and it's another program to build for three systems. afakt's proxy is in Go, and much of it runs today.
- **A placeholder that picks the credential.** The proxy would have to search each request for it. As [a check after the match](rules.md#placeholders), it's a part of the design.
