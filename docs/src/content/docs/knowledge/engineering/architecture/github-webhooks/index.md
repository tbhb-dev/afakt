---
type: Index
title: GitHub webhooks architecture
description: The way of a webhook from GitHub into afakt, with the public address, the secret, and the steps to build it, for people and agents who build it.
status: draft
updated: "2026-12-28"
tags: [afakt, events, github, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# GitHub webhooks architecture

GitHub sends a webhook, which is a message over HTTPS, when something happens in a repository. afakt turns it into an [external event](../events/index.md), so that a new pull request or a comment can start work within seconds. Most of this is a proposal. [Today](#today) says what exists.

## The whole in five minutes

![GitHub sends a webhook over HTTPS to a public address that passes on only this route. In afakt server, the webhook goes through a size limit, the signature check, a rate limit, and the translation into one external event. The event goes to the stream AFAKT_EXTERNAL_EVENTS, and from there to the integration service.](./delivery-path.d2)

- **A webhook only tells afakt where to look.** The receiver keeps the numbers that identify the record. It throws the rest away, such as titles and comments.
- **Nobody can make afakt do something with a false webhook.** The receiver refuses one without the right signature.
- **afakt works without webhooks too.** The integration service compares its records with GitHub from time to time. Webhooks only make it faster, so a home server doesn't need a public address.
- **The receiver doesn't make decisions.** It can't tell which project a webhook is for, and it doesn't start work.

The table of GitHub's events is in [Translation](translation.md). [Receiving](receiving.md) has the answers to GitHub, the limits, and the faults.

## App and secret

**A webhook of the organization delivers the events (proposed).** The operator adds [that webhook](https://docs.github.com/en/webhooks/types-of-webhooks) on GitHub, with one address and one secret for the repositories of the organization. Its media type has to be JSON, because the receiver refuses a form. GitHub has such webhooks for organizations only. It offers [each event that afakt reads](translation.md) [there too](https://docs.github.com/en/webhooks/webhook-events-and-payloads).

**The App is for the calls.** The operator also creates a private GitHub App for their afakt and installs it for the repositories where afakt works. Its webhook stays off.

**The App has to be private,** because any GitHub user could [install a public one](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/making-a-github-app-public-or-private). GitHub installs a private one only on the account where somebody registered it. For repositories in two organizations, the operator needs two Apps, and each is a [forge connection](../project-management/integrations.md#parts-of-an-integration) with a webhook secret of its own. afakt starts with one. Later, the receiver accepts the secret of each.

| Way | Advantage | Disadvantage |
| --- | --- | --- |
| **A webhook of the organization, with one secret** | The operator sets it up once, also for repositories that come later | Whoever has the secret can send false webhooks for every repository |
| A webhook and a secret for each repository | A stolen secret affects one repository | Somebody has to set up each repository |

A false webhook does little harm, because afakt reads the record at GitHub before it changes anything. The worst case is needless calls to GitHub, so one secret is enough.

**The secret is in afakt's [secret store](../secrets/index.md),** with the type [`github-webhook-secret`](../secrets/types.md#types). It has 32 to 1,024 characters, and afakt refuses one with space or a line break at either end. There's no setting for the secret or for a file that has it. A person [stores it through the server's Unix socket](../../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-webhook-secret-through-the-server).

**A new secret doesn't lose webhooks (proposed).** After a rotation, the receiver accepts the old secret as well, for a day at most. After a theft, the operator can end the old one at once with a restart of the server. Deleting the secret ends it too, and removes the new one.

## The way in from the internet

GitHub's servers have to reach the receiver, but afakt's API must not be open to the internet.

**The receiver has an address of its own in the server.** It listens on its own port, which has only the one route. A mistake in a proxy then can't expose the API or the web UI. The server doesn't open the port until the operator sets [its address](../../../../manual/reference/commands/afakt/afakt.toml.5.md#the-server-table).

In front of it, the operator puts whatever they already use:

| Way | Good for | Disadvantage |
| --- | --- | --- |
| Their own reverse proxy, or a tunnel service | Everyone with a server or a domain | One more thing to set up. It sees titles, comments, and code from private repositories in clear text |
| No public address | A server at home, or a first try | Changes on GitHub show up only at the next comparison |
| A separate service that receives webhooks and passes them on through NATS | Companies that already have one | afakt would need a second way in, with other messages |

**This design leaves out the third way,** because afakt would depend on a service that isn't part of it.

**The proxy or tunnel should let in only GitHub's own addresses,** as [GitHub recommends](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks). On its own, the receiver can't cope with thousands of false requests. Any log of the bodies there should be off, too.

## Security

Comments and titles come from strangers, because anybody can write them in a public repository. The [table of threats](receiving.md#threats) has the details. These are the main points:

- **Text from GitHub doesn't get past the receiver.** The event has numbers, the hash of a commit, times, and for a push the name of a branch. That name [can come from a stranger](translation.md#allowed-values) too.
- **The receiver reads a webhook only after it has checked the signature.**
- **Webhooks can't use up afakt's calls to GitHub.** They have [a share of their own](receiving.md#calls-to-github).
- **It doesn't keep the original,** and doesn't write any of it to a log. GitHub shows the operator each delivery of the last three days.

## Neutral and GitHub's own parts

| Part | For GitHub only? |
| --- | --- |
| The route, the signature, and the translation | Yes |
| The event, its kinds, and its stream | No. A second forge would send the same types, with another `source` |
| The integration service's reading | Partly. It has an adapter for each forge |

afakt starts with GitHub alone, so this design goes no further.

## Steps

1. **The first kind of event (built).** The receiver translates webhooks about pull requests, and publishes them. The stream and its settings came with this step.
2. **The first reader.** The [integration service](../project-management/integration-service/steps.md) reads the pull request at GitHub and updates afakt's record.
3. **The port and the limits (partly built),** before anybody opens the receiver to the internet.
4. **Pushes, reviews, checks, comments, and issues,** each together with its reader.
5. **The alarm** for webhooks that stop coming, on servers with an address for them.

## Choices that are open

| Choice | Recommendation |
| --- | --- |
| How GitHub reaches afakt's own servers | A tunnel that passes on only this route, after step 3. Until then, they compare with GitHub |
| Whether afakt keeps the original webhook for a while | No. The integration service reads GitHub anyway, and GitHub keeps each delivery for three days |

## Today

- `POST /webhooks/github` is on a port of its own, which has no other route. The [settings `webhook_address` and `webhook_port`](../../../../manual/reference/commands/afakt/afakt.toml.5.md#the-server-table) turn it on. By default, the address is unset.
- It [checks the signature](../../../../../../../../internal/adapter/inbound/webhook/github.go) with the newest [`github-webhook-secret`](../secrets/types.md#types) of the default project that isn't deleted. It uses one in the state `ready` or `unchecked`. If the newest one is past an exact expiry or in another state, the receiver has no secret, and it never takes an older one. Later, each [forge connection](../project-management/integrations.md#parts-of-an-integration) says which secret it uses (proposed).
- The server reads the secret once at its start, without holding up the start, and once after it has stored a new one. It keeps the value in memory. No request causes a read of the secret store. Until the read at start ends, every webhook gets 401.
- Without a secret, every webhook gets 401, and the server doesn't read its body. The causes include a secret that nobody has stored and a store that doesn't answer. In each case, the server [logs why](../../faults/webhook-secret-missing.md). It doesn't try again by itself, because each try can open a window on a Mac, but a restart or a new secret does.
- **During a rotation, webhooks get 401.** Only the newest secret counts, so between the change in afakt and the one on GitHub, the two don't match. GitHub doesn't send those webhooks again by itself. [Taking the old secret for one more day](https://github.com/tbhb-dev/afakt/issues/2977) isn't built.
- Only a server that can [create secrets](../../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) can receive webhooks, which today is one on a Mac with the built-in database on disk.
- The port takes at most 100 connections at once, and a header of at most 16 KiB within 2 seconds. A body then has 3 seconds.
- For each `pull_request` webhook, it publishes an [external event](../events/index.md) to `AFAKT_EXTERNAL_EVENTS`. It answers 202 once NATS has the event, and 503 if NATS doesn't confirm it within four seconds. It answers any other event with 204.
- It refuses a body over 5 MiB with 413, and a [value in the wrong form](../../faults/github-webhook-unreadable.md) with 422.
- The limits for bodies in memory and for the rate aren't built. **Don't open the route to the internet yet.** [Those limits](https://github.com/tbhb-dev/afakt/issues/2499) come first.
- afakt doesn't read the events, and can't read pull requests from GitHub yet. It also has no way to find a lost webhook later.
