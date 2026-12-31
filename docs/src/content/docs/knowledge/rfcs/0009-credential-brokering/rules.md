---
type: RFC Page
title: The entry of credentials
description: The kinds of a brokered credential, their fields, placeholders, the two for GitHub, the secret types, examples, git volumes, and how other products write such rules.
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

`credentials` is a field of the workload's spec, beside `llmProfile` and `volumes`. It has up to 32 entries. **Each has a `name`, one field for its kind, and perhaps a [`placeholder`](#placeholders).** Another way to add a credential, for another protocol, gets a kind of its own later.

| Kind | For | Secret type |
| --- | --- | --- |
| `http` | Any site with HTTPS, by host name, path, and method | `http-basic`, `http-token`, or `github-token` |
| `githubPersonalAccessToken` | GitHub's API with a stored token, and reading Git repositories on GitHub | `github-token` |
| `githubAppInstallationToken` | Reading Git repositories on GitHub, with short-lived tokens that the server requests | `github-app` |
| [`gitSigning`](signing.md#gitsigning) | Signatures for commits and tags | `ssh-key` |
| [`gitPush`](signing.md#gitpush) | One push of one commit to one branch | `github-token`, `github-app`, or `http-basic` |
| [`afaktAPI`](../0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload) | afakt's own API, at `api.afakt.internal` | None |

**`afaktAPI` has no settings and no secret.** [RFC-0023](../0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload) has it, with a placeholder of its own in `AFAKT_TOKEN`. The [first build](proxy.md#first-build) says which kinds come first.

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
- **The whole site is `{pathType: Prefix, path: /}`.** An entry can't mean it by leaving `paths` out.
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

### GitHub's API

**`githubPersonalAccessToken` adds its token to each request to `api.github.com` with one of the [six methods](#http),** as `Authorization: Bearer`. A request with another method, such as `TRACE`, goes on without it. The entry doesn't limit paths, so for those six, the token's own rights are the only limit. Take a fine-grained one that has an end date and only the repositories and permissions that the work needs.

- **`repositories` doesn't limit the API.** GraphQL has one address for everything, and [later pages of a list](#read-one-address-of-githubs-api) have the repository's number in their address. A list of names would promise more than it could keep.
- **For fewer addresses of the API,** write an `http` entry in its place.
- **A tool that needs a token to start,** such as `gh`, gets a [placeholder](#placeholders).
- **The first version has only this part,** with `secretName`, and a `placeholder` with `envNames` and `generate: true`. The placeholder check, with `required`, and the field `value` come in [the next step](../0019-workload-trust-boundary/steps.md#the-steps).

### Git over HTTPS

**Both kinds read with Git, for the repositories in their list.** Each covers these requests to `github.com`:

| Request | Path |
| --- | --- |
| `GET` | `/OWNER/REPO/info/refs` and `/OWNER/REPO.git/info/refs`, with the query `service=git-upload-pack` and nothing else in it |
| `POST` | `/OWNER/REPO/git-upload-pack` and `/OWNER/REPO.git/git-upload-pack` |

- **`repositories` has 1 to 32 entries.** Each is `OWNER/REPO`, or `OWNER/*` for all repositories of one owner. The owner is never a wildcard. A `githubPersonalAccessToken` without the field doesn't cover Git.
- **`http` paths can't say this.** No prefix covers each repository of an owner, but only these addresses. GitHub gets kinds of its own for that reason.
- **The header is always `Basic` for Git.** For a token of GitHub, the user is `x-access-token`.
- **Uppercase and lowercase don't matter here,** because GitHub treats them as the same.
- **`githubAppInstallationToken` doesn't cover the API yet.** For one address of it, write an `http` entry.

### Tokens from a GitHub App

**The server requests a new token for each instance.** The App's key never leaves the server. The token goes to the proxy, and not into the workload.

1. Before the workload starts, the server signs a short statement with the App's key. GitHub then tells it the App's installation at that owner, which is an organization or a person.
2. The next step [requests a token](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) with only `contents: read`, and only for the listed repositories. With `OWNER/*`, the token covers what the installation covers.
3. GitHub gets the token as `Basic` with the user `x-access-token`. A token works for an hour, and the server gets the next one 10 minutes before the end.
4. When the instance ends, or somebody removes the entry or one of its repositories, the server [revokes the token](https://docs.github.com/en/rest/apps/installations#revoke-an-installation-access-token).

An installation belongs to one owner. For a list with two owners, the server requests two tokens. Server and proxy have them only in memory, and after a restart the server requests new ones. The old ones run out. A renewal doesn't revoke the old token, because a clone may still use it. Step 4 revokes each token that hasn't run out. Only the module for GitHub uses the App's key, and each token is for one instance's entry, as [RFC-0020](../0020-secret-providers/index.md#renewals-and-tokens) has it.

## Placeholders

Some programs refuse to start without a token. An entry can give them one that isn't real:

```yaml
credentials:
  - name: github
    githubPersonalAccessToken:
      secretName: github-agent
    placeholder:
      envNames: [GH_TOKEN, GITHUB_TOKEN]
      generate: true
```

| Field | Meaning | Without it |
| --- | --- | --- |
| `envNames` | Variables that afakt sets to the placeholder for the workload's main container | Required |
| `generate` | `true` has afakt make the text, in the form that the vendor's own programs expect | `value` has the text |
| `value` | The text itself | `generate` makes it |
| `required` | Whether a request without the placeholder [gets `403`](requests.md#a-request-that-matches) | `true` |

**The rule of the entry still picks the credential.** The placeholder is only a check after the match. It has two uses: a program starts, and a wrong setup fails at once with `PlaceholderMissing`.

**Both GitHub kinds can have a `placeholder`,** because their tokens are for GitHub's API too. For `githubAppInstallationToken`, the API comes later. Git's own requests for reading [get the credential without the check](requests.md#a-request-that-matches), so `required: true` doesn't end a clone.

**A placeholder isn't a secret, and doesn't protect against a hostile guest.** Every program in the guest can read it and send it.

The server refuses a spec with one of these:

- both `generate` and `value`, or neither,
- a name in `envNames` that the spec sets itself, that two entries have, or that afakt needs for something else, such as `SSL_CERT_FILE`,
- `generate` with a secret type whose provider can't make one,
- a placeholder in a `gitSigning` entry, which adds nothing to a request, or in a `gitPush` entry, which only covers a push over Git.

### Generated placeholders

The secret's provider makes the text, through the optional interface `Placeholderer` in the [provider interface](../0010-secret-types/types.md#the-provider-interface) of RFC-0010. `github-token` and `github-app` get it first. `http-basic` and `http-token` have no vendor, so their entries need `value`. The server makes a new text for each instance, and sends it to the supervisor with the values. The supervisor sets each name in `envNames` to it.

## Limits of each part

Start with the secret. **Its record says which host names may get it.** An entry can narrow that, and never widen it. A person who creates a workload can't send somebody's token to a server of their choice.

**Whoever creates the workload needs the right to use each of its secrets.** The server checks that at creation, and again whenever it gives a value out. The record of the instance has the ID of each secret beside its name. If somebody deletes a secret and creates another one with the same name, the running instance doesn't get the new one. An agent never gets [a right on secrets](../../engineering/architecture/secrets/access.md#who-can-do-what), so an agent can't write an entry.

### Secret types

This adds five [types](../../engineering/architecture/secrets/types.md#types):

| Type | Stored | Hosts |
| --- | --- | --- |
| `http-basic` | A user name and a password | The ones on the secret's record |
| `http-token` | One token | The ones on the secret's record |
| `github-token` | A fine-grained or classic token for GitHub | `github.com` and `api.github.com` |
| `github-app` | `appID` and `privateKey` | The same |
| [`ssh-key`](signing.md#the-secret-type-ssh-key) | One private key: Ed25519, ECDSA, or RSA | None. The server signs with it, and never sends it |

- **`http-basic` and `http-token` need their host names** when a person creates them. The option [comes from the schema](../0010-secret-types/create.md#the-command), once for each name, for example `--host npm.example.com`. Nobody can change the list afterward, so the value can't go to another site later.
- **A `github-token` doesn't say what its token may do,** and afakt doesn't ask GitHub. For Git, the entry is the limit, also for [a token that could write](security.md#a-token-with-more-rights). For the API, the token's rights are.
- **A `github-app` doesn't have a client ID or client secret.** For the signed statement, the App's ID is enough. The client secret is for signing people in, which afakt doesn't do with the App.
- **afakt refuses a secret of any other type.** The types for models stay with the [LLM gateway](#model-accounts-and-llmprofile), the one for the image pull stays with the pull, and the types for tools stay with their gateway. [RFC-0020](../0020-secret-providers/index.md#image-registries) later gives image pulls an `http-basic`, and [keeps a workload's secrets apart](../0020-secret-providers/index.md#secrets-that-workloads-cant-use) from those of a registry or of a server for the Model Context Protocol (MCP).

## Overlaps

An overlap is ordinary, for example between an entry for `acme/widgets` and another for `acme/*`. **When both use the same secret, the first entry in the list counts.** For a `github-app`, the first entry's token goes along, which covers only the repositories of that entry. With different secrets, afakt doesn't create the workload, and the error shows both entries. A change of the order can't send a site another secret. A `gitPush` doesn't overlap with an entry that reads, because Git's first request says which of the two it's for.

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
    placeholder:
      envNames: [GH_TOKEN]
      generate: true
```

The placeholder lets `gh` start. Note the numbers. **The second path is for the next pages of the list.** GitHub links them by the repository's number. In a trial, the list at `/repos/OWNER/REPO/issues` linked to `/repositories/NUMBER/issues` as its next page. The query isn't part of the match, so `?page=2` works.

With this entry, `gh api repos/acme/widgets/issues` works. Some other commands of `gh` use GitHub's GraphQL address, which it doesn't cover. An entry for `POST /graphql` would allow each query and change that the token allows.

## `git` volumes

A `git` volume has the address of a repository, and doesn't have a field for a secret. **Its clone is an ordinary request,** like a `git fetch` that the agent runs later. Whoever writes the spec adds an entry that covers them, for GitHub one of the [two kinds](#kinds-for-github). For another site, an `http` entry has the two addresses that Git uses to read:

```yaml
volumes:
  - name: widgets
    git: {repository: "https://git.example.com/acme/widgets.git"}
credentials:
  - name: widgets-read
    http:
      host: git.example.com
      paths:
        - {pathType: Exact, path: /acme/widgets.git/info/refs, methods: [GET]}
        - {pathType: Exact, path: /acme/widgets.git/git-upload-pack, methods: [POST]}
      auth:
        header: {scheme: Basic, secretName: example-git}
```

- **A public repository doesn't need an entry.**
- **A private one without an entry fails to clone.** GitHub, for example, then answers as if the repository didn't exist. The workload's error has to give the repository, and say that `credentials` doesn't have an entry for it.
- **A workload that builds a workspace** needs an entry in the same way.

## Model accounts and `llmProfile`

A model account needs more than a credential in a header. The harness connects to `llm.afakt.internal`, and the [LLM gateway](../../engineering/architecture/workloads/network-credentials.md#a-model-request) chooses the provider's host name. It also renews sign-ins and answers the token request of `agy`. It counts spending, and replaces only its placeholder. An instance has one account, without a list of paths. For these reasons, `llmProfile` remains a field of its own.

## Other products

| Product | Parts of an entry | Limit to paths | A request that doesn't match | Value that the program sent |
| --- | --- | --- | --- | --- |
| [Vercel Sandbox](https://vercel.com/docs/sandbox/concepts/firewall) | A domain, then rules in order with `match` and `transform` headers | Exact, prefix, or regular expression, and also method, query, and headers | Goes on without the credential | The rule sets the header |
| [Freestyle](https://www.freestyle.sh/docs/vms/network/tls-outbound) | A domain, a source, a destination, `match`, and `transform` | Exact raw path and method | Goes on without the credential | Not stated |
| [Docker's sandboxes](https://github.com/docker/sandbox-kit-spec/blob/a09a310bee80ce8d680437a04e5c0f0c889403f6/docs/spec/capabilities/com.docker.sandbox/credential@1.md) | A domain, a header, and a format | None in the specification | Not stated | A variable in the sandbox has a sentinel instead of the value |
| [Agent Substrate](https://github.com/agent-substrate/substrate/pull/1751) | Patterns of host names, ports, and effects | None in this change | Denied without a matching rule | Replaced only if the request already has the header |
| [Envoy's credential injector](https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/credential_injector_filter) | One credential for each filter | From the rest of Envoy's configuration | Depends on that configuration | An `overwrite` setting |

afakt's entry is closest to Vercel and Freestyle. The choice is for each host name, and a request that doesn't match goes on. Like Freestyle, it compares the raw path, and it adds prefixes. It leaves out expressions, and a header's free text. The entry has a scheme, and the value comes from the secret.
