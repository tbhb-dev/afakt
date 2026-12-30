---
type: RFC
title: SPIFFE identities for workers, supervisors, and workloads
description: Proposes SPIFFE identities issued by afakt's own authority with go-spiffe, using token credentials toward the server and an X.509 certificate on the guest connection.
x-afakt-id: 01mb43qh9vfyc9k8rkgzwgq5bp
x-afakt-label: RFC-0023
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
tags: [workloads, security, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# SPIFFE identities for workers, supervisors, and workloads

## Summary

A workload needs two forms of identity. `afakt-workload` and `afakt-workload-proxy` prove to the server which workload and boot sent a request. Meanwhile, `afakt-guest-agent` verifies over the virtual machine socket that its host listener belongs to its own workload, and it does so without keeping any secret inside the guest.

This RFC proposes a [SPIFFE](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/SPIFFE-ID.md) identity system built into `afakt-server` with `go-spiffe` v2, replacing per-boot self-signed certificates on the guest-proxy connection and client certificates on connections to the server:

1. **One authority inside the server.** An offline or protected root signs an online intermediate for X.509 certificates. The server rotates asymmetric signing keys for JSON Web Token (JWT) [SVID](../../terms/svid.md) documents, so deployments don't need an external identity service.
2. **JWT-SVIDs toward the server.** Workers sign in to `worker-api.afakt.internal`, and supervisors sign in to `workload-api.afakt.internal`. The proxy adds short-lived, audience-scoped tokens to `api.afakt.internal` and `llm.afakt.internal`. Each workload token includes the instance number, which blocks an older boot from acting as a newer one.
3. **One X.509-SVID on the guest-proxy connection.** The supervisor creates a key in memory and sends a certificate request to `workload-api.afakt.internal`. It hands the signed X.509-SVID to the proxy. Inside `/run/afakt/guestconn`, the guest stores only the public trust bundle, its expected SPIFFE ID, and the host's boot time. The guest doesn't present a client certificate.
4. **Recovery across restarts and long sleep.** A worker stores a lasting enrollment key in the operating system's keychain. After a three-hour sleep, short-lived tokens expire. The worker signs in again with that key and gets fresh bootstrap tokens for running supervisors without any person signing in.
5. **The server derives the launch and the agent.** Tokens omit agent IDs and launch IDs. Each API checks the workload ID, instance number, and live database state, then resolves the open launch and checks policies.
6. **Lean start after RFC-0019.** RFC-0019's first version comes first with Unix sockets and no certificates. This RFC builds on it in ordered steps and deletes each replaced path in the same change.

**Everything here is a proposal.** afakt hasn't built any of it yet.

## Base proposal and adjustments

This RFC starts from the operator's nine-point proposal:

- A worker receives a workload's initial JWT-SVID (`aud` for `workload-api.afakt.internal`, `sub` for the workload's SPIFFE ID) when it claims a start on `worker-api.afakt.internal`, and passes it to `afakt-workload` in memory.
- The supervisor also keeps the server's trust bundle and an X.509-SVID whose Uniform Resource Identifier (URI) Subject Alternative Name (SAN) is the workload's SPIFFE ID, serving the HTTP/2 listener that the guest dials.
- The guest receives the trust bundle at boot. It verifies the listener with `spiffebundle.Parse`, `tlsconfig.TLSClientConfig`, and `tlsconfig.AuthorizeID`, and doesn't present a client certificate.
- The supervisor renews both credentials at `workload-api.afakt.internal/v1/token` while the guest-proxy connection continues uninterrupted.
- The supervisor calls the guest's API over that connection without signing in to the guest, and trusts nothing the guest reports.
- Calling `api.afakt.internal` from a workload requires a credential entry in the workload spec with a placeholder in `AFAKT_TOKEN`. `af` checks the token's format, and the server checks the format before decoding.
- For requests to `api.afakt.internal`, the supervisor requests a token with audience `api.afakt.internal` from `POST /v1/token`, and the proxy puts it in `Authorization`.
- The server checks the token, the workload's state, global policies, and the workload spec's policies.
- An agent doesn't get an identity of its own in a token because the server looks it up from the workload.

The table below lists each place where this RFC adjusts that proposal, with the details on the following pages and in [Questions for the operator](#questions-for-the-operator):

| Topic | Base proposal | This RFC proposes | Why |
| --- | --- | --- | --- |
| Split host processes | The supervisor serves the guest listener and adds tokens | The supervisor keeps the `workload-api` token and hands only the X.509-SVID and `api` or `llm` tokens to `afakt-workload-proxy` | RFC-0019 separates the process that parses hostile guest bytes from the supervisor. A compromised proxy can't renew or fetch other credentials |
| X.509 private key | The supervisor receives the X.509-SVID | The supervisor creates the key locally and sends a certificate request with its JWT-SVID | Private keys never cross the network |
| Guest clock check | `tlsconfig.TLSClientConfig` | Custom `VerifyPeerCertificate` calling `x509svid.ParseAndVerify` with `x509svid.WithTime` | A trial with `go-spiffe` v2.9.0 shows stock `TLSClientConfig` rejects 1-hour SVIDs whenever the guest clock lags behind. See [Threats and trade-offs](security.md#guest-clock-and-withtime) |
| Claim route | `POST /v1/claims` | Extend `main`'s `POST /v1/starts/{id}/claim` | That route already exists in `api/worker/v1`, avoiding duplicate paths |
| Credential kind name | `afaktJWT` | `afaktAPI: {}` | Matches RFC-0009's service-based names instead of naming the wire format |

## Parties and identities

The table lists each party's SPIFFE ID (with `<td-name>` for the trust domain), credentials, storage location, and lifetime. See [Authority and bundles](authority.md) for the trust domain trade-off and authority keys.

| Party | SPIFFE ID | Credentials | Stored in | Lifetime |
| --- | --- | --- | --- | --- |
| Server | `spiffe://<td-name>/server/<server-id>` | Server X.509-SVID, intermediate CA key, active JWT signing keys | Secret store port (keys) and memory (active certs) | X.509-SVID: 1 hour. Intermediate: 30 days. JWT key: 7 days |
| Worker | `spiffe://<td-name>/worker/<worker-id>` | Permanent enrollment key, `worker-api` JWT-SVID, trust bundle | Enrollment key in OS keychain. JWT-SVID and bundle in memory | Enrollment key: until revoked. JWT-SVID: 15 minutes |
| Supervisor (`afakt-workload`) | `spiffe://<td-name>/workload/<workload-id>` | `workload-api` JWT-SVID, trust bundle, cached `api` and `llm` JWT-SVIDs | Memory only | `workload-api` JWT-SVID: 15 minutes. `api` and `llm` JWT-SVID: 5 minutes |
| Workload proxy (`afakt-workload-proxy`) | Shares `spiffe://<td-name>/workload/<workload-id>` | Workload X.509-SVID and key, `api` and `llm` JWT-SVIDs, trust bundle | Memory only | X.509-SVID: 1 hour. `api` and `llm` JWT-SVID: 5 minutes |
| Guest (`afakt-guest-agent`) | None (unauthenticated client) | Public trust bundle, expected workload SPIFFE ID, host boot time | `/run/afakt/guestconn` (`tmpfs`, 64 KiB) | One boot (bundle updated in place on rotation) |

Sharing one SPIFFE ID between `afakt-workload` and `afakt-workload-proxy` removes the separate `/supervisor` path from [Workload identity](../../engineering/architecture/workloads/identity.md#identities). That separation remains sound because each API accepts one audience, `afakt-workload-proxy` never receives a `workload-api` token, and workload policies never grant access to `workload-api`.

## Pages

| Page | Covers |
| --- | --- |
| [Authority and bundles](authority.md) | Root, intermediate, and JWT signing keys, trust domain options, internal names, guest boot files, and live bundle rotation |
| [Issuing and lifecycle](lifecycle.md) | Flows for worker join, claim, supervisor start, boot, renewal, resume, restarts, and three-hour sleep |
| [Tokens and routes](tokens-and-routes.md) | Token claims, lifetimes, caching, verification order, `worker-api` and `workload-api` routes, model requests, launch lookup, and policies |
| [Threats and trade-offs](security.md) | Threat analysis, bearer versus key-bound tokens, virtual socket Transport Layer Security (TLS) value, dropping the guest cert, and `WithTime` cost |
| [Changes and build plan](changes-and-plan.md) | Replaced rulings, RFC-0019 and architecture updates, revised requirements, ordered build steps in RFC-0018's layout, and trial results |

## Questions for the operator

1. **One trust domain per deployment or fixed `afakt.internal`?** Recommendation: one unique trust domain per deployment. Local installs generate it once and never rename it. That follows the earlier ruling and SPIFFE guidance against colliding names. Fixed `afakt.internal` simplifies examples, but two deployments then share identical ID strings separated only by keys and can't federate. See [Authority and bundles](authority.md#trust-domain).
2. **Use `afaktAPI` or `afaktJWT` for the REST API credential kind?** Recommendation: `afaktAPI: {}`. RFC-0009 picks names from the target service (`http`, `githubPersonalAccessToken`, `gitPush`), not from the token encoding. `afaktAPI` remains accurate even if the wire format changes later.
3. **Keep `workload-api` as a plain bearer JWT-SVID or bind it to a supervisor key?** Recommendation: plain bearer JWT-SVID in the first build. That matches the proposal while enforcing instance and worker-run checks on every call. Accepting a stolen token from another host until expiry or instance end changes `token-after-launch`, so [Threats and trade-offs](security.md#bearer-tokens-versus-proof-of-key) also outlines a key-bound option for `workload-api` alone.
4. **Deliver standard SPIFFE Bundle JSON (`spiffebundle.Parse`) or `PEM` roots (`x509bundle.Parse`) to the guest?** Recommendation: standard SPIFFE Bundle JSON via `spiffebundle.Parse`. It matches the proposal and includes `spiffe_sequence` for monotonic live updates. In a static guest binary, `spiffebundle.Parse` adds 1.20 MiB stripped (1.72 MiB with symbols), compared with 288 KiB stripped for `x509bundle.Parse`.
5. **Give model requests their own audience (`llm.afakt.internal`) or reuse another audience?** Recommendation: a dedicated audience (`spiffe://llm.afakt.internal` or the deployment-scoped form) with a 5-minute token cached by the supervisor and passed to the proxy. Reusing `workload-api` exposes credential fetching to the proxy, and reusing `api` couples model traffic to REST API policies.
