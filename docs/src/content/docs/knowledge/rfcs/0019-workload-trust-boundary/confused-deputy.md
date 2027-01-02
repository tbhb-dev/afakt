---
type: RFC Page
title: Confused deputy attacks on the proxy
description: Fifteen ways in which a hostile guest can mislead a proxy that works as built. Each has one control in one place, and a test that proves it.
x-afakt-id: 01mb38ej1ze36aawvbafta17gp
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Confused deputy, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Confused deputy attacks on the proxy

A guest doesn't need to compromise the proxy. It's enough if the proxy misunderstands something and uses its own rights for the guest, as a **confused deputy**. Similar products have published such mistakes. One was [a host name in the request](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/docs/changelog/2026-09-11.mdx) that differed from the checked one, and another was [a host name that nobody compared](https://www.endorlabs.com/learn/cve-2026-136998-docker-sandboxes). This matters more now, because the proxy has the values. Each attack here gets one control, in one place.

## One place for each job

![The guest session gets requests over HTTP/2 from the guest. DNS queries go to the name lookup, and unread bytes go to the dialer. The HTTPS handler gets the encrypted requests. The name lookup sends its query to the server and stores checked addresses for the dialer. The HTTPS handler sends model requests to the server. For any other request, it asks the request matcher for an entry, and gives a new request to the upstream client. That client takes one value from the credentials in memory, which came from the supervisor. It sends the request through the dialer to the Internet, and gives the answer back, with redacted headers.](./proxy.d2)

**Nothing else may do the job of one of these.** With a second place that connects or compares, somebody forgets a check there.

| Place | Job | Package on `main` |
| --- | --- | --- |
| **Dialer** | Opens each connection to the outside. It accepts only addresses that it has checked | `internal/adapter/outbound/egress`, with the rules in `internal/domain/network` |
| **HTTP parser** of the HTTPS handler and the upstream client | The only code that parses the head of a request or an answer | `internal/support/httphead` |
| **Request matcher** | Compares a request with the entries, without I/O | None yet. It comes with the kind `http` of [RFC-0009](../0009-credential-brokering/proxy.md#first-build) |
| **HTTPS handler** | Ends the encrypted session for a destination with a credential, and builds each request anew | `internal/adapter/inbound/llmproxy`, with a table of host names |
| **Upstream client** | Sends a request to a site with the credential, and redacts the answer's headers | `internal/adapter/outbound/llmupstream` has most of it, for the server |

**The compiler helps with that.** To connect, the dialer needs a value that only its own check can make. A caller with a plain address doesn't compile. OpenShell checks well too, but [each caller has to remember it](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/proxy.rs#L5080).

## The attacks

Each test runs a hostile program as root in a real guest, on each system. A stand-in outside, such as a site or a name server, decides whether the attack worked. An error in the guest isn't proof.

| | Attack | Control | Place | Test, and what it has to show |
| --- | --- | --- | --- | --- |
| 1 | A name that resolves to a private or local address, or to a metadata service | The [built-in deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list), for every address in the answer. One bad address refuses the name | Dialer | A name server returns each range of the list, first alone, then beside a public address. Listeners on such addresses don't see a connection |
| 2 | The same address in another spelling, such as IPv4 inside IPv6 or `127.1` | One form before the check. A name that isn't an address in the usual form goes to the lookup, and never to the system's own parser | Dialer | The guest tries every form from the deny list's tables. The listeners don't see a connection |
| 3 | An answer that changes between the check and the connection | The dialer connects to the address that it checked, and never looks the name up again. The socket's own address gets the same check right before `connect` | Dialer | A name server returns a public address first and a private one after, each with a time to live of zero. In 1,000 tries, the private listener doesn't see a connection |
| 4 | A redirect to a private address, or to the attacker's server | The upstream client never follows one. The program's next request starts from the beginning | Upstream client | A site redirects to a second site. That one doesn't get a credential, and a private one doesn't see a connection |
| 5 | A name in the handshake or in `Host` that differs from the one that the program connected to | At a destination with a credential, they have to agree. Otherwise, the handshake fails or the request gets `400` | HTTPS handler | Each pair of different names, also with another port, a final dot, and capitals. The request never gets to the site |
| 6 | A false site in place of the real one, after somebody changed the name's answer | The upstream client checks the certificate for the entry's host name before it writes a byte | Upstream client | A stand-in with a valid certificate for another name gets a handshake, and no request |
| 7 | A connection over HTTP/2 that a program uses for a second host name, or `:authority` and `Host` that differ | A destination with a credential gets HTTP/1.1 only, on both sides. Every request on a connection goes through the match. A connection to the site belongs to one entry | HTTPS handler | The guest starts HTTP/2 without asking. It also sends a second request for another host name on the same connection. Neither gets to a site |
| 8 | A second request hidden in the first, through its length, chunks, or line ends | The HTTP parser refuses every head that two parsers could understand differently. The HTTPS handler writes a new head and its own chunks, and copies none | HTTP parser | Each known form, such as two lengths, a length with chunks, and a line feed alone. The site counts the same requests as the proxy's log |
| 9 | A path that the site reads differently, such as one with `..` or an encoded slash | [Unusual paths never match](../0009-credential-brokering/requests.md#matching-a-path), and the proxy sends each path as it got it | Request matcher | Each row of RFC-0009's table, against an entry for part of the site. The site gets each one without a credential |
| 10 | A header that changes the method or path at the site, or a method that nobody thought of | The HTTPS handler removes the headers that RFC-0009 lists from a matching request. Only the [six methods](../0009-credential-brokering/rules.md#http) of an entry can match | HTTPS handler | A request that matches has each header of the list, and the site doesn't see one of them. A made-up method gets there without a credential |
| 11 | A WebSocket or another upgrade, in which later bytes aren't requests | The proxy answers `426` for a destination with a credential, and closes. A site's `101` counts as an error | HTTPS handler | An upgrade that matches, and one that doesn't. The site doesn't get a byte of either |
| 12 | An answer that contains the credential, as a site [did with OpenShell](https://github.com/ai-openshell/openshell/issues/6653) | `TRACE` never matches. The proxy [replaces the credential with `[REDACTED]`](../0009-credential-brokering/requests.md#answers) in headers, `1xx` answers, and trailers, and removes `Set-Cookie`. An entry mustn't cover an address that returns the request's headers in its body | Upstream client | A site repeats the value in a redirect, a header, a `103`, and a trailer, once in each form that RFC-0009 lists. The answer arrives with `[REDACTED]` in each place, and the guest doesn't find the value |
| 13 | A request that goes to afakt's own server instead of a site, for example to its route for credentials | The proxy writes each request to the server itself. The guest's text is only ever its body. Names under `afakt.internal` come from a fixed table | HTTPS handler | The guest tries each route of the proxy-server connection: in a path or in `Host`, and also in the body of a model request. The server's log doesn't have one of them |
| 14 | An open connection that goes on after somebody takes the entry away, or that keeps an old value | Each connection to a site belongs to one entry and one version of its value. When one ends, [so do its connections](credentials.md#taking-a-credential-back) | HTTPS handler | Somebody removes the entry in the middle of a clone, and of a connection that waits. The site sees both end within 1 second |
| 15 | A crafted answer from a name server or a site | Go code with size limits, which reads only what it needs, in the sandbox | Dialer, for names. HTTP parser, for sites | Fuzz tests for both readers. A name server sends too much data, a loop of names, and a broken message. The guest gets `SERVFAIL` each time |

- **[Denial of service](denial-of-service.md) has a page of its own.** It needs limits, and not a control for each.
- **Names in connections that nobody decrypts stay unproven.** The guest can connect to one name and request another on the same server. Such a connection never gets a credential. The rules say where a connection goes, and not what it asks for there.
- **The proxy doesn't search an answer's body for the value.** Other products do, and [replace it there](https://github.com/github/gh-aw-firewall/blob/f7d3fad117505ca7b17ddc8c87bf71c6b383d92a/containers/api-proxy/credential-protection.js). A site that compresses, encrypts, or cuts it gets past such a search. The site has the credential already, and the person chose its paths. That leaves one risk. An address that returns the request's headers in its body gives the guest the value. The manual has to warn about such an address.
- **`main` has a part of this,** for connections without a credential, though its tests don't use a real guest. Rows 1 to 3 have `TestDialRefused`, `TestInnerAddresses`, `TestDialResolvesOnce`, and `TestControl`. For row 8, `TestRefuses` covers the HTTP parser.
- **A test counts only if the attack works without its control.** Otherwise a mistake in the test looks like protection.
