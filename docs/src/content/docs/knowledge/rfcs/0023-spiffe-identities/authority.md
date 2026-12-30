---
type: RFC Page
title: Authority and trust domain
description: The keys of the afakt server's own authority and how they change, the name of the trust domain, and how a guest gets the trust bundle.
x-afakt-id: 01mb43qh9weyva2sxym25nz8va
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T19:45:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Authority, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Authority and trust domain

## The server's authority

The authority is a part of `afakt-server`, built with `go-spiffe` v2. It follows the SPIFFE standards for [certificates](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md), [tokens](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md), and [bundles](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE_Trust_Domain_and_Bundle.md). It serves only afakt's own server, workers, and workloads. Another program can't request an identity.

### Keys

Each key is for ECDSA with P-256.

| Key | Signs | Lasts | Place |
| --- | --- | --- | --- |
| Root | The intermediate | 5 years | Secret store |
| Intermediate | Certificates of the server, workers, and workloads | 30 days | Secret store, and the server's memory |
| Token key | Tokens (`ES256`) | 7 days | Secret store, and the server's memory |

The [secret store](../../engineering/architecture/secrets/stores.md) is the one that the server has for its other keys.

### A certificate

- **The SPIFFE ID is its only URI.** It comes from the server's records.
- **For signatures, and not for signing other certificates.** The standard requires both `serverAuth` and `clientAuth` in it, so the format doesn't say whether it's for a server or a worker. Only [the ID does](tokens-and-routes.md#checks-of-a-certificate).
- **It's valid from one minute before its issue,** because two clocks differ.

### Changing a key

1. **Add.** The server makes the new key and adds the public half to the trust bundle, which gets the next sequence number.
2. **Switch.** Once everybody has the new bundle, the server signs with the new key.
3. **Remove.** Once nothing signed by the old key still works, the old one leaves the bundle.

A new intermediate doesn't change the bundle, because a party sends the intermediate along with its own certificate.

## The trust bundle

The bundle is the list of public keys that belong to a trust domain, as JSON in the SPIFFE format, with a sequence number that goes up with each change.

| Who | Gets it | Keeps it in |
| --- | --- | --- |
| Worker | In the pasted string, and then with each new certificate | Its folder |
| Supervisor | From its worker at the start, and then with each new token | Memory |
| Guest | In its boot files, and later from the proxy | A folder in memory |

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

On `main`, each boot gets two certificates that sign themselves, and the guest gets the key of one. These files replace them:

| File in `/run/afakt/guestconn/` | Content |
| --- | --- |
| `bundle.json` | The trust bundle |
| `workload-id` | The ID that the host has to show, `spiffe://prod.example.com/workload/ID` |
| `host-time` | The host's time when it starts the virtual machine |

- **They take the way of today's files.** The supervisor appends them to the initial file system that the machine boots from, and `init` copies them into a folder in memory that no container gets. The folder has 64 KiB, and the files take less than half of that.
- **None is a secret,** so they stay there. If the guest agent crashes, it can connect again. That answers an [open question](../../engineering/architecture/workloads/identity.md#open-questions).

### The guest's check

As today, the guest agent dials the host. It accepts only a certificate that the bundle's authority signed and that has the ID in `workload-id`, and doesn't show one of its own.

**The guest's clock is the difficulty.** A supervisor sets it only after the connection stands, and by then the certificate must have passed. With a clock three hours behind, the usual check of `go-spiffe` refuses a certificate that lasts an hour. The guest agent checks for another time instead, with the library's option `x509svid.WithTime`: the time in `host-time`, and what has passed since on the kernel's own clock.

### A new bundle for a running guest

If the authority's root changes while a guest runs, the proxy sends the new bundle with `POST /v1/trust-bundle` on the guest's API. The guest agent takes it if the sequence number is higher, and writes it to `bundle.json`.
