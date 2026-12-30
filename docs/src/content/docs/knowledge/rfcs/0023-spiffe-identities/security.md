---
type: RFC Page
title: Threats and trade-offs
description: Proportional threat analysis for proxy compromise, stolen tokens, cross-API replay, rogue workers, guest processes, virtual socket encryption, and guest clock checks.
x-afakt-id: 01mb43qh9zfp7r22arrbjdk2s6
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Threats and trade-offs, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Threats and trade-offs

This analysis shares afakt's baseline trust assumption: [the operator's computer and user account count as trusted](../../engineering/security/assumptions/trusted-computers.md). Code inside the virtual machine is always untrusted.

## Threat matrix

| Threat | What the attacker accesses or tries | What limits the damage | Residual risk |
| --- | --- | --- | --- |
| **Compromised workload proxy** | Runs arbitrary code inside `afakt-workload-proxy` (in its sandbox once RFC-0019's sandbox lands). Can read the workload's X.509-SVID key, cached 5-minute `api` and `llm` JSON Web Token (JWT) [SVID](../../terms/svid.md) documents, and brokered site credentials | The proxy never receives the `workload-api` JWT-SVID, so it can't renew expired tokens, request new certificate signatures, or fetch other workloads' secrets. Stopping or quarantining the workload ends the proxy and marks the instance ended on the server, invalidating its `api` and `llm` tokens at once | For up to 5 minutes (or until quarantine or stop), the attacker can make `api` and `llm` calls within this workload's and launch's policies, matching the risk RFC-0019 accepts for brokered site credentials |
| **Stolen bearer token** | Copies a live `worker-api`, `workload-api`, `api`, or `llm` JWT-SVID (for example, via a memory leak or network misconfiguration) and replays it from another machine | Transport Layer Security (TLS) 1.3 protects every connection. Tokens live in memory only, never on disk, logs, or Temporal. Lifetimes are 5 minutes (`api` and `llm`) or 15 minutes (`worker-api` and `workload-api`), and each API checks live instance state (`claimed`, not quarantined, current instance number) on every request | Without a client certificate toward the server, a stolen token works from another host until expiry or instance end. A stolen `workload-api` token could also renew itself until the instance ends or `worker_run` advances. See [Bearer tokens versus proof of key](#bearer-tokens-versus-proof-of-key) |
| **Token sent to the wrong API** | Sends an `api` token to `workload-api` or `llm`, or a `workload-api` token to `api` or `worker-api` | Each token has a one-element `aud` array. Each API calls `jwtsvid.ParseAndValidate` with its one expected audience and rejects `len(aud) != 1`. `sub` path prefixes (`/worker/` versus `/workload/`) add a second check, and workload policies never apply to `workload-api` | None. Trial 4 confirmed cross-audience rejection with `go-spiffe` v2.9.0 |
| **Worker asks for another host's workload** | A compromised or stale worker calls `POST /v1/starts/{id}/claim` or `POST /v1/starts/{id}/reissue` for a workload assigned to another worker, or uses an old `run` epoch after restart | `worker-api` takes the caller's `worker_id` from `sub` in the verified `worker-api` JWT-SVID and verifies in one database transaction that the reservation or claimed instance belongs to that `worker_id` at its current `run` epoch | None across workers. A compromised worker can still impersonate workloads placed on itself, which is inherent to trusted-host placement |
| **Hostile program inside the guest** | Root inside the VM reads `/run/afakt/guestconn/`, `AFAKT_TOKEN`, and dials the virtual socket | None of the files in `/run/afakt/guestconn/` is secret (public bundle, workload ID, host time). `AFAKT_TOKEN` is an inert placeholder. No JWT-SVID, X.509 private key, or worker key ever enters the guest. The host trusts nothing the guest says and enforces all rights outside the VM | Dropping the guest client certificate removes in-guest caller separation on the virtual socket. See [What virtual socket TLS adds and drops](#what-virtual-socket-tls-adds-and-drops) |

## Bearer tokens versus proof of key

Today's draft requirement [`token-after-launch`](../../../../../requirements/server/token-after-launch.yaml) expects a launch token to fail if presented over another workload's client certificate. Removing client certificates on the supervisor-server connection and proxy-server connection changes that property plainly:

- **With plain bearer JWT-SVIDs (base proposal, recommended for the first build):** a stolen token isn't bound to a TLS connection or a local key. If an attacker extracts a `workload-api` token from memory, they can call `workload-api` from another machine and renew it until the instance ends or the worker restarts with a higher `run`. That keeps the server, proxy, and load-balancer design simple (standard HTTPS bearer auth) and matches the operator's proposal.
- **With proof of key on `workload-api` alone (optional hardening):** `afakt-workload` already generates an asymmetric key pair in memory. Binding the `workload-api` token to that key (either via mutual TLS with a short-lived X.509-SVID or a `cnf` key-thumbprint confirmation claim per RFC 7800) stops an attacker from replaying or renewing a stolen `workload-api` token from another host, while keeping `api.afakt.internal` and `llm.afakt.internal` as plain 5-minute bearer tokens.

Because the operator's computer and user account count as trusted (A1), and `afakt-workload` never reads guest bytes (RFC-0019), plain bearer JWT-SVIDs are a proportionate starting point. Question 3 puts plain bearer tokens versus proof of key on `workload-api` to the operator.

## What virtual socket TLS adds and drops

On a hypervisor virtual socket (`vsock`, `VZVirtioSocket`, or Hyper-V socket), only the VM's own host sits at the other end of the channel.

**What TLS 1.3 with the workload's X.509-SVID adds:**

- **Host authentication without guest secrets.** The guest verifies that the listener presents a valid X.509-SVID signed by the deployment's trust bundle for this workload's SPIFFE ID, using standard `go-spiffe` checks instead of bespoke self-signed 1970 to 9999 pinned certificates.
- **Uniform transport framing and defense in depth.** TLS 1.3 with Application-Layer Protocol Negotiation (`ALPN`) `h2` and `X25519MLKEM768` gives consistent framing across all three hypervisors and protects the stream against accidental cross-wiring or hypervisor socket bugs.
- **Clean guest-agent restarts.** Because `/run/afakt/guestconn/` contains only public files, `afakt-guest-agent` doesn't delete them on first read, resolving the open storage question from [Workload identity](../../engineering/architecture/workloads/identity.md#open-questions) when `s6` restarts a crashed guest agent.

**What it doesn't add:**

- **No defense against a compromised host.** The host starts the VM and controls the hypervisor and boot archive.
- **No client authentication.** Dropping the guest's own client certificate means the proxy can't verify whether `afakt-guest-agent` or another process inside the guest opened the socket.

**What can break by accident without a guest client certificate:** the VM is already the trust boundary (root inside a container or guest could read the old client key, and containers can reach `vsock`). The practical failure mode is accidental, not a new privilege escalation: a stray program inside the guest could dial the virtual socket at boot before `afakt-guest-agent` finishes `POST /v1/hello`, or during a reconnect window after a session drop. Existing controls limit that impact:

1. `afakt-guest-agent` connects during boot before any container starts, and the supervisor closes the listener port as soon as `hello` and `/v1/control` succeed.
2. During a reconnect window, the proxy requires `POST /v1/hello` with the guest's `boot_id` within 2 seconds and rejects invalid sessions. The 30-second watchdog remains the backstop.

## Guest clock and `WithTime`

Trial 2 with `go-spiffe` v2.9.0 demonstrated a concrete failure in the base proposal's Go snippet: `tlsconfig.TLSClientConfig` calls `x509svid.ParseAndVerify` without a time option, which checks certificate validity against the guest's `time.Now()`. When the guest's clock is 1 hour or 3 hours behind the host (at boot before `syncClock`, or on wake or resume after a laptop sleep or VM suspension), a 1-hour X.509-SVID fails the handshake with `certificate has expired or is not yet valid`.

`go-spiffe` v2.9.0 already exposes `x509svid.WithTime(now time.Time)` on `x509svid.Verify` and `x509svid.ParseAndVerify`. Using a 12-line custom `VerifyPeerCertificate` callback on the guest's `*tls.Config` solves this:

1. At boot, `afakt-workload` writes its Coordinated Universal Time (UTC) into `/run/afakt/guestconn/host-time`.
2. `afakt-guest-agent` reads `host-time` once and records the kernel's monotonic `CLOCK_BOOTTIME` alongside it.
3. On the initial handshake, `VerifyPeerCertificate` computes `checkTime = hostTime + (boottimeNow - boottimeAtRead)` and passes `x509svid.WithTime(checkTime)` to `x509svid.ParseAndVerify`, then runs `tlsconfig.AuthorizeID(workloadID)`.
4. Once `syncClock` runs after `hello` (and after every wake or resume), `afakt-guest-agent` sets the guest's wall clock and updates its reference timestamp.

**Security cost of `WithTime`:** the guest relies on the host's timestamp (`host-time` and `syncClock`) when checking whether the host's X.509-SVID is within its validity window. A compromised host could feed a stale timestamp to make the guest accept an expired X.509-SVID. Under afakt's threat model, that doesn't add any attacker capability, because the host already runs both the VM and the proxy and builds the `initrd`. The remaining engineering risk is an accidental clock freeze across suspension if `CLOCK_BOOTTIME` doesn't advance on one of the three hypervisors. A build-time trial on `vz`, `cloud-hypervisor`, and `hcs` must verify how `CLOCK_BOOTTIME` behaves across pause and sleep, falling back to updating `host-time` via `syncClock` on live connections and testing resume reconnects directly.
