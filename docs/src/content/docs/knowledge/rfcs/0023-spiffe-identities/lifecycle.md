---
type: RFC Page
title: Issuing and lifecycle
description: Step-by-step identity flows for worker enrollment, start claims, supervisor launch, guest boot, renewal, resume, restarts, and long laptop sleep.
x-afakt-id: 01mb43qh9xej18b4dtcfz0ebw2
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Issuing and lifecycle, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Issuing and lifecycle

Each stage below uses Transport Layer Security (TLS) 1.3 on the worker-server connection, supervisor-server connection, and proxy-server connection. Clients verify the server's X.509 [SVID](../../terms/svid.md) against the deployment trust bundle. Each private key stays inside the process that created it, with one exception: `afakt-workload` passes the workload's X.509-SVID key to its own confined `afakt-workload-proxy` child over their private pipe.

## Workload start overview

![The worker claims a reserved start on worker-api and receives the claim receipt, trust bundle, and initial workload-api JSON Web Token SVID. It starts afakt-workload and passes the token and bundle privately. The supervisor creates an X.509 key in memory, sends a certificate request to workload-api, and receives the signed X.509-SVID. It starts afakt-workload-proxy, hands over the X.509-SVID and key, writes the public bundle, workload ID, and host time into the boot archive, and boots the VM. The guest agent dials the virtual socket, verifies the proxy's X.509-SVID against the bundle and expected workload ID with no client certificate, and serves HTTP/2 back to the proxy.](./issuing.d2)

## 1. Worker joins the deployment

A worker enrolls once per machine with a short-lived, single-use join grant created on the server by an operator:

1. An operator runs a server command to create a one-time join grant bound to a worker name (valid for 10 minutes) and copies the grant token, server address, server SPIFFE ID, and initial trust bundle to the worker host.
2. `afakt-worker` generates an asymmetric enrollment key pair (ECDSA P-256) and stores the private key in the operating system's keychain (macOS Keychain, Linux secret service or root-owned sealed key file for headless workers, Windows Credential Manager).
3. `afakt-worker` connects to the server over TLS 1.3 (verifying the server's X.509-SVID against the initial trust bundle and expected server SPIFFE ID) and calls `POST /v1/enroll` on `worker-api.afakt.internal` with the join grant and its enrollment public key.
4. In one transaction, the server consumes the join grant and stores the enrollment public key for `worker_<id>`. It then returns the worker's SPIFFE ID, initial 15-minute `worker-api` JSON Web Token (JWT) SVID, and current trust bundle. A second join with the same grant fails.

### Getting and renewing `worker-api` tokens

Whenever `afakt-worker` starts, nears halfway through its 15-minute `worker-api` token, or wakes from sleep with an expired token, it calls `POST /v1/token` on `worker-api.afakt.internal`. The request sends a 60-second client assertion signed by its permanent enrollment key (`alg: ES256`, `sub: spiffe://<td-name>/worker/<worker-id>`, `aud: spiffe://worker-api.afakt.internal`, `jti`, `iat`, `exp`, and its current `run` number). The server checks the signature and confirms the worker is active. After checking the monotonic `run` epoch, it returns a fresh 15-minute `worker-api` JWT-SVID and current trust bundle.

Revoking the key on the server (or running `afakt worker remove`) stops future tokens at once.

## 2. Worker claims a start

1. `afakt-worker` receives a reservation in the answer to its `worker-api` report and prepares images and disks. It writes its claim intent to disk. Then it calls `POST /v1/starts/{id}/claim` with its `worker-api` JWT-SVID, current `run`, and `reservation` number.
2. The server verifies the worker's JWT-SVID and confirms the reservation belongs to that worker at its current `run` epoch. It marks the instance `claimed` and issues an initial 15-minute `workload-api` JWT-SVID (`sub: spiffe://<td-name>/workload/<workload-id>`, `aud: spiffe://workload-api.afakt.internal`, `instance: <number>`, and `worker_run: <run>`).
3. The server returns the `StartClaimReceipt` containing that token and the current trust bundle, with `Cache-Control: no-store`. Retries return the same receipt with a fresh bootstrap token. No token enters disk logs or Temporal.

## 3. Supervisor and proxy start

1. `afakt-worker` creates the workload folder and writes the control key and non-secret configuration. It launches `afakt-workload`. The worker passes the control key, initial `workload-api` JWT-SVID, and trust bundle over stdin or an inherited private pipe, never via arguments, environment variables, or disk files.
2. Next, `afakt-workload` generates an ECDSA P-256 private key in memory for the guest listener and sends a `PKCS#10` certificate request to `POST /v1/token` on `workload-api.afakt.internal`, authenticating with its `workload-api` JWT-SVID.
3. On the server, the handler checks the token and confirms the instance is `claimed` at the worker's current `run`. Ignoring any subject or Uniform Resource Identifier (URI) Subject Alternative Name (SAN) in the certificate request, it signs a 1-hour leaf X.509-SVID with URI SAN `spiffe://<td-name>/workload/<workload-id>` from its online intermediate CA and returns the chain (leaf plus intermediate) and current bundle.
4. `afakt-workload` starts `afakt-workload-proxy` (confined in its sandbox once RFC-0019's sandbox step arrives) and sends the X.509-SVID chain, its private key, and the trust bundle over the supervisor-proxy pipe. It clears its copy of that private key. The supervisor **never** sends its `workload-api` JWT-SVID to the proxy.
5. When the workload spec includes an `afaktAPI` credential entry or an `llmProfile`, `afakt-workload` fetches the initial 5-minute `api` or `llm` JWT-SVID from `POST /v1/token` (or on the proxy's first request) and hands only those audience-scoped tokens to the proxy over the pipe.

## 4. Guest boot and handshake

1. `afakt-workload` writes `bundle.json`, `workload-id`, and `host-time` into the appended `cpio` `initrd` (`guestconn.WriteInitrd`) and boots the virtual machine.
2. During boot, guest `init` mounts `/run/afakt` (`tmpfs`, 64 KiB, `0700`) and copies `/guestconn/` into it. `afakt-guest-agent` reads the three files and keeps them in place for crash recovery.
3. `afakt-guest-agent` dials the host over the virtual socket and runs a TLS 1.3 handshake (`ALPN: h2`, `SessionTicketsDisabled: true`, hybrid key exchange `X25519MLKEM768`). It verifies the proxy's X.509-SVID against `bundle.json` and `tlsconfig.AuthorizeID(workloadID)` using `x509svid.WithTime(hostTime + monotonicElapsed)`. It doesn't present a client certificate.
4. Once TLS completes, `afakt-guest-agent` serves HTTP/2 over that dialed connection. The proxy acts as the HTTP/2 client, sending `POST /v1/hello` and `syncClock` before opening `/v1/control`. That preserves the watchdog and startup order from the guest control design. Once the proxy accepts the session, the supervisor closes the listener port until a reconnect happens.
5. The supervisor and proxy never sign in to the guest's HTTP API: TLS already proved the host's identity to the guest, and the host trusts nothing the guest sends.

## 5. Renewal while running

Both credentials renew near halfway through their lifetimes with random jitter (at 40% to 60% of lifetime):

- **`workload-api` JWT-SVID (15 minutes):** `afakt-workload` calls `POST /v1/token` on `workload-api.afakt.internal` with its current token. The server checks that the instance is still `claimed`, not quarantined, not superseded by a higher instance number, and assigned to the worker's current `run`, then issues a fresh 15-minute token.
- **Workload X.509-SVID (1 hour):** `afakt-workload` creates a fresh ECDSA P-256 key pair in memory and sends a new certificate request to `POST /v1/token`. It then hands the new chain and key to `afakt-workload-proxy`, which atomically swaps its `x509svid.Source`. Existing guest HTTP/2 sessions continue without interruption (verified in Trial 3), and any later reconnect receives the new X.509-SVID.
- **`api` and `llm` JWT-SVIDs (5 minutes):** `afakt-workload` renews them when fewer than 90 seconds remain (or on demand when the proxy asks) and pushes the replacement to the proxy.

If a workload stops or enters quarantine, stopping never waits for an in-flight renewal. The server refuses further renewals for that instance at once.

## 6. Resume from saved memory

A suspended instance has neither a supervisor nor a proxy running, and saved memory excludes all tokens and credentials. Unlike today's design, saved memory omits the boot keys of the guest-proxy connection too, because the guest verifies the host with the public trust bundle and workload ID already in `/run/afakt/guestconn/` (only the workload's egress CA key remains in saved memory if containers keep trusting it).

1. The server reserves a slot on the worker holding the saved memory and marks the instance resuming with the same instance `number`.
2. `afakt-worker` claims the resume on `worker-api.afakt.internal` and receives a fresh `workload-api` JWT-SVID for the same workload ID and instance `number`.
3. The worker starts a fresh `afakt-workload` and `afakt-workload-proxy`, which fetch a fresh X.509-SVID with a certificate request and restore VM memory.
4. On thaw, `afakt-guest-agent` detects session loss and redials the virtual socket, verifying the new proxy's X.509-SVID against its kept `bundle.json` and `workload-id`. The proxy runs `syncClock` first, then pushes any newer bundle via `POST /v1/trust-bundle` and thaws the guest.
5. Because the guest's wall clock stood still while suspended, `afakt-guest-agent` faces the same clock skew on reconnect as on boot. [Threats and trade-offs](security.md#guest-clock-and-withtime) explains how `WithTime` and `CLOCK_BOOTTIME` handle that window.

## 7. Worker restarts

Running supervisors keep going when a worker restarts.

1. Live `afakt-workload` processes continue renewing directly at `workload-api.afakt.internal` while their 15-minute tokens remain valid.
2. The restarted `afakt-worker` increments its local `run` number and signs a fresh assertion with its permanent enrollment key to get a `worker-api` JWT-SVID (registering the new `run` on the server). After that, it scans workload folders.
3. For each live supervisor, the worker connects over the control socket with the control key and calls `Adopt` with its higher `run`. The supervisor records the new `run` on disk and refuses any older worker with a lower `run`.
4. During adoption, the worker calls `POST /v1/starts/{id}/reissue` on `worker-api.afakt.internal` with its new `run` and passes a fresh `workload-api` JWT-SVID (containing the new `worker_run`) to the supervisor over the control socket. Both the supervisor and the server now refuse any stale worker instance from before the crash.

## 8. Server restarts

1. `afakt-server` reloads its intermediate CA key, active JWT signing keys, and current bundle sequence from the secret store and database.
2. Running workloads keep serving containers, existing guest-proxy connections, and cached `api` and `llm` tokens until expiry. Requests that need the server retry with backoff.
3. Once the server answers again, supervisors resume renewals and `POST /v1/token` calls without restarting any workload.

## 9. Three-hour laptop sleep and wake

Consider the ordinary case. An agent runs `af`, then the laptop sleeps for three hours and wakes up.

1. During the three-hour sleep, every short-lived credential expires: the worker's 15-minute `worker-api` token and the supervisor's 15-minute `workload-api` token expire, along with the proxy's 5-minute `api` and `llm` tokens and 1-hour X.509-SVID.
2. On wake, the existing guest-proxy connection remains open (local sessions don't fail on silence alone), though the guest's wall clock may lag by three hours.
3. `afakt-worker` detects its expired token (by local clock or a `401` from `worker-api`) and signs a fresh assertion with its permanent enrollment key from the OS keychain. It gets a new 15-minute `worker-api` JWT-SVID with no person signing in.
4. `afakt-workload` sees its renewal fail with `401` (or detects expiry on wake) and asks `afakt-worker` over the control socket for a fresh bootstrap token (or receives one in advance when the worker detects wake).
5. `afakt-worker` calls `POST /v1/starts/{id}/reissue` on `worker-api.afakt.internal` with its fresh `worker-api` token, current `run`, and instance `number`. The server confirms the instance belongs to that worker and is still `claimed` (not stopped, expired, or quarantined), and returns a fresh 15-minute `workload-api` JWT-SVID and current trust bundle.
6. `afakt-workload` fetches a fresh 1-hour X.509-SVID (with a fresh key and certificate request) and fresh 5-minute `api` and `llm` JWT-SVIDs, and hands them to `afakt-workload-proxy`.
7. The proxy sends `syncClock` to `afakt-guest-agent` on wake so the guest's wall clock catches up. The next `af` command inside the workload then reaches `api.afakt.internal` with the fresh `api` JWT-SVID.
