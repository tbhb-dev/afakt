---
type: RFC Page
title: Requests with brokered credentials
description: How a path matches, which connections afakt decrypts, what gets the credential, what happens to answers and to a running instance, and what gets recorded.
x-afakt-id: 01mb1eqprzfkhaa3ygg7tfwwdq
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets, security]
sidebar: {label: Requests, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Requests

## Matching a path

These rules are for the kind `http`. For Git's addresses, the kinds for Git and GitHub compare the whole address, also the query of the first request, and treat an unusual path the same way. For `api.github.com`, a `githubPersonalAccessToken` doesn't have a list of paths, so a request with an unusual path gets the token too. `gitSigning` doesn't add a header, and [signatures take another way](signing.md#gitsigning).

**afakt compares the path as it sends it on.** It never decodes or cleans it, because the site might read the cleaned path differently.

- **The path ends before the first `?`.** The query takes no part in the match and goes on unchanged.
- **Uppercase and lowercase differ.** Only the two hex digits of an escape count in either case, so `%2f` and `%2F` are the same.
- **`Exact` covers that path alone.** [`Prefix`](rules.md#http) also covers everything below it, by whole segments.
- **The method has to be in the same entry of `paths`.**

**A path with anything unusual doesn't match,** so it goes without a credential. That covers each of these:

| Unusual | Such as |
| --- | --- |
| A segment `.` or `..`, also written with `%2e` | `/acme/widgets.git/../other.git/info/refs` |
| An empty segment, except after a slash at the end | `//acme/widgets.git/info/refs` |
| A backslash or a semicolon | `/acme/..;/other` |
| An encoded letter, digit, hyphen, underscore, or tilde, none of which ever needs encoding | `git-receive-pac%6b` |
| An encoded slash, backslash, semicolon, dot, percent sign, or control byte, unless it's a `%2f` that the entry's path has at the same place. That one separates segments, as a slash does | `%2f`, `%5c`, `%3b`, `%252e`, `/@acme%2f../other` |
| Escapes that don't decode to valid UTF-8 | `%c0%af` |

**The prefix `/` is the exception.** It covers the whole site, so a path can't lead outside it, and every path matches.

A request with a space, a control character, a broken escape, or a whole URL in place of a path doesn't get as far as matching. The proxy refuses it.

### Git's two addresses

A clone and a fetch over HTTPS use `GET /OWNER/REPO.git/info/refs` and `POST /OWNER/REPO.git/git-upload-pack`. A trial of both with Git 2.53.0 and GitHub used only these. The query of the first one is `service=git-upload-pack`. With `service=git-receive-pack` in its place, the same address is the start of a push. The kinds that read need the first query, and [`gitPush`](signing.md#gitpush) needs the second. An `http` entry doesn't look at the query, so it can cover the start of a push, whose answer only lists the references.

- **A renamed repository.** GitHub [says](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository) that the old address keeps working after a rename, and the entry has only the old paths. If GitHub answers with a redirect, Git asks at the new path without a credential, and a private repository fails. Somebody then changes the address in the spec, which needs a new instance.
- **A name without `.git`.** In a trial, GitHub answered `/OWNER/REPO/info/refs` too, and also other capital letters. The kinds for Git cover both names. An `http` entry covers what its paths say.
- **The upload of a push** gets a credential only from a `gitPush` entry, even if another one covers it. For this one test, afakt decodes every escape and resolves `.`, `..`, and repeated slashes, without regard to the case of letters. A path that has a segment `git-receive-pack` before or after that goes without the credential of any other kind. Without this check, a prefix would cover a push too.

## A request that doesn't match

**While egress is open, it goes on as usual, without the credential.** The proxy sends it to the site itself, with the headers as the program wrote them. Public repositories work, and a program can use a sign-in of its own. A push to a private repository doesn't get a token from afakt. An older design, with a proxy for the forge, answered `403` for everything else there. For a workload with a list of allowed destinations, [RFC-0019 proposes to refuse such a request](../0019-workload-trust-boundary/credentials.md#a-request-that-matches-no-entry).

## A request that matches

**It gets the credential, whatever the program sent in that header,** unless the entry has a [placeholder](rules.md#placeholders) or [has no value](#changes-to-a-running-instance). afakt adds it only in a header, and only on an encrypted connection. The proxy removes these headers first, and then writes the credential and `Host` itself:

- `Authorization` and `Proxy-Authorization`, and the header that the entry names,
- `Cookie`, so that the request can't act in a session of somebody else,
- `X-HTTP-Method-Override`, `X-HTTP-Method`, `X-Method-Override`, `X-Original-URL`, and `X-Rewrite-URL`, because some sites take another method or path from them.

**With a placeholder, the proxy first looks at what the program sent,** and only in the place where the credential goes. This check comes [right after the first version](../0019-workload-trust-boundary/steps.md#the-steps):

| The entry has | The program sent | Result |
| --- | --- | --- |
| No `placeholder` | Anything, or nothing | The credential |
| `required: true`, the default | The placeholder, character for character | The credential |
| | Anything else, or nothing | `403` with the reason `PlaceholderMissing`, and the site hears nothing |
| `required: false` | Anything, or nothing | The credential |

For `Bearer`, it compares the text after the scheme, and for GitHub's API it also takes the scheme `token`, which `gh` sends. For `Basic`, it compares the decoded password. Without a scheme, it compares the whole header.

**Git's own requests for reading get the credential without this check,** whatever the entry's kind, also in an `http` entry. Git sends a password only after a `401`, so with `required: true`, a `403` would end each clone, also that of a `git` volume. The proxy decides this for each request. These two addresses are exempt, and every other request gets the check:

- `info/refs` with the query `service=git-upload-pack`,
- `git-upload-pack`.

Another program that sends a password only after a `401` needs `required: false`.

## Decrypted connections

**The proxy ends the encrypted session for each host name and port with an entry, and for no other.** The choice comes from the name in `CONNECT`, which the guest agent takes from the [virtual IP address](../../engineering/architecture/workloads/network-egress.md#name-lookups) of the lookup. A connection to a bare address goes through unread, without a credential.

- **The names have to agree.** The name in the handshake of Transport Layer Security (TLS) and the one in `Host` have to be the name that the guest looked up. Otherwise the handshake fails, or the request gets `400`. It never goes on with a different name.
- **The proxy checks the site's real certificate,** as usual.
- **The certificate authority lists the host names of the entries** in its [name constraint](../../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy), beside the internal names. A constraint also permits the subdomains of a name. The supervisor makes the authority, and the proxy signs only the listed names with its key, and the constraint limits what a stolen key could do to those names and the names below them.

**Every program in the workload meets the same proxy** at such a destination, also for public requests:

| What a program does | Result |
| --- | --- |
| Uses the system's list of authorities, or a variable that the [guest agent sets](../../engineering/architecture/workloads/container-images.md#certificates) | Works. A [trial](trials.md) has to show which programs that covers |
| Has a list of its own, such as Java, Chromium, or Bazel | Needs the certificate in that list, or fails |
| Pins the site's certificate | Fails |
| Signs in with a client certificate | Fails, because the proxy doesn't have the key |
| Speaks HTTP/2 | The proxy offers only HTTP/1.1, and most clients fall back. One that needs HTTP/2, such as gRPC, fails |
| Opens a WebSocket or another upgrade | Gets `426` in the first version. Later, an upgrade that doesn't match an entry passes |
| Uses HTTP/3 | UDP to such a destination fails, so it goes back to TCP. afakt removes `Alt-Svc` from answers |
| Uses plain HTTP, such as on port 80 | Goes through unread, without a credential |

One workload can't yet have both an entry for a site and a program that fails there. The person then leaves one of the two out.

## Answers

- **A redirect goes back to the program.** The proxy never follows one. It matches the program's next request on its own, and a redirect to another host name doesn't get the credential.
- **The answer streams** to the program as it arrives, byte for byte, apart from the changes in this list.
- **afakt removes `Set-Cookie`** from the answer to a matching request. A session cookie would be a second credential, and the guest would have it.
- **The proxy redacts the credential in the headers of an answer,** also in `1xx` answers and in trailers. This comes in a [later step](../0019-workload-trust-boundary/steps.md#the-steps), and the first version redacts nothing. An ordinary redirect can repeat the request's token, and the program still needs that answer. The proxy puts `[REDACTED]` in place of the value, and of the header value made from it. It looks for the raw, the percent-encoded, the form-encoded, and the Base64 form of both. The search is only for what the proxy put into this one request. That way, a guest can't find out whether a text is some other secret. A form that isn't in this list gets past it.
- **It doesn't search bodies.** Compression hides a value from a search, and the site has the credential already. An entry mustn't cover an address that returns the request's headers in its body.
- **A `401` goes to the program,** and afakt records `SecretRefused` on the secret until a request with it succeeds. For an `http-basic` or `http-token`, afakt has no other way to check the value.

## Changes to a running instance

A new entry, or a wider one, needs a new instance, and that covers another host name, another path or method, and also a change of which secret the entry uses, because each of these gives the running programs a right that they didn't have at boot. The boot fixes the certificate authority's names, and an instance keeps its list. Taking a right away acts at once, as [every right that goes away](../../engineering/architecture/workloads/instances.md#effect-of-a-change) does.

| Change | Result in the running instance |
| --- | --- |
| The workload suspends, and resumes from memory | It keeps its entries. The server checks each right again, and requests new tokens from a GitHub App |
| A new or wider entry | None yet. The workload shows that it needs a restart |
| Somebody removes an entry or a path | The server tells the proxy, which ends the requests that run with it. Later ones match no entry, and [go on](#a-request-that-doesnt-match) without the credential |
| Somebody takes the right to use the secret away, or deletes the secret | The same |
| Somebody rotates the secret | The next request uses the new value. Requests that run finish with the old one |
| The secret needs rotation | A matching request gets `403` with `SecretNeedsRotation` |
| The secret store, the database, or the audit log doesn't answer | The server doesn't give out a value. Until the proxy has one, a matching request gets `503` with the reason |
| The server or its connection is down | Matching requests go on [for a limited time](../0019-workload-trust-boundary/credentials.md#while-the-server-is-away). After that they get `503`. Other requests go on while egress is open. Once the workload has network rules, they end after the same time |
| The instance ends | Its requests end within one second |

**A removed entry differs from one without a value.** What somebody took away gets neither a credential nor a refusal. An entry that's still there without a value refuses its matching requests, so they never go out without a credential.

**The first version changes nothing in a running instance.** It keeps its values until it ends, and [renewal and withdrawal](../0019-workload-trust-boundary/steps.md#the-steps) come later.

When somebody deletes a [secret that a model profile uses](../../engineering/architecture/secrets/rotation.md#deletion), the requests that the server already sent can finish. The proxy ends brokered ones instead, because a clone can run for a long time after somebody takes the right away.

## Network rules

**An entry is enough.** It doesn't open anything that open egress keeps closed, and using it can't depend on a network rule, because the policy language doesn't exist yet. Once it does:

- A `forbid` on `connect` for the host name refuses the connection, as for any other.
- With a `forbid` on `inspect` for it, the connection goes through unread. With one on `inject`, the request goes without the credential.
- A policy never has to `permit` `inspect` or `inject` for an entry. The default rules do that.

## Records

**The audit ledger records each grant, and not each request.** A grant says that one instance may use one version of one secret for one entry. The server writes it before the value goes to the supervisor, and keeps the value if it can't. Each time that the server gives a value out again, there's a new grant. Each token that the server requests with a `github-app` counts as a refresh. For signatures, it's different: [each one gets a record](signing.md#meaning-of-a-signature). The record has the instance, entry, host name, secret, and version. The first version doesn't write grants yet. They come with [renewal and withdrawal](../0019-workload-trust-boundary/steps.md#the-steps).

**The proxy's ordinary log has one line for each matching request** with these fields: time, instance, entry, grant ID, method, host name, path, status or reason, bytes in each direction, and duration. It leaves out the query, the headers, and the body, and a request that doesn't match appears only in the line for its connection. The proxy reports that connection, and [the supervisor writes the line](../0019-workload-trust-boundary/processes.md#records-and-logs) without reading or passing on its bytes.
