---
type: RFC Page
title: Security of brokered credentials
description: Attempts by a hostile guest with the answer to each, what a read-only or wider credential allows, and the connections to the server.
x-afakt-id: 01mb1eqqhtfwg81r8man0wetnk
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, workloads, secrets]
sidebar: {label: Security, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

The guest is hostile, with root in the virtual machine. Whatever it says can take a right away, and never add one. It can use each entry of its own instance, so **the entries are what a hostile workload can do.** It gets a value only if it [compromises the proxy](../0019-workload-trust-boundary/threat-model.md#accepted-risks), or if a site repeats the value where the proxy [doesn't redact it](requests.md#answers), such as in a body. In the [first version](../0019-workload-trust-boundary/steps.md#gaps), that's everywhere.

## Attempts by a hostile guest

| Attempt | Answer |
| --- | --- |
| Another path, such as the upload of a push, another repository, or the site's API | An `http` entry and the kinds for Git don't cover it, and the request goes without their credential. At `api.github.com`, `githubPersonalAccessToken` doesn't have a list of paths. With its [six methods](rules.md#githubs-api), it adds the token for other repositories too |
| Dot segments, encoded slashes, or other capitals, against an entry with paths | [Unusual paths don't match](requests.md#matching-a-path), and afakt never cleans a path. Capitals count, except in Git's addresses on GitHub. The prefix `/` and GitHub's API cover every path anyway |
| Another repository that a wildcard doesn't mean, such as `acme/../other/x` | An owner and a repository are one whole segment each, and the path is unusual |
| Another action through the query or a header | An `http` entry doesn't look at the query. The kinds that read with Git and `gitPush` [compare it](requests.md#gits-two-addresses) for the first request. afakt removes the headers that override a method or path |
| Another site behind the same address | The name in `CONNECT` decides. The handshake and `Host` have to agree with it. The proxy connects to the entry's host name and writes `Host` itself |
| `Host` and `:authority` that differ in one HTTP/2 request | The proxy speaks HTTP/1.1 only, and writes `Host` itself |
| A wrong name in the handshake of a connection that afakt doesn't decrypt | Such a connection goes without a credential |
| A second request smuggled into one connection | A connection has one request at a time. The proxy writes its own chunks, and accepts one message |
| Different readings of length, chunks, spaces, or repeated headers | The HTTP parser refuses folded lines, bare line ends, spaces before a colon, two lengths, and a length with chunks. afakt removes every repeat of a header with a credential |
| A redirect to a server of its choice | afakt never follows it, and a credential goes only to the entry's host name |
| A name that points to a private address | The proxy checks every address against the [built-in deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list), with the networks of its host, before it connects |
| An old address after a lookup expired or failed, or on an open connection | The proxy uses an expired answer for up to 5 minutes if the server is away, also for a connection with a credential. It checks the site's certificate for the entry's host name before it sends the credential, so an old address can't get it. The check against private addresses applies to each connection. After 5 minutes, an open connection takes no further request (proposed). One that still runs, such as a large clone, can finish |
| A request that keeps running after somebody takes the right away | The proxy ends it |
| Requests faster than the proxy can serve them | [Limits for each workload](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) |
| `TRACE`, to get its headers back | An entry can't allow it |
| A redirect or an error whose headers repeat the credential | The proxy [redacts it](requests.md#answers), from a [later step](../0019-workload-trust-boundary/steps.md#the-steps) on |
| Reading the placeholder from a variable, and sending it | It works, and gives nothing that the entry doesn't allow. A placeholder [isn't a secret](rules.md#placeholders) |
| Another commit, branch, or tag in a push, or a second change beside the right one | The proxy reads the list of changes before it sends them on, and [accepts only the entry's one](signing.md#the-start-of-a-push) |
| A login or another kind of signature with the signing key | The server signs only data with the namespace `git` |
| A signature for a commit that the agent didn't show anybody | Possible, and [the audit ledger has it](signing.md#meaning-of-a-signature) |
| A request for the values themselves | The proxy never sends one on. Only the supervisor can ask, and only for its own instance |
| Plain HTTP to a destination with a credential | The request goes without a credential |

## Limits of the protection

- **With a read-only credential,** an agent can read that one repository with all branches and its history, and send it anywhere that the network allows. The operator accepts this.
- **With a `githubPersonalAccessToken`,** it can do whatever the token may do in GitHub's API.
- **With an `http` entry,** it can do whatever the site does with those paths and methods. A path doesn't limit a GraphQL query or a request's body. A prefix covers everything below it. On `github.com`, that includes uploads to Git Large File Storage (LFS), which leave the branches alone.
- **An answer can have a short-lived credential of its own.** GitHub's API [redirects to one](https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-tar) for the archive of a private repository, and an LFS answer can have one in its body. The workload gets these. They cover what the entry already allows.
- **The right to use a secret goes with the workload.** Every program in it can use the entry, for as long as the instance runs.
- **It can use up the site's limit on requests for the token.**

## A token with more rights

Suppose that an entry of the kind `githubAppInstallationToken` or an `http` entry reads one repository with Git, and its token could write to every repository of the owner. The entry's two requests still limit it:

| Request | Token added |
| --- | --- |
| `GET /acme/widgets.git/info/refs?service=git-upload-pack` | Yes |
| `GET /acme/widgets.git/info/refs?service=git-receive-pack` | No with `githubAppInstallationToken`. Yes with `http`, because that kind [doesn't look at the query](requests.md#gits-two-addresses). It's the start of a push, and the answer only lists references |
| `POST /acme/widgets.git/git-upload-pack` | Yes |
| `POST /acme/widgets.git/git-receive-pack` | No. The entry doesn't have it, and afakt refuses that ending |
| `POST /acme/widgets.git/git-receive-pac%6b` | No. Unusual, and the same ending once decoded |
| `GET /acme/other.git/info/refs?service=git-upload-pack` | No. Another path |
| `GET /acme/widgets.git/../other.git/info/refs?service=git-upload-pack` | No. Unusual |
| `GET /acme/widgets/info/refs?service=git-upload-pack` | Yes with `githubAppInstallationToken`, for which it's the same repository. With `http`, only if a path covers it |
| `GET /ACME/widgets.git/info/refs?service=git-upload-pack` | Yes with `githubAppInstallationToken`, because GitHub ignores the case. No with `http`, which [compares it](requests.md#matching-a-path) |
| `POST /acme/widgets.git/info/lfs/objects/batch` | No. Another path |
| `DELETE https://api.github.com/repos/acme/widgets` | No, unless the entry is a `githubPersonalAccessToken`, which covers the whole API |

**`githubPersonalAccessToken` doesn't have this limit for the API.** There, a workload can do whatever the token may do, also delete a repository if the token has that right.

The table holds as long as the site chooses what to do by the path. An `http` entry with a prefix is wider, though afakt refuses a push there too. A token that can only read one repository is still the better choice, and a GitHub App gives one for each instance.

## Connections to the server

**The server gives a value only to the supervisor of the instance that has the entry.** The proxy passes on model requests and signatures, and nothing that asks for a value.

- **In the first version,** both run on one host, and the supervisor uses the server's socket. Only programs of the server's user can open it. The request has an instance's ID and the worker's claim on it, and the answer comes from the server's own record. Another program of that user could get the same values if it knows a running claim. afakt [treats all programs of one user as one party](../../engineering/security/assumptions/trusted-computers.md).
- **Later,** the supervisor shows a [token for the workload API](../0023-spiffe-identities/tokens-and-routes.md#workload-api), which says which instance asks. The proxy never has that token. [Each process has a connection of its own](../0019-workload-trust-boundary/processes.md#connections-to-the-server). Workers on other hosts wait for that.
