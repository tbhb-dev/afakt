---
type: RFC Page
title: The entry of credentials
description: The kinds of a brokered credential, their fields, the two for GitHub, the secret types, examples, git volumes, and how other products write such rules.
x-afakt-id: 01mb1eqpcxfq59wkh1yc06y9nx
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets]
sidebar: {label: The entry, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The entry of `credentials`

## One kind for each entry

`credentials` is a field of the workload's spec, beside `llmProfile` and `volumes`. It has up to 32 entries. **Each has a `name` and one field for its kind.** Another way to add a credential, for another protocol, gets a kind of its own later.

| Kind | For | Secret type |
| --- | --- | --- |
| `http` | Any site with HTTPS, by host, path, and method | `http-basic`, `http-token`, or `github-token` |
| `githubPersonalAccessToken` | Reading Git repositories on GitHub with a stored token | `github-token` |
| `githubAppInstallationToken` | The same, with short-lived tokens that the server requests | `github-app` |
| `git` | A `git` volume. [Only the server writes it](#git-volumes) | `github-token`, `github-app`, or `http-basic` |
| [`gitSigning`](signing.md#gitsigning) | Signatures for commits and tags | `ssh-key` |
| [`gitPush`](signing.md#gitpush) | One push of one commit to one branch | `github-token`, `github-app`, or `http-basic` |

The `name` is unique in the list. It has lowercase letters, digits, and hyphens, starts with a letter, and is up to 63 characters long. Records and errors use it.

**A list belongs to the whole workload,** and not to a container. All containers share one network, so a request doesn't show reliably which of them sent it. A report from the guest about it can't [give a right](../../engineering/architecture/workloads/network-policies.md#rules-about-a-process). Every program in the workload can use every entry.

## `http`

```yaml
credentials:
  - name: afakt-read
    http:
      host: github.com
      paths:
        - {pathType: Prefix, path: /tbhb-dev/afakt}
        - {pathType: Prefix, path: /tbhb-dev/afakt.git}
      auth:
        header:
          scheme: Basic
          secretName: github-reader
```

| Field | Meaning | Without it |
| --- | --- | --- |
| `host` | One DNS name in lowercase, without a wildcard, an IP address, a dot at the end, or the suffix `afakt.internal` | Required |
| `port` | The port. Only encrypted connections get a credential | 443 |
| `paths` | 1 to 32 entries with `pathType`, `path`, and `methods` | Required |
| `auth.header.name` | The header for the credential | `Authorization` |
| `auth.header.scheme` | `Basic` or `Bearer` | The header gets the token alone, as in `X-Api-Key: TOKEN` |
| `auth.header.secretName` | A secret of the same project | Required |

| Field of a path | Meaning | Without it |
| --- | --- | --- |
| `pathType` | `Prefix` or `Exact`, as in a [Kubernetes Ingress](https://kubernetes.io/docs/concepts/services-networking/ingress/#path-types) | Required |
| `path` | Starts with `/`, without a query | Required |
| `methods` | One or more of `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, and `DELETE` | All six |

- **A `Prefix` covers whole segments.** `/tbhb-dev/afakt` covers itself and everything below it, but neither `/tbhb-dev/afakt-private` nor `/tbhb-dev/afakt.git`. The example has two paths, because Git asks at the address that it got, with or without `.git`.
- **The whole host is `{pathType: Prefix, path: /}`.** An entry can't mean it by leaving `paths` out.
- **Patterns don't exist,** such as `*` or a regular expression, and an entry can't match a query or a header. A wrong pattern is hard to notice.
- **afakt refuses a path that could never match,** such as one with `..` in it. [Matching a path](requests.md#matching-a-path) has the list.
- **Each scheme needs its own kind of secret.** `Basic` needs a user name and a password, which `http-basic` has. A `github-token` works too, and afakt then fills in the user `x-access-token`. `Bearer`, or no scheme, takes an `http-token` or a `github-token`.
- **The header can't be one that controls the connection** or the length of a message, such as `Host`, `Content-Length`, `Transfer-Encoding`, or `Connection`.

## Kinds for GitHub

```yaml
credentials:
  - name: afakt-read
    githubPersonalAccessToken:
      secretName: github-reader
      repositories: [tbhb-dev/afakt]
  - name: acme-read
    githubAppInstallationToken:
      secretName: github-reader-app
      repositories: ["acme/*"]
```

**Both kinds only read, and only with Git.** Each covers these requests to `github.com`, for the repositories in its list:

| Request | Path |
| --- | --- |
| `GET` | `/OWNER/REPO/info/refs` and `/OWNER/REPO.git/info/refs`, with the query `service=git-upload-pack` and nothing else in it |
| `POST` | `/OWNER/REPO/git-upload-pack` and `/OWNER/REPO.git/git-upload-pack` |

- **`repositories` has 1 to 32 entries.** Each is `OWNER/REPO`, or `OWNER/*` for all repositories of one owner. The owner is never a wildcard.
- **`http` paths can't say this.** No prefix covers each repository of an owner, but only these addresses. For that reason, afakt doesn't turn such an entry into an `http` one. The resolved spec shows it as the caller wrote it.
- **The header is always `Basic`.** For a token of GitHub, the user is `x-access-token`. An entry from a `git` volume with an `http-basic` secret takes the user name and password from there.
- **Uppercase and lowercase don't matter here,** because GitHub treats them as the same.
- **GitHub's API isn't part of them** (proposed). Commands such as `gh issue list` use GraphQL, which a path can't limit, and [later pages of a list](#read-one-address-of-githubs-api) have the repository's number as their address. An agent reads issues with a tool instead, and the gateway for tools has a design of its own. For one address of the API, write an `http` entry.

### Tokens from a GitHub App

**The server requests a new token for each instance.** Neither the App's key nor the token goes to a worker, or into a workload.

1. At the first match, the server signs a short statement with the App's key. GitHub then tells it the App's installation at that owner, which is an organization or a person.
2. The next step [requests a token](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) with only `contents: read`, and only for the listed repositories. With `OWNER/*`, the token covers what the installation covers.
3. GitHub gets the token as `Basic` with the user `x-access-token`. A token works for an hour, and the server gets the next one 10 minutes before the end (proposed).
4. When the instance ends, or somebody removes the entry or one of its repositories, the server [revokes the token](https://docs.github.com/en/rest/apps/installations#revoke-an-installation-access-token).

An installation belongs to one owner. For a list with two owners, the server requests two tokens. They're only in its memory, and after a restart it requests new ones. The old ones run out. A renewal doesn't revoke the old token, because a clone may still use it. Step 4 revokes each token that hasn't run out.

## Limits of each part

Start with the secret. **Its record says which hosts may get it.** An entry can narrow that, and never widen it. A person who creates a workload can't send somebody's token to a server of their choice.

**Whoever creates the workload needs the right to use each of its secrets.** The server checks that at creation, and again for each request. The record of the instance has the ID of each secret beside its name. If somebody deletes a secret and creates another one with the same name, the running instance doesn't get the new one. An agent never gets [a right on secrets](../../engineering/architecture/secrets/access.md#who-can-do-what), so an agent can't write an entry.

### Secret types

This adds five [types](../../engineering/architecture/secrets/types.md#types):

| Type | Stored | Hosts |
| --- | --- | --- |
| `http-basic` | A user name and a password | The ones on the secret's record |
| `http-token` | One token | The ones on the secret's record |
| `github-token` | A fine-grained or classic token for GitHub | `github.com` and `api.github.com` |
| `github-app` | `appId` and `privateKeyBase64` | The same |
| [`ssh-key`](signing.md#the-secret-type-ssh-key) | One Ed25519 key that the server created | None. The server signs with it, and never sends it |

- **`http-basic` and `http-token` need their hosts** when a person creates them, for example `--host npm.example.com` (the option's name is open). Nobody can change them afterward, so the value can't go to another host later.
- **A `github-token` doesn't say what its token may do,** and afakt doesn't ask GitHub. The entry is the limit, also for [a token that could write](security.md#a-token-with-more-rights).
- **A `github-app` doesn't have a client ID or client secret.** For the signed statement, the App's ID is enough. The client secret is for signing people in, which afakt doesn't do with the App.
- **afakt refuses a secret of any other type.** The types for models stay with the [LLM gateway](#model-accounts-and-llmprofile), the one for the image pull stays with the pull, and the types for tools stay with their gateway.

## Overlaps

An overlap is ordinary: a `git` volume of `acme/widgets`, and an entry for `acme/*`. **When both use the same secret, the first entry in the list counts.** The entries of the `git` volumes come first, in the order of the volumes, and the written ones follow. For a `github-app`, the first entry's token goes along, which covers only the repositories of that entry. With different secrets, afakt doesn't create the workload, and the error shows both entries. A change of the order can't send a site another secret. A `gitPush` doesn't overlap with an entry that reads, because Git's first request says which of the two it's for.

## More examples

### Install from a private npm registry

```yaml
credentials:
  - name: acme-packages
    http:
      host: npm.example.com
      paths:
        - {pathType: Prefix, path: "/@acme%2f", methods: [GET]}
        - {pathType: Prefix, path: /@acme, methods: [GET]}
      auth:
        header: {scheme: Bearer, secretName: npm-read}
```

The workload only needs `@acme:registry=https://npm.example.com/` in its `.npmrc`, without a token. **Both paths are necessary.** In a trial, npm 11.21.3 asked for the description of a package at `/@acme%2fwidgets`, with an encoded slash. Its file came from `/@acme/widgets/-/widgets-1.0.0.tgz`. A prefix may end with `%2f`, which then counts as the end of a segment. A registry that serves files under other paths needs those too.

### Read one address of GitHub's API

```yaml
credentials:
  - name: widgets-issues
    http:
      host: api.github.com
      paths:
        - {pathType: Exact, path: /repos/acme/widgets/issues, methods: [GET]}
        - {pathType: Exact, path: /repositories/123456789/issues, methods: [GET]}
      auth:
        header: {scheme: Bearer, secretName: github-reader}
```

Note the numbers. **The second path is for the next pages of the list.** GitHub links them by the repository's number. In a trial, the list at `/repos/OWNER/REPO/issues` linked to `/repositories/NUMBER/issues` as its next page. The query isn't part of the match, so `?page=2` works.

A tool that needs a token to start, such as `gh`, gets any text in `GH_TOKEN`, and `gh api repos/acme/widgets/issues` then works. Some other commands of `gh` use GitHub's GraphQL address, which this entry doesn't cover. An entry for `POST /graphql` would allow each query and change that the token allows.

## `git` volumes

**The server makes an entry of the kind `git` from each `git` volume.** The entry has the volume's name, address, and secret. It covers the two requests that Git uses to read this one repository, with and without `.git`. A caller can't write this kind. The resolved spec shows it, with the volume that it came from.

- **One list has everything that's brokered.**
- **It's checked like a written entry.** If another entry has the volume's name, afakt doesn't create the workload.
- **The secret is a `github-token` or a `github-app`,** or an `http-basic` for another forge.
- **A workload that builds a workspace** clones with the same kind of entry.

Another way is a volume that refers to an entry, as in `git: {repository: ..., credential: widgets-read}`. With it, the list would have only what a person wrote. But that person could point the volume and its entry at different repositories, and the clone would fail in a way that's hard to understand. The operator also decided that a `git` volume has its own secret.

## Model accounts and `llmProfile`

A model account needs more than a credential in a header. The harness connects to `llm.afakt.internal`, and the [LLM gateway](../../engineering/architecture/workloads/network-credentials.md#a-model-request) chooses the provider's host. It also renews sign-ins and answers the token request of `agy`. It counts spending, and replaces only its placeholder. An instance has one account, without a list of paths. For these reasons, `llmProfile` remains a field of its own.

## Other products

| Product | Parts of an entry | Limit to paths | A request that doesn't match | Value that the program sent |
| --- | --- | --- | --- | --- |
| [Vercel Sandbox](https://vercel.com/docs/sandbox/concepts/firewall) | A domain, then rules in order with `match` and `transform` headers | Exact, prefix, or regular expression, and also method, query, and headers | Goes on without the credential | The rule sets the header |
| [Freestyle](https://www.freestyle.sh/docs/vms/network/tls-outbound) | A domain, a source, a destination, `match`, and `transform` | Exact raw path and method | Goes on without the credential | Not stated |
| [Docker's sandboxes](https://github.com/docker/sandbox-kit-spec/blob/a09a310bee80ce8d680437a04e5c0f0c889403f6/docs/spec/capabilities/com.docker.sandbox/credential@1.md) | A domain, a header, and a format | None in the specification | Not stated | A variable in the sandbox has a sentinel instead of the value |
| [Agent Substrate](https://github.com/agent-substrate/substrate/pull/1751) | Patterns of hosts, ports, and effects | None in this change | Denied without a matching rule | Replaced only if the request already has the header |
| [Envoy's credential injector](https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/credential_injector_filter) | One credential for each filter | From the rest of Envoy's configuration | Depends on that configuration | An `overwrite` setting |

This proposal is closest to Vercel and Freestyle. The choice is for each host, and a request that doesn't match goes on. Like Freestyle, it compares the raw path, and it adds prefixes. It leaves out expressions, and a header's free text. The entry has a scheme, and the value comes from the secret.
