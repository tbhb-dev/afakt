---
type: RFC Page
title: Tricks against a working proxy
description: Fifteen ways in which a hostile guest can mislead a proxy that works as built. Each has one control in one place, and a test that proves it.
x-afakt-id: 01mb38ej1ze36aawvbafta17gp
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Tricks, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tricks against a working proxy

A guest doesn't need to take the proxy over. It's enough if the proxy misunderstands something. Similar products have published such mistakes. One was [a host in the request](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/docs/changelog/2026-09-11.mdx) that differed from the checked one, and another was [a host that nobody compared](https://www.endorlabs.com/learn/cve-2026-136998-docker-sandboxes). This matters more now, because the proxy has the values. Each trick here gets one control, in one place.

## One place for each job

**Nothing else may do the job of one of these.** With a second place that connects or compares, somebody forgets a check there.

| Place | Job | Package on `main` |
| --- | --- | --- |
| **Dialer** | Opens each connection to the outside. It accepts only addresses that it has checked | `internal/adapter/outbound/egress`, with the rules in `internal/domain/network` |
| **Head reader** | The only reader of a request's or an answer's head | `internal/support/httphead` |
| **Matcher** | Compares a request with the entries, without I/O | None yet. It comes with the kind `http` of [RFC-0009](../0009-credential-brokering/proxy.md#first-build) |
| **Broker** | Ends the encrypted session of a brokered host, and builds each request anew | `internal/adapter/inbound/llmproxy`, with a table of hosts |
| **Site client** | Sends a request to a brokered host with the credential, and reads the answer's head | `internal/adapter/outbound/llmupstream` has most of it, for the server |

**The compiler helps with that.** To connect, the dialer needs a value that only its own check can make. A caller with a plain address doesn't compile. OpenShell checks well too, but [each caller has to remember it](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/proxy.rs#L5080).

## The tricks

Each test runs a hostile program as root in a real guest, on each system. A stand-in outside, such as a site or a name server, decides whether the trick worked. An error in the guest isn't proof.

| | Trick | Control | Place | Test, and what it has to show |
| --- | --- | --- | --- | --- |
| 1 | A name that resolves to a private or local address, or to a metadata service | The [built-in deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list), for every address in the answer. One bad address refuses the name | Dialer | A name server returns each range of the list, first alone, then beside a public address. Listeners on such addresses don't see a connection |
| 2 | The same address in another spelling, such as IPv4 inside IPv6 or `127.1` | One form before the check. A name that isn't an address in the usual form goes to the lookup, and never to the system's own parser | Dialer | The guest tries every form from the deny list's tables. The listeners don't see a connection |
| 3 | An answer that changes between the check and the connection | The dialer connects to the address that it checked, and never looks the name up again. The socket's own address gets the same check right before `connect` | Dialer | A name server returns a public address first and a private one after, each with a time to live of zero. In 1,000 tries, the private listener doesn't see a connection |
| 4 | A redirect to a private address, or to the attacker's server | The site client never follows one. The program's next request starts from the beginning | Site client | A site redirects to a second host. That host doesn't get a credential, and a private one doesn't see a connection |
| 5 | A name in the handshake or in `Host` that differs from the one that the program connected to | On a brokered host, they have to agree. Otherwise, the handshake fails or the request gets `400` | Broker | Each pair of different names, also with another port, a final dot, and capitals. The request never gets to the site |
| 6 | A false site in place of the entry's host, after somebody changed the name's answer | The site client checks the certificate for the entry's host before it writes a byte | Site client | A stand-in with a valid certificate for another name gets a handshake, and no request |
| 7 | A connection over HTTP/2 that a program uses for a second host, or `:authority` and `Host` that differ | A brokered host offers HTTP/1.1 only, to both sides. Every request on a connection goes through the match. A connection to the site belongs to one entry | Broker | The guest starts HTTP/2 without asking. It also sends a second request for another host on the same connection. Neither gets to a site |
| 8 | A second request hidden in the first, through its length, chunks, or line ends | The head reader refuses every head that two readers could understand differently. The broker writes a new head and its own chunks, and copies none | Head reader | Each known form, such as two lengths, a length with chunks, and a line feed alone. The site counts the same requests as the proxy's log |
| 9 | A path that the site reads differently, such as one with `..` or an encoded slash | [Unusual paths never match](../0009-credential-brokering/requests.md#matching-a-path), and the proxy sends each path as it got it | Matcher | Each row of RFC-0009's table, against an entry for part of the host. The site gets each one without a credential |
| 10 | A header that changes the method or path at the site, or a method that nobody thought of | The broker removes the headers that RFC-0009 lists from a matching request. Only the [six methods](../0009-credential-brokering/rules.md#http) of an entry can match | Broker | A request that matches has each header of the list, and the site doesn't see one of them. A made-up method gets there without a credential |
| 11 | A WebSocket or another upgrade, in which later bytes aren't requests | A brokered host answers `426`, and closes. A site's `101` counts as an error | Broker | An upgrade that matches, and one that doesn't. The site doesn't get a byte of either |
| 12 | An answer that contains the credential, as a site [did with OpenShell](https://github.com/ai-openshell/openshell/issues/6653) | `TRACE` never matches. A head that repeats the value gets [`502`](../../../../../requirements/server/brokered-answer-repeats-secret.yaml), and `Set-Cookie` and trailers don't go on. An entry mustn't cover an address that returns the request's headers in its body | Site client | A site repeats the value in the first line, in a header, in a trailer, and encoded as `Basic`. The guest doesn't find a part of it |
| 13 | A request that goes to afakt's own server instead of a site, for example to its route for credentials | The proxy writes each request to the server itself. The guest's text is only ever its body. Names under `afakt.internal` come from a fixed table | Broker | The guest tries each route of the link: in a path or in `Host`, and also in the body of a model request. The server's log doesn't have one of them |
| 14 | An open connection that goes on after somebody takes the entry away, or that keeps an old value | Each connection to a site belongs to one entry and one version of its value. When one ends, [so do its connections](credentials.md#taking-a-credential-back) | Broker | Somebody removes the entry in the middle of a clone, and of a connection that waits. The site sees both end within 1 second |
| 15 | A crafted answer from a name server or a site | Go code with size limits, which reads only what it needs, in the sandbox | Dialer, for names. Head reader, for sites | Fuzz tests for both readers. A name server sends too much data, a loop of names, and a broken message. The guest gets `SERVFAIL` each time |

- **[Floods](floods.md) have a page of their own.** They need limits, and not a control for each.
- **Names in connections that nobody decrypts stay unproven.** The guest can connect to one name and request another on the same server. Such a connection never gets a credential. The rules say where a connection goes, and not what it asks for there.
- **The proxy doesn't search an answer's body for the value.** Other products do, and [replace it there](https://github.com/github/gh-aw-firewall/blob/f7d3fad117505ca7b17ddc8c87bf71c6b383d92a/containers/api-proxy/credential-protection.js). A site that compresses, encrypts, or cuts it gets past such a search. The site has the credential already, and the person chose its paths. That leaves one risk. An address that returns the request's headers in its body gives the guest the value. The manual has to warn about such an address.
- **`main` has a part of this,** for connections without a credential, though its tests don't use a real guest. Rows 1 to 3 have `TestDialRefused`, `TestInnerAddresses`, `TestDialResolvesOnce`, and `TestControl`. For row 8, `TestRefuses` covers the head reader.
- **A test counts only if the trick works without its control.** Otherwise a mistake in the test looks like protection.
