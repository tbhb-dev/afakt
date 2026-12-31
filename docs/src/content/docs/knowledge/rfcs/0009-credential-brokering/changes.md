---
type: RFC Page
title: Dropped, replaced, and later
description: Each part of the earlier design that this changes, the work left out, and the pages, requirements, and terms to check during the build.
x-afakt-id: 01mb1eqqxdep3vfvph2eta8546
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets]
sidebar: {label: Changes, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dropped, replaced, and later

afakt doesn't keep an old way beside the new one. One change does the whole replacement.

## Replaced design

| Part | Where | Fate |
| --- | --- | --- |
| The forge proxy or forge broker | [Network credentials](../../engineering/architecture/workloads/network-credentials.md#git), [building blocks](../../engineering/architecture/05-building-block-view.md), [context](../../engineering/architecture/03-context-and-scope.md), `workspace.dsl`, [workspaces](../../engineering/architecture/workspaces/contents.md) | **Replaced by** the one proxy |
| The decision that the forge token stays in the forge broker | [Architecture decisions](../../engineering/architecture/09-architecture-decisions.md) | **Replaced by:** the [proxy gets it through the supervisor](proxy.md#who-adds-the-credential) |
| The route that opens only during a fetch that afakt starts | Network credentials, [workspace trust](../../engineering/architecture/workspaces/trust.md#reading-from-the-forge), [VM control API](../../engineering/architecture/workloads/vm-control-api.md) | **Replaced by** an entry for as long as the virtual machine runs. `workspace.hydrate` no longer closes anything |
| The first request has to have `service=git-upload-pack` in its query | Network credentials | **Kept** for the kinds that read with Git. [`gitPush`](signing.md#gitpush) needs the other query |
| The token itself reads one repository and can't write | Network credentials | **Replaced by** the entry as the limit. A token may have more rights, and [an entry that reads with Git doesn't use them](security.md#a-token-with-more-rights). The operator decided that. For GitHub's API, a stored token [has all its rights](rules.md#githubs-api) |
| `403` for everything else at the forge | Network credentials | **Replaced by** passing the request on without a credential |
| At other times, the forge is an ordinary site | Network credentials | **Replaced by** decrypting it whenever the instance has an entry for it |
| Forges are never part of brokering for other services | Network credentials, section on other services | **Dropped.** One proxy covers them. An agent doesn't get a credential this way either |
| The placeholder in a variable such as `NPM_TOKEN` | The same section | **Replaced by** the optional [placeholder](rules.md#placeholders) of an entry. It's a check, and doesn't pick the credential |
| The secret comes from the launch's record | The same section | **Replaced by** the instance's entries |
| A rule with `inject` has to allow it | The same section, [network policies](../../engineering/architecture/workloads/network-policies.md) | **Replaced by** the entry. A policy can only forbid |
| A private image on `ghcr.io` in a build inside a workload | The same section | **Later.** Such a registry trades a password for a short-lived token at another address, which entries don't do yet |
| The certificate authority covers the workload's forge, and names with a placeholder | [Certificates](../../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy) | **Replaced by** the host names of the entries |
| A repository on the host's disk, which the host serves without a token | Section on Git | **Later,** with volumes. It doesn't need a credential, so it isn't brokering |
| The open question of who adds the forge's token | Network credentials, [identity](../../engineering/architecture/workloads/identity.md) | **Replaced by** [the proxy](proxy.md#who-adds-the-credential) |
| The audit action `forge.fetch` | [Actions](../../engineering/architecture/audit/actions.md) | **Replaced by** the grant |
| The gateway believes the workload's ID in a header | Network credentials | **Replaced by** [a token for one service](security.md#connections-to-the-server), after the first version, as RFC-0023 has it |
| [`repository-from-the-record`](../../../../../requirements/server/repository-from-the-record.yaml) | Requirements | **Replaced.** The server still decides only by its own record. Its reason and its case `clone-inside` speak of the forge's read route. They then say that a repository outside the record doesn't get a token |
| A guest never pushes, and doesn't get a credential for it | [Architecture decisions](../../engineering/architecture/09-architecture-decisions.md), [introduction](../../engineering/architecture/01-introduction-and-goals.md), [pulls](../../engineering/architecture/work-management/pulls.md) | **Replaced by** [`gitPush`](signing.md#gitpush) for one commit, in a workload without an agent. The agent's own workload still can't push |
| The Committer applies a patch to its own copy of the repository. It then pushes the one signed commit | [Building blocks](../../engineering/architecture/05-building-block-view.md), `workspace.dsl`, Network credentials, [agent execution](../../engineering/architecture/agents/execution.md), [the build workflow](../../engineering/architecture/work-management/workflows/build/index.md) | **Replaced by** a commit that the maker makes and [the server signs](signing.md#gitsigning). Checks and hooks run in a workload from the maker's snapshot, and another one from the same snapshot pushes this one commit, as in the [build workflow](../../engineering/architecture/workloads/snapshots.md#the-build-workflow). Nobody has built it yet |

## Work left out

| What | When | Reason |
| --- | --- | --- |
| Pushing more than one commit ID or branch with one entry | No | A new entry costs only a new workload, and a wider one is hard to check |
| Logins with SSH | Later | [The same way fits](signing.md#logins-with-ssh), but afakt can't see what happens after the login |
| Git over SSH | No | The operator decided on HTTPS, and SSH needs another proxy |
| Git Large File Storage in the kinds for Git | Later | It needs one more path, `POST /OWNER/REPO.git/info/lfs/objects/batch`, and its files come from another site. The [answer](https://github.com/git-lfs/git-lfs/blob/70ab27b7190ed1ff46675cee08bcac90390f5072/docs/api/batch.md) gives the program that address. It can also give headers, which may have a short-lived credential. That needs its own review |
| GitHub's API in `githubAppInstallationToken` | Later | The first version has [the API with a stored token](rules.md#githubs-api) |
| Other permissions for a token from a GitHub App | Later | `contents: read` is enough for reading with Git. Only [`gitPush`](signing.md#gitpush) requests more |
| Submodules in other repositories | Later | An entry covers only the repositories that it names. A person can add each other one |
| Protocols other than HTTP and the one for SSH agents | Later | Each one gets a kind and a parser of its own |
| Secrets as files or variables | No | The operator decided that afakt never puts a secret's value into the virtual machine |
| Wildcards in host names | Later | Nobody has needed one |
| HTTP/2 to a destination with a credential | Later | The first version reads one protocol |
| Private addresses | Later | They wait for the filter for addresses, which lets a person allow one |
| Registries that trade a password for a token | Later | Each one needs a handler |
| Matching a query, a header, or a body in an `http` entry | No | Such rules are easy to get wrong. Only the kinds for Git do it, for two fixed requests |

## Checklist for the build

The operator approved the design. Each area has to say and do what these pages have, and some pages already do.

| Area | To check |
| --- | --- |
| Workload architecture | `network-credentials.md` and its diagram, `network-policies.md`, `network-egress.md`, `identity.md`, `container-images.md`, `vm-control-api.md`, `model.md`, and the spec pages `fields.md`, `rules.md`, `volumes.md`, and `templates.md` |
| Other architecture | The workspace pages `index.md`, `contents.md`, and `trust.md`, the arc42 pages 03, 05, 06, and 09, `workspace.dsl` with its generated files, `audit/record.md`, `audit/actions.md`, and the secrets pages `index.md`, `types.md`, `providers.md`, `access.md`, and `rotation.md` |
| Security | The guarantee [No credentials](../../engineering/security/guarantees/no-credentials.md), the control [One kind of request from the guest](../../engineering/security/controls/one-kind-of-guest-request.md), a new threat for misused brokered credentials with its controls, and the [supervisor-to-server boundary](../../engineering/security/boundaries/supervisor-to-server.md) |
| Requirements | `repository-from-the-record.yaml`, and new ones. Each row of the [security table](security.md#attempts-by-a-hostile-guest) and the audit record of each grant need one |
| The guarantee's text | It says that a site's answer can have [a short-lived credential of its own](security.md#limits-of-the-protection) |
| Faults | New pages for a site that refuses a credential, a GitHub App without a token, and a brokered transfer that breaks off |
| Terms | A new one for a brokered credential, and `workload-certificate-authority.md` and `model-endpoint.md` |
| Manual | The pages for the new secret types, the spec, `git` volumes, and errors |
| [Workloads and instances](../../engineering/architecture/workloads/instances.md#effect-of-a-change), which took over from RFC-0008 | The rows for `credentials` in the table of the effect of a change |
