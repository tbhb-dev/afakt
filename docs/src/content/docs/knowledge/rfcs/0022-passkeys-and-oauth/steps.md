---
type: RFC Page
title: Order of work
description: Where the code for users, passkeys, and OAuth goes, the steps in their order, work left out, and the pages that change after approval.
x-afakt-id: 01mb3yy65qfqftm7srz1q3wkcg
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui, go]
sidebar: {label: Order of work, order: 10}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work

## Packages and folders

One new module, `users`, in the layout of [RFC-0018](../0018-module-layout/index.md). Users, passkeys, sessions, and OAuth sign-ins are together because deleting a passkey ends the other two in one transaction.

```text
internal/modules/users/
  user.go  passkey.go  session.go  signin.go
  config.go                       limits of time, until they're settings
  actions/  events/  faults/
  afaktserver/                    for the server
  afakt/                          for the command
  internal/
    domain/                       when a code, a session, or a token ends
    app/                          enroll, sign in, approve, and end
    store/                        the tables
    adapters/webauthn/            the only user of go-webauthn
    adapters/oauth/               the only user of the OAuth library
    cli/afakt/admin/              passkey and session
    cli/afakt/auth/               login, status, and logout
```

| Part | Place |
| --- | --- |
| The page's routes for signing in, as JSON under `/auth/` | A group `auth`, in `api/auth/v1` and `internal/httpapi/auth`. The [web listener](../../engineering/architecture/web-ui/bff.md) serves them |
| `/oauth/…` and the metadata | `users/afaktserver` registers them with the same listener. The standards describe them, so they aren't in the API's files |
| Passkeys and sessions for the command on the server's machine | `api/admin/v1` and `internal/httpapi/admin` |
| The check of a token or a session on each route | `internal/platform/httpserver` calls an interface, and `cmd/afakt-server` passes in `users` |
| The pages | `web/src/shared/auth`, and a module `users` in `web/src/modules` |

`users` imports `audit`, and no other module. Others get only the user's ID, as the [`Actor`](../0018-module-layout/modules.md#the-shared-module) of a change.

## Order

**The work starts after RFC-0018 and the first version of RFC-0019.** Each step is useful without the next one.

1. **A Web UI RFC with mockups** for the pages: enrolling, signing in, the list of sessions, and typing a device code. This RFC says only what they do.
2. **Passkeys and sessions** at a real HTTPS name. That's `users` with its tables, `afakt admin passkey` with `create`, `list`, and `delete`, and `afakt admin session delete`. The web UI then has the sign-in page, and [behind it](sessions.md#from-a-web-ui-without-a-sign-in) the lists of sessions and passkeys. The [controls](threat-model.md#phase-7-controls) of this step come with it, and a person tries [each passkey app](security.md#a-passkey-app-that-doesnt-ask) before the release.
3. **The device code** for `afakt auth login`, with the API's own address, tokens, `status`, and `logout`. This also brings the approval with a passkey, and the [number that comes back](oauth.md#approval-from-another-device).
4. **A browser on the same computer,** for `afakt auth login`. It becomes the default, and a key can turn the device code off. A trial of [`Sec-Fetch-Site`](trials.md#unknowns) with a browser that `afakt` opens comes first.
5. **Your own computer** at `afakt.localhost`. A trial with Safari and 1Password comes first.
6. **Approvals** in the web UI, with a design of their own. It follows the [rules for the statement](sessions.md#the-statement-on-the-page), and says how to keep the number of approvals low.

The step for passkeys and sessions takes three pull requests. The module with its store comes first. After the command and the endpoints, the pages come last.

## Work left out

| What | When | Reason |
| --- | --- | --- |
| Mobile and native clients | Medium term, as the operator decided | They need a client entry each, and an address that belongs to the app |
| A second person, and roles | With the first one who needs access | The tables have the user's ID already |
| Tokens for programs without a person | With the first such program | It needs narrower scopes, and an owner |
| Tokens that work on one device only | Later | [Proof of possession](https://www.rfc-editor.org/rfc/rfc9449.html) would make a stolen token useless. The library has it |
| OpenID Connect | When another service wants afakt's sign-in | See [what that costs](oauth.md#the-parts-of-openid-connect-that-are-missing) |
| Enrolling from the web UI | Not planned | A stolen session could then add a passkey |
| Recovery codes | No | The server's machine is the way back |
| An alarm for a new passkey | With the alarms | The audit log and the list have it until then |

## After approval

These change with the step that they belong to.

| Page | Update |
| --- | --- |
| [Signing in to the web UI](../../engineering/architecture/web-ui/auth.md) | Rewritten, as [listed](sessions.md#changes-to-todays-design) |
| [The web UI's backend](../../engineering/architecture/web-ui/bff.md) | The routes for signing in, a column for the session, the endpoints for programs, and the [address of the REST API](addresses.md) |
| [RFC-0018](../0018-module-layout/index.md) | The module `users`, the group `auth`, and the [open routes](../0018-module-layout/wiring.md#who-can-call) |
| [Audited actions](../../engineering/architecture/audit/actions.md#sign-ins) | The [new actions](security.md#audit-records), and what each one has |
| [Access to secrets](../../engineering/architecture/secrets/access.md#reaching-the-server) | What a signed-in person may do over the network |
| [Secret store](../../engineering/architecture/secrets/stores.md) | The key for tokens, and the adapter for the Keychain, which the command shares |
| [Web UI used by others](../../engineering/security/threats/web-ui-used-by-others.md) | A new rating, with high severity, the likelihood `Unlikely`, and medium risk |
| [Security pages](../../engineering/security/index.md) | The new [threats](threat-model.md#the-register), [controls, and assumptions](threat-model.md#phase-7-controls) with their numbers. [TA4](../../engineering/security/actors/network-reader.md) goes up to Medium. The private network becomes a zone, and the scope includes the sign-in |
| [Serving artifacts](../../engineering/architecture/artifacts/serving.md) | The server refuses the web UI's name for them. The page describes the one-time code itself, because `afakt web open` no longer exists |
| [The server on Kubernetes](../0004-server-on-kubernetes/chart.md) | The second address, and the command in the pod |
| [Command standard](../../../../../rules/engineering/go/cli.yaml#go-cli-007) | The nouns `admin`, `auth`, `passkey`, and `session`, and the verbs `login`, `logout`, and `status` |
| Requirements | The [proposals](requirements.md) |
| Constraints | Browsers keep the part after `#` in their history. The relying party ID has no port. Some passkey apps say that they checked the person when they didn't |
| Manual | A page for each command, the commands after a restore, and the passkey apps that ask each time |

## Later

The [threat model](threat-model.md) led to these steps. None of them has to come with the first version:

| Step | Against | When |
| --- | --- | --- |
| The server notices a restored database by itself, and ends all sessions and sign-ins. The audit log's [mark](../../engineering/architecture/audit/integrity.md#after-a-restore) already shows it | Restored backup | With that mark |
| A new passkey or sign-in shows up in the web UI at the next visit, and as an alarm | Agent's own passkey, stranger's sign-in | With the alarms |
| The operator can set the address of the proxy. Records and pages then show the address that it adds, and the server still doesn't decide anything by it | Unclear records, stranger's sign-in | When somebody misses the address |
| Tokens that work on one device only | Stolen token | See [work left out](#work-left-out) |
| A sign-in for an agent outside a workload, with fewer rights than the operator's | Agent as the operator | With tokens for programs without a person |
| A limit in the design of approvals for their number each day | Approval of an agent's text | With the step for approvals |
