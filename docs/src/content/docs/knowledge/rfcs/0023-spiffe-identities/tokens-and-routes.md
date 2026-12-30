---
type: RFC Page
title: Tokens, routes, and authorization
description: Claims, algorithms, lifetimes, caching, verification order, worker-api and workload-api routes, model requests, launch and agent lookup, and policy checks.
x-afakt-id: 01mb43qh9yf47bzdq2n9bf46be
generated:
  by: antigravity/gemini-neon
  at: "2026-12-30T18:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, agents]
sidebar: {label: Tokens and routes, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tokens, routes, and authorization

## Token format and claims

Every token is a compact-serialized JSON Web Token (JWT) [SVID](../../terms/svid.md) conforming to the [JWT-SVID specification](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md) and validated by `jwtsvid.ParseAndValidate` in `go-spiffe` v2.9.0.

- **Header:** `alg: ES256` (ECDSA P-256 with SHA-256), `typ: JWT`, and required `kid` naming the active signing key in the SPIFFE bundle. The verifier refuses any other header parameter.
- **Standard claims:**
  - `sub`: the caller's SPIFFE ID (`spiffe://<td-name>/worker/<worker-id>` or `spiffe://<td-name>/workload/<workload-id>`).
  - `aud`: a JSON array containing **one** audience string (enforced by afakt's verifier beside `jwtsvid.ParseAndValidate`).
  - `exp`: expiry time (Unix seconds).
  - `iat`: issued-at time (Unix seconds).
  - `jti`: unique random identifier for audit correlation.
- **Private collision-resistant claims:**
  - `https://afakt.internal/instance`: integer `number` of the workload's current instance (present on every workload token: `workload-api`, `api`, and `llm`). Fences off older boots so a late request from an ended instance never attaches to a new launch.
  - `https://afakt.internal/worker_run`: integer `run` epoch of the worker assigned to the instance (present on `worker-api` and `workload-api` tokens). Fences off a stale worker instance after restart or crash.

### Lifetimes and reuse

| Token audience | Who holds it | Lifetime | Renewal or caching rule |
| --- | --- | --- | --- |
| `spiffe://worker-api.afakt.internal` | `afakt-worker` | 15 minutes | Renew at 40% to 60% of lifetime using the permanent enrollment key |
| `spiffe://workload-api.afakt.internal` | `afakt-workload` only | 15 minutes | Renew at 40% to 60% of lifetime at `POST /v1/token`. Re-bootstrap through `afakt-worker` after sleep |
| `spiffe://api.afakt.internal` | `afakt-workload` caches and passes to `afakt-workload-proxy` | 5 minutes | Cached in memory and reused across `af` requests. Refresh when fewer than 90 seconds remain (or on first request after start) |
| `spiffe://llm.afakt.internal` | `afakt-workload` caches and passes to `afakt-workload-proxy` | 5 minutes | Same reuse and 90-second refresh threshold so bursts of model calls don't hit `POST /v1/token` per request |

Caching the 5-minute `api` and `llm` tokens keeps bursts of `af` commands and streaming model turns off the signing path while bounding exposure of a leaked token to at most 5 minutes, or to zero as soon as the instance ends or enters quarantine.

## Exact verification order on each API

Each API runs the same fast pre-check before touching cryptographic code:

1. **Transport and framing:** require Transport Layer Security (TLS) 1.3 (except in RFC-0019's initial Unix-socket step), reject missing `Authorization: Bearer <token>`, and verify compact `JWS` format (three base64url dot-separated segments, `ASCII` only, total length at most 4 KiB) **before** base64-decoding or verifying signatures.
2. **Cryptographic SVID validation:** run `jwtsvid.ParseAndValidate(token, bundleSource, []string{expectedAudience})` against the server's active JWT bundle. Confirm `len(svid.Audience) == 1` and `svid.Audience[0] == expectedAudience`.
3. **Subject path check:** verify `svid.ID` belongs to the server's trust domain and matches the required path pattern for this API (`/worker/<worker-id>` for `worker-api`, `/workload/<workload-id>` for `workload-api`, `api`, and `llm`).
4. **Private claims check:** extract and type-check `https://afakt.internal/instance` (positive integer) and, where required, `https://afakt.internal/worker_run` (positive integer).
5. **Live database state check:**
   - On `worker-api`: load the `workers` row for `worker_id` and confirm the worker is active with `worker_run` equal to its registered `run`.
   - On `workload-api`: load `workload_instances` for `(workload_id, instance)`, confirm its placement state is `claimed` (not `ended`, `Lost`, or `Quarantined`), confirm it's the workload's current instance number, and confirm the assigned worker's current `run` equals `worker_run`.
   - On `api` and `llm`: load `workload_instances` for `(workload_id, instance)`, confirm state is `claimed` (not `ended`, `Lost`, or `Quarantined`) and `number` is current.
6. **Launch and agent resolution (on `api` and `llm` only):** resolve the open launch and agent from the database (see [From token to agent](#from-token-to-agent)).
7. **Policy check (on `api` only):** run the narrowing policy chain across deployment limits and workload rules (see [Policies](#policies)).

## Token flow on guest requests

![A program in the guest sends an API call with the AFAKT_TOKEN placeholder to api.afakt.internal and a model call with its placeholder to llm.afakt.internal. Inside the host boundary, the sandboxed workload proxy strips guest credentials on API calls and attaches the API or LLM JWT-SVID before forwarding to the afakt server. The supervisor alone calls workload-api with its workload-api JWT-SVID to renew tokens and fetch credentials. Inside the server boundary, the API, LLM gateway, and workload-api read the database to check instance state, open launches, and policies.](./tokens.d2)

## Routes

### `worker-api.afakt.internal`

`api/worker/v1/index.yaml` on `main` already defines `POST /v1/starts/{id}/claim` (documented in [Workload scheduling](../../engineering/architecture/workloads/scheduling.md#from-the-reservation-to-the-start)), along with `/v1/worker-reports`, `/v1/starts/{id}/preparation`, `/v1/starts/{id}/refusal`, `/v1/starts/{id}/output`, `/v1/starts/{id}/outcome`, and `/v1/starts/{id}/end`. Rather than adding a duplicate `POST /v1/claims` route from the base proposal (which would violate afakt's rule against keeping two paths for the same operation), this RFC keeps `POST /v1/starts/{id}/claim` and extends its answer.

| Method and path | Auth | Request body | Response (`200`, `Cache-Control: no-store`) |
| --- | --- | --- | --- |
| `POST /v1/enroll` | One-time join grant in body | `{grant, publicKeyJWK, name}` | `{workerID, spiffeID, token, expiresAt, bundle}` |
| `POST /v1/token` | Client assertion JWT signed by enrollment key | `{assertion, run}` | `{token, expiresAt, bundle}` |
| `POST /v1/starts/{id}/claim` | `worker-api` JWT-SVID | Existing `StartClaimRequest` (`{id, run, reservation}`) | Existing `StartClaimAnswer` with `receipt.bootstrapToken`, `receipt.bootstrapTokenExpiresAt`, and `receipt.bundle` added |
| `POST /v1/starts/{id}/reissue` | `worker-api` JWT-SVID | `{run, instance}` | `{token, expiresAt, bundle}` (fresh `workload-api` JWT-SVID after sleep, resume, or worker adoption) |

Every existing route under `api/worker/v1` switches from trusting the `id` in the payload to requiring the `worker-api` JWT-SVID and confirming `sub` matches the worker ID.

### `workload-api.afakt.internal`

`api/workload/v1/index.yaml` on `main` has `GET /v1/starts/{id}/credentials`. This RFC adds `POST /v1/token` (matching the base proposal's single renewal and issuing route) and replaces query-parameter worker and claim auth on `GET /v1/starts/{id}/credentials` with the `workload-api` JWT-SVID.

| Method and path | Auth | Request body | Response (`200`, `Cache-Control: no-store`) |
| --- | --- | --- | --- |
| `POST /v1/token` | `workload-api` JWT-SVID | `{audience?: string, csrPEM?: string, bundleSequence?: uint64}` | `{token?: string, expiresAt?: string, x509ChainPEM?: [string], x509ExpiresAt?: string, bundle?: object}` |
| `GET /v1/starts/{id}/credentials` | `workload-api` JWT-SVID | None (server derives workload and instance from token) | Existing `Credentials` payload |

How `POST /v1/token` serves all three supervisor operations without extra endpoints:

- **Renew `workload-api` token:** send `{audience: "spiffe://workload-api.afakt.internal"}` (or empty `audience`, which defaults to renewing the caller's own `workload-api` token).
- **Issue or renew `api` or `llm` token:** send `{audience: "spiffe://api.afakt.internal"}` or `{audience: "spiffe://llm.afakt.internal"}`. The server checks that the workload spec grants `afaktAPI` (for `api`) or has an active `llmProfile` or bound launch (for `llm`) before issuing.
- **Sign or renew guest-listener X.509-SVID:** include `csrPEM` (`PKCS#10` `PEM`, either alongside a token renewal or by itself). The server verifies proof of possession on the certificate request and ignores all subject and Subject Alternative Name (SAN) fields inside it. It then stamps the Uniform Resource Identifier (URI) SAN `spiffe://<td-name>/workload/<workload-id>` from the verified token and returns `x509ChainPEM` (leaf followed by intermediate).
- **Bundle sync:** if the caller passes `bundleSequence` lower than the server's current `spiffe_sequence` (or omits it), the server includes `bundle` in the response.

## Model requests

The proxy also sends model requests to the server's LLM gateway (`llm.afakt.internal`, `POST /v1/llm/requests`). The options for authenticating those requests differ in how much access a compromised proxy gains:

- **Dedicated audience `spiffe://llm.afakt.internal` (recommended).** The supervisor requests a 5-minute `llm` JWT-SVID from `POST /v1/token` and gives it to the proxy. A compromised proxy can call only the LLM gateway with it, never `workload-api` (credential fetching and renewal) and never `api` (REST API actions).
- **Reuse `spiffe://workload-api.afakt.internal` (rejected).** Handing the `workload-api` token to the proxy breaks the two-process isolation of RFC-0019 because the proxy could request tokens for other audiences and read brokered secrets directly.
- **Reuse `spiffe://api.afakt.internal` (rejected).** A workload with an `llmProfile` but no `afaktAPI` entry shouldn't hold a token accepted by the REST API, and a workload with `afaktAPI` but no `llmProfile` shouldn't reach the LLM gateway.

On `POST /v1/llm/requests`, the outer `Authorization: Bearer <llm-jwt-svid>` replaces `main`'s unauthenticated `Afakt-Workload-Id` header. The guest's inner model request still contains only its inert placeholder, as [Network credentials](../../engineering/architecture/workloads/network-credentials.md#a-model-request) specifies.

## Credential entry and `af` placeholder

To call `api.afakt.internal`, a workload's spec must declare an entry in `credentials`:

```yaml
credentials:
  - name: afakt-api
    afaktAPI: {}
```

- **Empty object in YAML:** callers write `afaktAPI: {}` because the entry has no required settings. Leaving the value empty (`afaktAPI:`) parses as null in YAML, and schema validation refuses it.
- **Fixed destination:** `afaktAPI` applies only to `https://api.afakt.internal` on port 443. It can't target any external host.
- **Placeholder in `AFAKT_TOKEN`:** when `afaktAPI` is present, the supervisor generates an inert placeholder (such as `afakt_tok_` followed by 32 random alphanumeric characters) and puts it in `AFAKT_TOKEN` for the container. The placeholder never expires inside the guest, so harnesses and `af` never try to refresh it themselves.
- **Client and server format checks:** `af` validates `AFAKT_TOKEN` before opening a connection, failing fast if misconfigured. On `api.afakt.internal`, the proxy checks for the expected placeholder (once RFC-0019's placeholder-check step is active). It then strips the guest's `Authorization` header and cookies and writes `Authorization: Bearer <api-jwt-svid>`. The REST API server rejects any malformed `Authorization` token before decoding or verifying signatures.
- **Name comparison:** RFC-0009's existing kinds (`http`, `githubPersonalAccessToken`, `githubAppInstallationToken`, `gitSigning`, `gitPush`) name the target service or operation rather than a generic wire format. `afaktAPI` follows that pattern. The base proposal's `afaktJWT` names the token encoding instead, so Question 2 puts this choice to the operator.

## From token to agent

No token contains an agent ID or a launch ID. When a request reaches `api.afakt.internal` or `llm.afakt.internal`, the server resolves the acting principal from its own database records alone:

1. Extract `workload_id` from `svid.ID` and `instance_number` from `https://afakt.internal/instance`.
2. Query `workload_instances` for `(workload_id, instance_number)`. Refuse with `403` if missing, ended, quarantined, or superseded by a higher instance number.
3. Query `workloads` for `workload_id` and inspect `metadata.owner`:
   - **Agent workload (`owner` is a task or conversation):** query `agent_launches` for the open launch (`Queued` or `Running`) bound to that `instance_id`.
     - If found, the request acts as that launch and its durable `agent_id`, under the agent's fixed creation-time rights. Both `afakt.agent.id` and `afakt.agent_launch.id` go into audit and telemetry records.
     - If **no open launch** is bound to that instance (before binding or after the launch ends), refuse both `llm.afakt.internal` and `api.afakt.internal` requests with `403 launch-not-running`. That preserves the “one principal per boot” rule and keeps leftover processes from acting after a launch finishes. Supervisor-side port reports and telemetry travel on the supervisor-server connection (`workload-api.afakt.internal`), so they continue working after a launch ends.
   - **One-off workload (no `owner`):** no launch lookup runs. Model requests proceed under the workload's `llmProfile`, and `api.afakt.internal` requests proceed only if the workload spec declares `afaktAPI` and policies allow the operation.

## Policies

Without designing the policy language itself, `api.afakt.internal` checks policies in a strict narrowing chain where every applicable layer must allow the request:

1. **Authentication and state gate:** valid `api` JWT-SVID and active `claimed` instance, plus an open bound launch for agent workloads.
2. **Global deployment policies:** server-wide deny and allow ceilings that bound every workload and agent (for example, blocking worker administration, secret management, and mutations of other workloads).
3. **Agent fixed rights (agent workloads only):** the policy snapshot, grants, and project scope stored when the server created the agent. A later policy change can narrow these rights, and never widens them.
4. **Workload spec policies:** any per-workload restrictions declared in the workload's spec, further narrowing what `af` can call inside this workload.

Workload policies never apply to `workload-api.afakt.internal` or `worker-api.afakt.internal`. Those internal APIs check only verified SPIFFE ID, audience, instance ownership, and worker `run` epoch.
