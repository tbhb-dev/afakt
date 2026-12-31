---
type: RFC Page
title: Authority and trust domain
description: The keys of the afakt server's own authority, what a certificate looks like, the name of the trust domain, and how a guest checks its host.
x-afakt-id: 01mb43qh9weyva2sxym25nz8va
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T20:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Authority, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Authority and trust domain

## The server's authority

The authority is a part of `afakt-server`. It signs certificates with Go's `crypto/x509`, and tokens with `go-jose`, because `go-spiffe` v2 only parses and checks. Outside its tests, that library has no code that signs. The authority follows the SPIFFE standards for [certificates](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md), [tokens](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md), and [bundles](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE_Trust_Domain_and_Bundle.md). It serves only afakt's own server, workers, and workloads. Another program can't request an identity.

### Keys

Both are for ECDSA with P-256.

| Key | Signs | Lasts | Place |
| --- | --- | --- | --- |
| **Authority's key** | Certificates of the server, workers, and workloads | 10 years | The server's [secret store](../../engineering/architecture/secrets/stores.md) |
| **Token key** | Tokens (`ES256`) | 1 day | The private half in the server's [secret store](../../engineering/architecture/secrets/stores.md), beside the authority's key. Its ID, public half, and time in the server's database |

**The server keeps its token key over a restart,** and a key signs for one day. At a change, the server deletes the old private half, and the public half still checks tokens for one hour. If the server can't make the next key, the old one signs for up to a second day while the server tries again. Only the server checks these tokens, and nobody else needs to know the key.

**This way, a token works until its own end, also over a restart,** and supervisors and proxies only connect again. If the store doesn't have the private key that the database names, the server makes a new one. After somebody restored a database from before the current key, every token is then void once, because the database doesn't have the public half of its key.

**The key doesn't have to stay in memory only:**

- **A thief of the secret store gains nothing by the token key.** The authority's key is in the same store, and it can do more.
- **A restored database brings no token back for long,** because tokens end after 15 minutes at the latest.
- **The way [through the worker](lifecycle.md#restarts) stays,** for a token that has run out. Trials took it, and [step 2](changes-and-plan.md#steps) tests it, so an error in it doesn't wait for a long sleep to show.

### One key and no intermediate

**The first version has one key,** which signs every certificate itself. The operator decided that, and it replaces an earlier decision. That one had an offline root, and an intermediate in the server.

| | Root and intermediate in the server | Root offline | One key |
| --- | --- | --- | --- |
| Somebody gets into the server's secret store | They have both | They have the intermediate | They have the key |
| What they sign afterward works until | The root changes | The intermediate ends, up to 30 days | The key changes |
| To end it sooner | Each worker joins again | Each worker joins again | Each worker joins again |
| Work for the operator without an attack | None | A signature from the offline root each month. Without it, everything stops | None |

- **A trust bundle has only roots.** That's afakt's rule, and the standard only [recommends](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md#61-publishing-spiffe-bundle-elements) it. Taking a stolen intermediate back isn't possible with it. In a [trial](changes-and-plan.md#trial-results), a certificate from a stolen intermediate still passed after the server had a new one.
- **The server of the SPIFFE Runtime Environment (SPIRE)** can also [sign with a key of its own](https://spiffe.io/docs/latest/deploying/configuring/), without another authority above it.
- **A second server** is the reason for intermediates later, one for each. [RFC-0004](../0004-server-on-kubernetes/workers.md#more-than-one-server) doesn't plan one yet.

### A certificate

- **The SPIFFE ID is its only URI.** It comes from the server's records. From the request, the server takes the public key and ignores the rest.
- **It can't sign other certificates.** The authority's own certificate also rules out another authority below it (path length 0).
- **It has both `serverAuth` and `clientAuth`,** so the format doesn't say whether it's for a server or a worker. Only [the ID does](tokens-and-routes.md#checks-of-a-certificate). The standard [recommends the extension](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md#44-extended-key-usage) with these two, and never allows only one of them there.
- **It's valid from ten minutes before its issue,** because a worker's clock can be behind the server's. The authority's certificate is valid from the day before, since no other one may start sooner.

### Certificates that the server knows

**The server lists each certificate of a worker until it ends.** An entry has the worker's ID, the serial number, and the SHA-256 of the public key. If a certificate on the worker API doesn't match an entry in all three, the server refuses it and raises an alarm. A serial number alone isn't enough, because a thief could copy it.

**The alarm has two possible causes.** Either somebody else has the authority's key, or the operator restored an older backup, and its list lacks the certificates that the server [issued since then](security.md#after-a-restore). The server refuses the certificate in both cases.

The list is one small table, and the server writes a row whenever it issues. Workloads' certificates aren't on it, because no service of the server accepts them.

### Changing the authority

In the first version, a new authority only helps [after a theft](security.md#after-a-stolen-authority-key). It replaces the token key too. Each worker then joins again.

**A planned change without that comes [later](changes-and-plan.md#later),** and has 10 years' time. The trust bundle then has the new certificate for 90 days before the server signs with it. A worker that was off for a month still comes back by itself. If it misses the whole 90 days, it joins again.

## The trust bundle

The bundle has the certificates of the authority that belong to a trust domain, as JSON in the SPIFFE format, with a sequence number that goes up with each change. Token keys aren't in it.

| Who | Gets it | Keeps it in |
| --- | --- | --- |
| Worker | In the pasted string, and then with each new certificate | Its folder |
| Supervisor | From its worker at the start, and then with each new token | Memory |
| Proxy | From its supervisor at the start, and then with its new tokens | Memory |
| Guest | In its boot files | A folder in memory |

A worker never accepts a bundle with a lower number than its own.

## Trust domain

**Each deployment has a trust domain of its own, and nobody renames it.** The name is part of each ID, so a new name would invalidate every ID.

- **The operator picks it before the first start,** such as `prod.example.com`. SPIFFE [advises](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE-ID.md#211-trust-domain-name-collisions) a name below a registered domain of yours.
- **Otherwise, the server makes one** from the deployment's ID, such as `01kd2y8m3zf5s9q7v4x6n0t1ab.afakt.internal`. The random part keeps two deployments apart.
- **The server keeps it in its database.** If the configuration has another name later, the server doesn't start.
- **It isn't an address.** The server's name in DNS can change without it.

An ID in one trust domain means nothing in another. A deployment refuses the workers of another one, even if somebody gave both the same name, because their keys differ.

### The names in a guest

`api.afakt.internal` and `llm.afakt.internal` are addresses for programs in a guest, and have nothing to do with the trust domain. They're the same in every deployment. The guest's DNS gives them a virtual address, the proxy answers there, and it connects to the server's real address. An internal name never goes through [the rule for private addresses](../../engineering/security/controls/public-addresses-only.md).

## The guest's files

On `main`, each boot gets two certificates that sign themselves, and the guest gets the key of one. These replace them:

| File in `/run/afakt/guestconn/` | Content |
| --- | --- |
| `authorities.pem` | The certificates in the trust bundle |
| `workload-id` | The ID that the host has to show, `spiffe://prod.example.com/workload/ID` |

- **They take the way of today's files.** The supervisor appends them to the initial file system that the machine boots from, and `init` copies them into a folder in memory that no container gets. The folder has 64 KiB, and the files take two pages of 4 KiB.
- **They're `PEM`, and not the bundle's JSON.** Its sequence number only helps with an update, and [a running guest gets none](#a-guest-and-a-new-authority). `PEM` also saves about 0.9 MiB in the guest's program.
- **None is a secret,** so they stay there. If the guest agent crashes, it can connect again. That answers an [open question](../../engineering/architecture/workloads/identity.md#open-questions).

### The guest's check

As today, the guest agent dials the host. It accepts only a certificate that one of these authorities signed and that has the ID in `workload-id`, and doesn't show one of its own, because it has no secret that proves its identity.

**It doesn't check whether the certificate has ended.** Until the supervisor sets it, the guest's clock is wrong, and that happens after the connection stands. With a clock three hours behind, the usual check of `go-spiffe` refuses a certificate that lasts an hour. Instead, the guest agent gives the library the certificate's own start as the time, with the option `x509svid.WithTime`.

That departs from the standard's [path validation](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md#51-path-validation), and doesn't cost anything here. An old certificate of this workload is only useful to somebody at the other end of this machine's virtual socket, and that's its own host. The host would also be the one to tell the guest the time.

### A guest and a new authority

**A running guest never gets a new bundle.** It needs the authority only when it dials, and that's at the boot, after a resume, or after a broken connection. If the authority has changed by then, the check fails, and the workload gets a new instance from its disks, with new files. In a planned change, only instances that are older than 90 days can meet that.

The guest's API doesn't need a route for it.
