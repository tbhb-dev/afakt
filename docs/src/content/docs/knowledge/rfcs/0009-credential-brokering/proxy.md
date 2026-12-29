---
type: RFC Page
title: The proxy and the server
description: Who adds a credential, which code the proxy shares with the LLM gateway, what gets built first, and the alternatives with their prices.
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

# The proxy and the server

## Who adds the credential

**The proxy sorts, and the server adds.** The proxy, on the host of the workload, ends the session and compares each request with the instance's entries. Its copy of the entries doesn't have secret values.

- **Without a match,** the proxy connects to the site through the supervisor, and the server doesn't see this traffic. The supervisor checks the address as for any connection.
- **With a match,** the proxy sends the request to the server over the supervisor connection, as it does a [model request](../../engineering/architecture/workloads/network-credentials.md#a-model-request).

**The server doesn't trust the proxy's choice.** The [link to the server](security.md#the-link-to-the-server) tells it the instance, and it matches the request against that instance's entries in its own record. Next come the checks of the right and the secret, and the audit record of the grant. Only then does the server add the credential, resolve the host, check its addresses, and call it. A proxy under a guest's control can ask only for what the entries allow.

The price is that each private clone and package passes through the server, which also needs to run. The proxy is the same code on each system.

## One proxy with the LLM gateway

**All brokered traffic uses one listener with one certificate authority, and one link to the server.** The LLM gateway remains a handler of its own in the server, because it does [more than add a credential](rules.md#model-accounts-and-llmprofile).

| Today | Then |
| --- | --- |
| `internal/adapter/inbound/llmproxy`: the certificate authority, `Dial` with its limits, the encryption, and the loop that reads and answers requests | One brokering proxy with a table of hosts, each with its handler. `llm.afakt.internal` is one of them. For the hosts of entries, it accepts version 1.2 of the protocol too |
| `internal/adapter/outbound/llmlink`: HTTP/2 to the server, with its checks of the socket and of stalls | The shared client of the link, with a second route |
| `internal/adapter/inbound/supervisorlink` | One more route, `POST /v1/brokered/requests`, with the same stream limits |
| `internal/support/httphead`, and the reading of a body in `internal/app/llmgateway` | One shared reader of requests |
| The rest of `internal/app/llmgateway` | Unchanged. A new package beside it matches entries and adds credentials |
| `internal/adapter/outbound/llmupstream` | The shared client to sites. It takes a port, and keeps connections apart by instance, entry, and secret version |
| `ModelDialer` in `internal/app/supervisor` | A dialer that sends the hosts of entries to the proxy and everything else to the public dialer |
| Matching a path | A package without I/O, which the proxy and the server both use |

New names for the packages follow their new jobs, and the old ones go.

## First build

Start with what runs today, a local workload with the server on the same computer, and build it in this order.

| Step | Content |
| --- | --- |
| 1 | Matching, as a package with tests for each row of the [table of unusual paths](requests.md#matching-a-path) |
| 2 | In the server, a record of each instance's entries with a key for its boot, the brokered route, and the types `http-basic`, `http-token`, and `github-token`. Today the gateway doesn't record a launch, so the record is new work |
| 3 | In the proxy, a table of hosts in place of the fixed model host, and a certificate authority with the names of the entries |
| 4 | The field in the spec with its checks, and the kinds `http` and `githubPersonalAccessToken` |
| 5 | The clone of a `git` volume, once volumes exist, with an error for a missing entry |
| 6 | The kind `githubAppInstallationToken`, with the type `github-app` |

Workers on other hosts follow with their certificates, and only after the [measurement](trials.md). [Signing and pushing](signing.md) come after RFC-0008 has settled how a commit leaves a workload.

## Alternatives

| Who adds the credential | Token on the workload's host | Price |
| --- | --- | --- |
| **The server, which calls the site** (chosen) | No | All matching traffic crosses the server |
| The supervisor, with the value from the server | Yes, in its memory | A broken supervisor or host gets the token, and taking it back has to reach each host |
| The supervisor, on a request that the proxy writes in a small fixed form | Yes, in its memory | The supervisor has to check a request that a guest influenced, which is more code that has to be right |
| The proxy itself | Yes, in the process that reads the guest's data | The worst of these |
| The supervisor, with a token from a GitHub App for one repository, for an hour | Yes, a narrow one | Only for GitHub |

**The measurement decides.** Clone a repository with at least 1 GiB of history, both directly and through the server, once and eight at a time, with the server on another host. Record the time, and the server's memory and CPU. If the brokered clone takes more than 1.5 times as long (proposed), give the supervisor the App token.

**Other choices:**

- **Envoy as the proxy.** It added credentials over HTTP/1 and HTTP/2 in a trial. The same trial found [gaps in its rules](trials.md#earlier-trials), and it's another program to build for three systems. afakt's proxy is in Go, and much of it runs today.
- **A placeholder that the server replaces.** It's one more thing to keep track of, and a program that doesn't send it wouldn't get the credential.
- **A separate service for brokering.** Possible later, behind the same link.
