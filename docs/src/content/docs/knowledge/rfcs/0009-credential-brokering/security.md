---
type: RFC Page
title: Security of brokered credentials
description: Attempts by a hostile guest with the answer to each, what a read-only or wider credential allows, the server's parser, and the link to the server.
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

The guest is hostile, with root in the virtual machine. Whatever it says can take a right away, and never add one. It can use each entry of its own instance, so **the entries are what a hostile workload can do.** It can't get a value.

## Attempts by a hostile guest

| Attempt | Answer |
| --- | --- |
| Another path, such as the upload of a push, another repository, or the site's API | The entry doesn't cover it. The request goes without a credential |
| Dot segments, encoded slashes, or other capitals | [Unusual paths and other cases don't match](requests.md#matching-a-path), and afakt never cleans a path |
| Another repository that a wildcard doesn't mean, such as `acme/../other/x` | An owner and a repository are one whole segment each, and the path is unusual |
| Another action through the query or a header | The query picks nothing. afakt removes the headers that override a method or path |
| Another host behind the same address | The name in `CONNECT` decides. The handshake and `Host` have to agree with it. The server connects to the entry's host and writes `Host` itself |
| `Host` and `:authority` that differ in one HTTP/2 request | The proxy speaks HTTP/1.1 only, and the server writes `Host` itself |
| A wrong name in the handshake of a connection that afakt doesn't decrypt | Such a connection goes without a credential |
| A second request smuggled into one connection | A connection has one request at a time. The proxy writes its own chunks, and the server accepts one message |
| Different readings of length, chunks, spaces, or repeated headers | The reader of heads refuses folded lines, bare line ends, spaces before a colon, two lengths, and a length with chunks. afakt removes every repeat of a header with a credential |
| A redirect to a server of its choice | afakt never follows it, and a credential goes only to the entry's host |
| A name that points to a private address | The server resolves it and checks every address against the [built-in deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list), with its own networks, before it connects |
| An old address after a lookup expired or failed, or on an open connection | The server resolves a name again for each new connection, and doesn't save answers. After 5 minutes, an open connection takes no further request (proposed). One that still runs, such as a large clone, can finish |
| A request that keeps running after somebody takes the right away | The server ends it |
| Requests faster than the server can serve them | Limits for each instance, and separate counts from model requests, so that brokering can't starve them |
| `TRACE`, to get its headers back | An entry can't allow it |
| Another commit, branch, or tag in a push, or a second change beside the right one | The server reads the list of changes before it connects, and [accepts only the entry's one](signing.md#the-start-of-a-push) |
| A login or another kind of signature with the signing key | The server signs only data with the namespace `git` |
| A signature for a commit that the agent didn't show anybody | Possible, and [the audit ledger has it](signing.md#meaning-of-a-signature) |
| A copied key, or an instance that ended | Each boot has its own key, and the server refuses the key of an ended one |
| Plain HTTP to a brokered host | The request goes without a credential |

## Limits of the protection

- **With a read-only credential,** an agent can read that one repository with all branches and its history, and send it anywhere that the network allows. The operator accepts this.
- **With an `http` entry,** it can do whatever the site does with those paths and methods. A path doesn't limit a GraphQL query or a request's body. A prefix covers everything below it. On `github.com`, that includes uploads to Git Large File Storage (LFS), which leave the branches alone.
- **An answer can have a short-lived credential of its own.** GitHub's API [redirects to one](https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-tar) for the archive of a private repository, and an LFS answer can have one in its body. The workload gets these. They cover what the entry already allows.
- **The right to use a secret goes with the workload.** Every program in it can use the entry, for as long as the instance runs.
- **It can use up the site's limit on requests for the token.**

## A token with more rights

Suppose that an entry of the kind `githubPersonalAccessToken` names one repository, and its token can write to every repository of the owner. The entry's two requests still limit it:

| Request | Token added |
| --- | --- |
| `GET /acme/widgets.git/info/refs?service=git-upload-pack` | Yes |
| `GET /acme/widgets.git/info/refs?service=git-receive-pack` | No. That's the start of a push |
| `POST /acme/widgets.git/git-upload-pack` | Yes |
| `POST /acme/widgets.git/git-receive-pack` | No. The entry doesn't have it, and afakt refuses that ending |
| `POST /acme/widgets.git/git-receive-pac%6b` | No. Unusual, and the same ending once decoded |
| `GET /acme/other.git/info/refs?service=git-upload-pack` | No. Another path |
| `GET /acme/widgets.git/../other.git/info/refs?service=git-upload-pack` | No. Unusual |
| `GET /acme/widgets/info/refs?service=git-upload-pack` | Yes. The same repository without `.git` |
| `GET /ACME/widgets.git/info/refs?service=git-upload-pack` | Yes on GitHub, where it's the same repository. No for another forge |
| `POST /acme/widgets.git/info/lfs/objects/batch` | No. Another path |
| `DELETE https://api.github.com/repos/acme/widgets` | No. That host doesn't have an entry |

This holds as long as the site chooses what to do by the path. An `http` entry with a prefix is wider, though afakt refuses a push there too. A token that can only read one repository is still the better choice, and a GitHub App gives one for each instance.

## The server's parser

This is new exposure. The server now reads requests that a guest wrote for any site. For the head, it reuses `internal/support/httphead`, which refuses each way of framing that another server could read differently. For the body, it reuses the gateway's code, which accepts one message and nothing after it. The server rebuilds the request from what it read, and doesn't copy the bytes.

| What | Limit (proposed, from the model requests) |
| --- | --- |
| Head | 64 KiB, within 10 seconds |
| Body | 32 MiB. 128 MiB at a time for each workload, and 512 MiB for the server |
| Requests at a time | 16 for each instance, counted apart from model requests |
| New requests | 32 per second for each instance, with bursts of 16 |
| Upload | 30 seconds without progress, or 5 minutes in total |
| Answer | A head within 4 minutes and 45 seconds, and gaps of up to 5 minutes. Its size has no limit |

A reader's request body is small. A push [has limits of its own](signing.md#the-start-of-a-push), and a publish with a large body is [later](changes.md#work-left-out).

## The link to the server

**The server accepts brokered requests only from a supervisor that proves which instance it serves.**

- **Today,** only programs of the server's user can open the server's socket, `link.sock`, and the server [believes the workload's ID in a header](../../engineering/architecture/workloads/network-credentials.md#in-the-first-iteration). Any such program could claim to be any running workload and use its entries. It would never get a token, but it could read the private repository.
- **Each boot gets a key.** The server makes it when it records the instance's entries. The supervisor receives it on its standard input and holds it only in memory. It sends the key with each request. The server stores a hash, and finds the instance and its entries by it. Headers don't identify anything.
- **The key doesn't make programs of one user into separate parties.** While the server's API has no sign-in, such a program can create a workload of its own. On Linux, it could also read the supervisor's memory. The key stops a program from borrowing a running workload's entries without a record, and it stops an old instance. afakt [treats all programs of one user as one party](../../engineering/security/assumptions/trusted-computers.md).
- **With workers on other hosts,** the supervisor connection has a [certificate for the workload](../../engineering/architecture/workloads/identity.md#certificate-of-a-supervisor), and the server takes the workload from it. Another program of the worker's user could ask only for what the entries of workloads on that host allow. It could read a key from a supervisor's memory, but it can't pose as a workload of another host.
- **A proxy under a guest's control** opens the streams, so it can send whatever the entries allow. Where the proxy also writes the key, having it gives nothing more than that.
