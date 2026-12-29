---
type: RFC Page
title: The entry of credentials
description: The fields of a brokered credential, who limits what, the secret types, three examples, git volumes, and how other products write such rules.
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

## Fields

`credentials` is a field of the workload, beside `llm_profile` and `volumes`. It has up to 32 entries, and each has these fields:

| Field | Meaning | Without it |
| --- | --- | --- |
| `name` | Unique in the list. Lowercase letters, digits, and hyphens, from a letter, up to 63 characters. Records and errors use it | Required |
| `secret` | The name or ID of a secret in the same project. The resolved spec has its ID too | Required |
| `host` | One DNS name in lowercase, without a wildcard, an IP address, a dot at the end, or the suffix `afakt.internal` | Required |
| `port` | The port. Only encrypted connections get a credential | 443 |
| `paths` | 1 to 32 entries with `path` and `methods` | Required |

| Field of a path | Meaning |
| --- | --- |
| `path` | Starts with `/`, without a query. One that ends with `/` or `%2f` is a prefix, and any other is exact |
| `methods` | One or more of `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, and `DELETE`, without a default |

- **The whole host is `{path: /, methods: [...]}`.** An entry can't mean it by leaving `paths` out.
- **A list belongs to the whole workload,** and not to a container. All containers share one network, so a request doesn't show reliably which of them sent it. A report from the guest about it can't [give a right](../../engineering/architecture/workloads/network-policies.md#rules-about-a-process). Every program in the workload can use every entry.
- **Entries can't overlap.** If entries for one host and port have a method in common and paths that overlap, afakt doesn't create the workload. The error shows both. The order of entries never matters.
- **Patterns don't exist,** such as `*` or a regular expression, and an entry can't match a query or a header. A wrong pattern is hard to notice.
- **afakt refuses a path that could never match,** such as one with `..` in it. [Matching a path](requests.md#matching-a-path) has the list.

## Limits of each part

Start with the secret. **The secret's record says how its value gets into a request, and which hosts may get it.** The entry can narrow that, and never widen it. It doesn't have a field for a header or a format, and afakt refuses a host that the secret doesn't list. A person who creates a workload can't send somebody's token to a server of their choice.

**Whoever creates the workload needs the right to use each of its secrets.** The server checks that at creation, and again for each request. An agent never gets [a right on secrets](../../engineering/architecture/secrets/access.md#who-can-do-what), so an agent can't write an entry.

### Secret types

Today's [types](../../engineering/architecture/secrets/types.md#types) are for models and for the image pull, and an entry can't use them. This adds three:

| Type | Stored | Hosts | How it gets into a request |
| --- | --- | --- | --- |
| `host-token` | One token | The ones on the secret's record | `Authorization: Bearer`, or `Basic` with a user name from the record, or a header from the record |
| `github-token` | A fine-grained or classic token for GitHub | `github.com` and `api.github.com` | `Basic` with the user `x-access-token` on `github.com`, and `Bearer` on `api.github.com` |
| `github-app`, later | The App's ID, its installation, and its private key | The same | The same, with a token that the server requests for one repository and `contents: read` |

- **A `host-token` needs its hosts and its form** when a person creates it, for example `--host npm.example.com --as bearer` (the names of the options are open). Nobody can change either one afterward, so the value can't go to another host later.
- **A header from the record** can't be one that controls the connection or the length of a message, such as `Host`, `Content-Length`, `Transfer-Encoding`, or `Connection`.
- **A `github-token` doesn't say what its token may do,** and afakt doesn't ask GitHub. The entry's paths are the limit.
- **A `github-app` gives a narrow token.** GitHub lets a request list [the repositories and the permissions](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) of an installation token, which ends after an hour. The server takes the repository from the entry's paths. Each path has to start with `/OWNER/REPO.git/` or `/repos/OWNER/REPO/` for one repository. The key and the token never leave the server.

## Examples

### Read one repository on GitHub

```yaml
credentials:
  - name: widgets-read
    secret: widgets-read        # a github-token
    host: github.com
    paths:
      - {path: /acme/widgets.git/info/refs, methods: [GET]}
      - {path: /acme/widgets.git/git-upload-pack, methods: [POST]}
```

### Install from a private npm registry

```yaml
credentials:
  - name: acme-packages
    secret: npm-read            # a host-token for npm.example.com, as Bearer
    host: npm.example.com
    paths:
      - {path: "/@acme%2f", methods: [GET]}
      - {path: "/@acme/", methods: [GET]}
```

The workload only needs `@acme:registry=https://npm.example.com/` in its `.npmrc`, without a token. **Both paths are necessary.** In a trial, npm 11.21.3 asked for the description of a package at `/@acme%2fwidgets`, with an encoded slash. Its file came from `/@acme/widgets/-/widgets-1.0.0.tgz`. A registry that serves files under other paths needs those too. For a registry that has only private packages, `{path: /, methods: [GET]}` does the same.

### Read one address of GitHub's API

```yaml
credentials:
  - name: widgets-issues
    secret: widgets-api         # a github-token
    host: api.github.com
    paths:
      - {path: /repos/acme/widgets/issues, methods: [GET]}
      - {path: /repositories/123456789/issues, methods: [GET]}
```

Note the numbers. **The second path is for the next pages of the list.** GitHub links them by the repository's number. In a trial, the list at `/repos/OWNER/REPO/issues` linked to `/repositories/NUMBER/issues` as its next page. The query isn't part of the match, so `?page=2` works.

A tool that needs a token to start, such as `gh`, gets any text in `GH_TOKEN`, and `gh api repos/acme/widgets/issues` then works. Some other commands of `gh` use GitHub's GraphQL address, which this entry doesn't cover. An entry for `POST /graphql` would allow each query and change that the token allows, because a path can't limit them.

## `git` volumes

**The server makes an entry from each `git` volume.** The entry gets the volume's name and secret, the host of the address, and the two paths of the repository. When an address lacks `.git`, the server adds it, so both the clone and the entry use one form. A reader of the resolved spec sees where the entry came from in the field `volume`, which the proxy ignores, because it deals only with hosts, paths, and methods.

- **One list has everything that's brokered.**
- **It's checked like a written entry.** A second entry for the same paths, or with the volume's name, refuses the workload.
- **The secret is a `github-token`,** or a `host-token` for another forge.
- **A workload that builds a workspace** clones with the same kind of entry.

Another way is a volume that refers to an entry, as in `git: {url: ..., credential: widgets-read}`. With it, the list would have only what a person wrote, and two volumes could share an entry. But each person would have to write Git's two paths by hand. That person could also point the volume and its entry at different repositories. Besides, the operator decided that a `git` volume has its own secret.

## Model accounts and `llm_profile`

A model account needs more than a credential in a header. The harness connects to `llm.afakt.internal`, and the [LLM gateway](../../engineering/architecture/workloads/network-credentials.md#a-model-request) chooses the provider's host. It also renews sign-ins and answers the token request of `agy`. It counts spending, and replaces only its placeholder. An instance has one account, without a list of paths. For these reasons, `llm_profile` remains a field of its own.

## Other products

| Product | Parts of an entry | Limit to paths | A request that doesn't match | Value that the program sent |
| --- | --- | --- | --- | --- |
| [Vercel Sandbox](https://vercel.com/docs/sandbox/concepts/firewall) | A domain, then rules in order with `match` and `transform` headers | Exact, prefix, or regular expression, and also method, query, and headers | Goes on without the credential | The rule sets the header |
| [Freestyle](https://www.freestyle.sh/docs/vms/network/tls-outbound) | A domain, a source, a destination, `match`, and `transform` | Exact raw path and method | Goes on without the credential | Not stated |
| [Docker's sandboxes](https://github.com/docker/sandbox-kit-spec/blob/a09a310bee80ce8d680437a04e5c0f0c889403f6/docs/spec/capabilities/com.docker.sandbox/credential@1.md) | A domain, a header, and a format | None in the specification | Not stated | A variable in the sandbox has a sentinel instead of the value |
| [Agent Substrate](https://github.com/agent-substrate/substrate/pull/1751) | Patterns of hosts, ports, and effects | None in this change | Denied without a matching rule | Replaced only if the request already has the header |
| [Envoy's credential injector](https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/credential_injector_filter) | One credential for each filter | From the rest of Envoy's configuration | Depends on that configuration | An `overwrite` setting |

This proposal is closest to Vercel and Freestyle. The choice is for each host, and a request that doesn't match goes on. Like Freestyle, it compares the raw path, and it adds prefixes. It leaves out order and expressions, and the header's value too, because the secret's type gives that.
