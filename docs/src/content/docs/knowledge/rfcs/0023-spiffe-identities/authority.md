---
type: RFC Page
title: Authority, trust domain, and bundles
description: How the afakt server manages its certificate authority and token signing keys, how trust domains and internal names work, and how bundles get to running guests.
x-afakt-id: 01mb43qh9weyva2sxym25nz8va
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Authority and bundles, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Authority, trust domain, and bundles

## The server's authority

afakt runs its own issuing authority inside `afakt-server` with `go-spiffe` v2, following the [SPIFFE X.509-SVID](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/X509-SVID.md), [JSON Web Token (JWT) SVID](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md), and [Trust Domain and Bundle](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE_Trust_Domain_and_Bundle.md) specifications. External SPIFFE Runtime Environment (SPIRE) servers stay out of scope.

| Key material | Role | Algorithm | Lifetime | Stored in |
| --- | --- | --- | --- | --- |
| Root CA | Trust anchor published in the SPIFFE bundle (`use: x509-svid`, self-signed, `cA: true`, `keyCertSign`, Uniform Resource Identifier (URI) Subject Alternative Name (SAN) `spiffe://<td-name>`) | ECDSA P-256 | 5 years | Secret store port (offline or sealed backup). Public cert in database |
| Online intermediate CA | Signs server and workload X.509-SVID leaves (`cA: true`, `pathLenConstraint: 0`, `keyCertSign`) | ECDSA P-256 | 30 days (rotates at 15 days) | Secret store port. Loaded in server memory |
| JWT signing keys | Sign JWT [SVID](../../terms/svid.md) documents (`alg: ES256`, unique `kid`), published in bundle (`use: jwt-svid`) | ECDSA P-256 (`ES256`) | 7 days (rotates at 3 days) | Secret store port. Loaded in server memory |

- **Leaf X.509-SVID profile:** `cA: false`, `BasicConstraintsValid: true`, critical `KeyUsage: digitalSignature` (never `keyCertSign` or `cRLSign`), `ExtKeyUsage: serverAuth` and `clientAuth`, and one URI SAN for the SPIFFE ID. Server leaves also include any configured DNS SAN for standard Transport Layer Security (TLS) clients.
- **No external registration:** the authority serves only afakt's own server, workers, and instances. Other callers can't request an SVID.
- **Metadata in the database:** the server stores `spiffe_sequence` (a monotonic 64-bit integer) and active public keys in its database. It also records certificate serials and rotation times. Private keys remain behind the existing secret store port.

### Rotating keys and bundles

Key rotation uses four overlapping stages so active workloads don't fail validation. Short stages keep changes predictable.

1. **Stage.** Generate the new root certificate or JWT signing key (`kid`), add its public material to the trust bundle, and increment `spiffe_sequence`. Wait until live supervisors and guests have loaded the updated bundle (at least one renewal interval for roots, or twice the longest token lifetime for JWT keys).
2. **Switch.** Start signing new intermediates or JWT-SVIDs with the new key while still accepting the old key for verification.
3. **Drain.** Wait until all leaf certificates or tokens signed by the old key have expired, plus clock-skew leeway (at least 2 hours for X.509-SVIDs, 30 minutes for JWT-SVIDs).
4. **Retire.** Remove the old public material from the trust bundle, increment `spiffe_sequence`, and delete the old private key from active signing.

An intermediate CA rotation doesn't need a bundle change. The intermediate chains to the same root and travels in the TLS certificate chain beside each leaf.

## Trust domain

The [SPIFFE ID specification](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE-ID.md#211-trust-domain-name-collisions) recommends globally unique trust domain names and warns that colliding names prevent federation. An earlier afakt ruling chose one unique trust domain per deployment, never renamed. The base proposal instead uses `afakt.internal` in its examples.

| Property | Option A: unique per deployment (recommended) | Option B: fixed `afakt.internal` |
| --- | --- | --- |
| Trust domain name | Operator-chosen DNS name (such as `prod.example.com`), or generated `<id>.afakt.internal` for local and test installs | Always `afakt.internal` |
| Workload `sub` | `spiffe://<td-name>/workload/<workload-id>` | `spiffe://afakt.internal/workload/<workload-id>` |
| `worker-api` `aud` | `spiffe://<td-name>/service/worker-api` (or `spiffe://worker-api.afakt.internal`) | `spiffe://worker-api.afakt.internal` |
| `workload-api` `aud` | `spiffe://<td-name>/service/workload-api` (or `spiffe://workload-api.afakt.internal`) | `spiffe://workload-api.afakt.internal` |
| `api` `aud` | `spiffe://<td-name>/service/api` (or `spiffe://api.afakt.internal`) | `spiffe://api.afakt.internal` |
| `llm` `aud` | `spiffe://<td-name>/service/llm` (or `spiffe://llm.afakt.internal`) | `spiffe://llm.afakt.internal` |
| Isolation across deployments | Distinct IDs and distinct keys, supporting federation between SPIFFE bundles later | Identical ID strings. Only cryptographic keys separate two deployments |
| Operational effort | Generated once at server init and written to worker config at join | Zero configuration |

**Audience values:** the [JWT-SVID specification](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md#32-audience) lets `aud` be any site-specific string scoped to the receiving service, without requiring `aud` to sit under the deployment's trust domain. Under Option A, placing `aud` under `<td-name>` (`spiffe://<td-name>/service/workload-api`) makes even the audience unique per deployment. Keeping `spiffe://workload-api.afakt.internal` works with Option A too if the verifier validates tokens against its own deployment's bundle. Either way, `sub` always belongs to `<td-name>`.

**Recommendation:** use Option A with deployment-scoped audiences (`spiffe://<td-name>/service/<name>`), or fixed logical audiences (`spiffe://workload-api.afakt.internal`) if constant audience strings across deployments matter more. Later pages write `spiffe://workload-api.afakt.internal` and `spiffe://api.afakt.internal` to match the base proposal, and each maps onto Option A once Question 1 has an answer.

## Internal names and server verification

Each logical name below serves either as an API audience for host callers or as a synthetic destination inside the guest:

| Name | Resolves via DNS? | Who dials it | How the client connects and verifies the server |
| --- | --- | --- | --- |
| `worker-api.afakt.internal` | No | `afakt-worker` | Dials the server's configured network address (such as `https://afakt.example.com:8443` or local port) over TLS 1.3. Verifies the server's X.509-SVID against the deployment trust bundle and `AuthorizeID(serverID)` |
| `workload-api.afakt.internal` | No | `afakt-workload` | Same configured server address (passed by the worker at start). Verifies the server's X.509-SVID against the deployment trust bundle and `AuthorizeID(serverID)` |
| `api.afakt.internal` | Inside guest only | `af` and programs inside the VM | Guest DNS returns a virtual address from the proxy's internal table, bypassing the private-address deny list. The proxy intercepts TLS with the workload's per-boot CA and forwards to the server's real address with an `api` JWT-SVID |
| `llm.afakt.internal` | Inside guest only | Agent programs inside the VM | Same synthetic guest DNS table. The proxy intercepts TLS and forwards to the server's LLM gateway with an `llm` JWT-SVID |

Because `worker-api.afakt.internal` and `workload-api.afakt.internal` don't resolve on public DNS, workers and supervisors always dial the server's configured address. Those internal names serve two jobs: they act as distinct JWT audiences so tokens can't cross APIs, and they let a shared server listener route each API to its own handler.

## Delivering the bundle to the guest

### At boot: appended `initramfs` files

afakt already delivers per-boot files to the guest without touching any persistent disk. On `main`, `guestconn.WriteInitrd` in `internal/support/guestconn/bootfiles.go` copies the base `initrd` and appends a 4-byte-aligned uncompressed `newc` `cpio` archive under `guestconn/`. Each hypervisor driver passes that `Initrd` path directly to the Linux kernel:

- **macOS (`vz`):** `vz.WithInitrd(spec.Initrd)` in `internal/driver/macos/vz/configuration.go`.
- **Linux (`cloud-hypervisor`):** the `initrd` file in the VM's read-only image directory in `internal/driver/linux/cloudhypervisor/folder_linux.go`.
- **Windows (`hcs`):** `InitRdPath` in `internal/driver/windows/hcs/document_windows.go`.

During boot, `images/vm-base/init` mounts `/new/run/afakt` as a 64 KiB `tmpfs` (`mode=0700,nosuid,nodev,noexec`) and copies `/guestconn` into `/new/run/afakt/guestconn/`. Containers never mount `/run/afakt`.

This RFC replaces the current boot files (`host.der`, `client.pem`, `client.key`) with non-secret files in the same folder:

| File | Contents | Measured or typical size |
| --- | --- | --- |
| `/run/afakt/guestconn/bundle.json` | Current SPIFFE bundle JSON (`spiffebundle.Bundle.Marshal()`) | 750 bytes (1 ECDSA P-256 root). About 2.2 KiB during root rotation with 2 roots and 2 JWT keys. About 4 KiB even with 2 RSA-4096 roots |
| `/run/afakt/guestconn/workload-id` | Expected workload SPIFFE ID as plain UTF-8 text | About 68 bytes (up to 2048 bytes per SPIFFE-ID §2.3) |
| `/run/afakt/guestconn/host-time` | Host's Coordinated Universal Time (UTC) at VM launch in RFC 3339 with nanoseconds | About 30 bytes |

**64 KiB budget check.** Linux `tmpfs` allocates in 4 KiB pages (one page per small non-empty file). The files in `guestconn/`, the `sequence` file in `/run/afakt/`, directory entries, and one temporary file during an atomic bundle update take 5 to 6 pages (20 to 24 KiB, or 28 KiB if a bundle spans two pages), well inside the 64 KiB cap. Because none of these files is secret, `afakt-guest-agent` keeps them in `/run/afakt/guestconn/` instead of deleting them on first read, so a restarted guest agent under `s6` can reconnect without re-reading the `initrd`.

### While running and after resume

A root CA rotation can happen while a long-running workload is active or suspended:

- **Running supervisor:** every `POST /v1/token` answer includes the latest `spiffe_sequence` and an updated bundle when the sequence advances. The supervisor updates its in-memory trust bundle and pushes the new bundle to `afakt-workload-proxy` over the supervisor-proxy pipe.
- **Running guest:** when the proxy receives a bundle with a higher `spiffe_sequence`, it calls a new guest API route (`POST /v1/trust-bundle`) over the existing authenticated guest-proxy connection. `afakt-guest-agent` parses the bundle with `spiffebundle.Parse`, verifies that `spiffe_sequence` increased and that at least one X.509 authority remains, writes a temporary file in `/run/afakt/guestconn/`, and atomically renames it over `bundle.json`. It then swaps its in-memory `spiffebundle.Bundle` before replying `200`. Because root overlap lasts weeks, live guests receive the new root long before the old root retires.
- **Resumed guest (saved memory):** saved memory expires after 1 hour (`instances.md`), far shorter than root rotation overlap. On resume, the new supervisor's fresh X.509-SVID chains to a root the guest already trusts. Once the guest reconnects, the proxy runs `syncClock` and pushes any newer bundle via `POST /v1/trust-bundle`. If an emergency root revocation removed the guest's old root during suspension, the guest's TLS handshake fails, and the worker discards saved memory and boots a fresh instance from the frozen disks.
