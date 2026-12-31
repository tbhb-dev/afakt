---
type: RFC Page
title: Tokens and routes
description: The server's five services with their addresses, the audience and claims of a token, the checks in their order, each route of the worker API and the workload API, and how a request becomes an agent's.
x-afakt-id: 01mb43qh9yf47bzdq2n9bf46be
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
tags: [workloads, security, agents]
sidebar: {label: Tokens and routes, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tokens and routes

## Services and addresses

**Each service of the server has its own listener and port.** Whatever is in front of the server can then treat each one differently.

| Service | Callers | They show | Who ends the encryption | Key for its address |
| --- | --- | --- | --- | --- |
| Web UI | Browsers | [A session](../0022-passkeys-and-oauth/sessions.md) | The server, or an ingress gateway | `web_origin`, as today |
| REST API | `afakt` on another computer, and programs in a workload | A token | The server, or an ingress gateway | `server.api_origin`, as in RFC-0022 |
| Worker API | Workers | A certificate, [with exceptions](#the-proof-for-each-route) | **The server** | `server.worker_api_origin` |
| Workload API | Supervisors and proxies | A token | **The server** | `server.workload_api_origin` |
| Artifacts | Not designed yet | Not designed yet | | A key of its own, with its design |

- **Each address is a full one,** such as `https://worker-api.example.com:8443`. The server can't work one out from another, because the name may belong to something in front of it.
- **Whatever forwards the worker API or the workload API passes the encrypted bytes on.** If it ended the encryption, the server wouldn't see the worker's certificate, and the caller would see the wrong one. RFC-0004 [plans that already](../0004-server-on-kubernetes/workers.md#a-port-for-links) for a cluster.
- **On these two, the server shows its X.509-SVID.** The caller checks for the ID `spiffe://prod.example.com/server`, and not for the name in the address.
- **On the REST API, the certificate depends on who ends the encryption.** If the server does it without a certificate of its own for the name, it's the X.509-SVID. Otherwise, it's an ordinary certificate for the name in the address. The server knows which from its configuration, and says so with each token for the API. The proxy accepts only that one.

**For now, the worker gives a supervisor only the address of the workload API.** It's in the server's answers to the claim and to `reissue`, and the supervisor passes it on to its proxy. The one of the REST API comes with the step in which a workload first gets a token for it, because nothing reads it before.

A worker beside its server uses these addresses too, on the computer's own address `127.0.0.1`.

## Audiences

A token is for one service, which is its audience. The name is below the deployment's trust domain:

| Audience | Accepted by | Who has the token |
| --- | --- | --- |
| `spiffe://prod.example.com/service/worker-api` | The worker API. It takes a join token or a signed statement there | A joining worker |
| `spiffe://prod.example.com/service/workload-api` | The workload API, apart from the routes for models and signatures | The supervisor |
| `spiffe://prod.example.com/service/llm` | The route for models on the workload API | The proxy |
| `spiffe://prod.example.com/service/api` | The REST API | The proxy |
| `spiffe://prod.example.com/service/signing` | The route for signatures on the workload API | The proxy of an instance with a [`gitSigning`](../0009-credential-brokering/signing.md#gitsigning) entry |

- **The form is the same everywhere,** and code builds it in one place from the trust domain and the service. The standard [recommends](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md#32-audience) an audience for one service, and one per token.
- **The trust domain is in it,** so a token of one deployment has the wrong audience in another.
- **Model requests and signatures each have one of their own.** The proxy may not have the token for the workload API, which also gets the values of all credentials. With one for the REST API, a workload without an `afaktAPI` entry could call that. The token for signatures comes with `gitSigning`, and not in the first version.
- **No certificate and no token has a subject below `/service/`.** These names are only audiences.
- **Once the server has a resolver, [name lookups](../0019-workload-trust-boundary/processes.md#name-lookups) get an audience and a route of their own,** for the same reason as model requests.

## Claims

A token is a JSON Web Token (JWT) in the [JWT-SVID format](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md):

```json
{
  "sub": "spiffe://prod.example.com/workload/01kd2y8m3zf5s9q7v4x6n0t1ab",
  "aud": ["spiffe://prod.example.com/service/api"],
  "iat": 1798660800,
  "exp": 1798661100,
  "jti": "01kd2y9a7wq3e5r8t2y6u4i0pb",
  "https://afakt.internal/instance": 7
}
```

- **The header has only these fields:** `alg` with `ES256`, `typ` with `JWT`, and `kid`.
- **`https://afakt.internal/instance` is the number of the instance.** Each token of a workload has it, unlike the join token.
- **The token for the workload API also has `https://afakt.internal/vouched_at`,** the time when a worker last [vouched for the supervisor](lifecycle.md#renewal).
- **`jti` is for records only.** An audit record then refers to a token by a harmless number.
- **There's no launch and no agent in it.** [The server looks both up](#from-a-token-to-an-agent).

## Checks of a token

The order is the same in each service, with the cheap ones first.

1. **Form.** `Authorization` has `Bearer` and up to 4 KiB in three parts. In the token, the header has only the three fields, with the values from the [claims](#claims).
2. **Signature, expiry, and audience,** with `jwtsvid.ParseAndValidate` and this route's one audience.
3. **One audience.** `go-spiffe` also accepts a token with more than one, if the right one is among them. afakt doesn't.
4. **Subject.** `/worker-token/ID` at the join, and `/workload/ID` elsewhere. The ID has one part.

Because a join token has no instance, the subject decides about the next steps:

| Step | Token of a workload | Join token |
| --- | --- | --- |
| 5 | **Number of the instance,** a whole number from 1 up | **[Signed statement](joining.md#the-signed-statement)** in the body. Its signature is from the lasting key beside it. Its `sub` is this token's, and its `csr_sha256` fits the certificate request |
| 6 | **Record in the server,** for each request. There, the instance is this workload's newest. Its worker has claimed it, and it hasn't ended and isn't in quarantine | **Record of the token,** in the transaction of the join. Nobody has deleted it, or [used it with another lasting key](joining.md#a-token-works-once) |
| 7 | **Rights.** On the REST API, that's [the launch and the policies](#from-a-token-to-an-agent) | None |

Mistakes in steps 1 to 5 get 401, and failures in 6 or 7 get 403. For a join token, step 6 also gets 401. Each answer has the reason, and never quotes the token.

**The REST API takes two kinds of token.** One that starts with `afakt_at_` belongs to a [person](../0022-passkeys-and-oauth/oauth.md#checking-a-request), and the server looks it up. Any other has to pass the checks here. A token that fails one way doesn't get a try the other way.

## Checks of a certificate

| Who checks | Accepts only |
| --- | --- |
| Every caller of the worker API or the workload API | The ID `spiffe://prod.example.com/server` |
| Server, on the worker API | `spiffe://prod.example.com/worker/ID`, of a worker that nobody removed |
| Guest | The ID of its own workload |

**Nobody accepts every certificate of the trust domain.** The library offers that check as `AuthorizeMemberOf`, and afakt's code doesn't use it.

**The server checks at each request, and not only when a connection opens.** By then, the certificate may have ended, or somebody may have removed the worker. It also has to be one that [the server knows](authority.md#certificates-that-the-server-knows). In a [trial](changes-and-plan.md#trial-results), an open connection went on after its certificate had ended.

**The server gives out no session tickets,** which let a client resume an encrypted session. In the trial, the server then skipped its check of the certificate, because Go doesn't repeat it for a resumed session.

### The proof for each route

**A route takes only its own proof, and ignores any other.**

| Route | Proof |
| --- | --- |
| `POST /v1/join` | The join token in the header, together with the statement in the body |
| `POST /v1/token` on the worker API | The certificate, or a signed statement in the header. A request with a certificate and an `Authorization` header gets 401 |
| The rest of the worker API | The certificate |
| The workload API and the REST API | The token. The server never requests a certificate there |

On the worker API, a certificate that isn't a worker's fails on every route.

### Limits

A signature costs far more to check than a wrong form. These hold before the first signature, on the worker API and the workload API:

| Limit | Value |
| --- | --- |
| Time for the encrypted handshake | 5 seconds |
| Connections that haven't proven anything yet | 64 at a time |
| A token or a signed statement | 4 KiB |
| A part of the output, at `/v1/workload-instances/{id}/output` | 128 KiB, as on `main` |
| Any other body | 64 KiB. `main` has that for `/v1/worker-reports`, `/claim`, `/refusal`, `/outcome`, and `/end`, and the new routes get it too. Model requests keep [their own](../0019-workload-trust-boundary/attack-surface.md) |

Limits for each network address come [later](changes-and-plan.md#later). On one processor, the server in the trial checked thousands of tokens a second.

## Worker API

`main` has the routes below `/v1/starts/{id}/` and `/v1/worker-reports`, and each takes the worker's ID from the request. **From now on, the ID comes from the certificate,** the field goes, and the routes for one boot are below `/v1/workload-instances/{id}/`.

| Route | Does |
| --- | --- |
| `POST /v1/join` | [Joins a worker](joining.md#the-requests) |
| `POST /v1/token` | [Gives a new certificate](joining.md#renewal), with the trust bundle |
| `GET /v1/whoami` | Answers with the `Worker` of the certificate |
| `POST /v1/worker-reports` | As today |
| `POST /v1/workload-instances/{id}/claim` | As today. The answer also has a token for the workload API, the trust bundle, and [the address of the workload API](#services-and-addresses) |
| `POST /v1/workload-instances/{id}/reissue` | The same three with a new token, for an instance that this worker has claimed |
| The other routes below `/v1/workload-instances/{id}/` | As today, below the new path |

**The body of `POST /v1/join` has more than the [keys and the statement](joining.md#the-requests).** It has the worker's name and its version of afakt, and in `labels` its operating system, architecture, and hypervisor, because the server's record of a worker needs them.

**There's no route `POST /v1/claims`** beside `POST /v1/workload-instances/{id}/claim`, because `main` already claims one at a time, at `POST /v1/starts/{id}/claim`.

### Rights of a hostile worker

A worker whose computer somebody has taken over still has its certificate. For each route, this is the worst case:

| Route | It can | It can't |
| --- | --- | --- |
| `POST /v1/token` | Stay a worker until somebody removes it | Get another ID |
| `GET /v1/whoami` | See itself | See other workers |
| `POST /v1/worker-reports` | Claim to have much free room, and get more work. Hide what runs | Report for another worker, or change a label that a person set |
| `GET /v1/workload-instances/{id}/preparation` and `/input` | Read the spec and the files of its own instances | Read others |
| `POST /v1/workload-instances/{id}/claim` and `/refusal` | Take or refuse what's reserved for it | Take a claim from another worker. The reservation has the worker's ID |
| `POST /v1/workload-instances/{id}/output`, `/outcome`, and `/end` | Send false output and a false result for its own instances | Do that for others |
| `POST /v1/workload-instances/{id}/reissue` | Get tokens for its own instances, and with them their credentials | Get one for an instance that has ended, or that runs elsewhere |

- **An instance of another worker gets 404,** the same as one that doesn't exist. IDs contain a time and random text, so nobody learns of others by trying.
- **After a workload has moved,** the old worker's tokens have the number of an old instance, and fail at the next request.

### The run of a worker

Each start of the worker's program has a higher number, the run. It tells a new process from an old one of the same worker that hasn't ended yet. It isn't a proof.

- **Reports, claims, and `reissue` have the run,** as the first two do on `main`.
- **The server compares it with the run in the worker's row,** which the newest report has set. A lower one gets 409 with `RunSuperseded`. For a claim and `reissue`, that happens in the transaction that answers.
- **The supervisor compares it too.** It takes orders only from the highest run that it has seen.

A workload's token doesn't have the worker's run. Otherwise, each restart of a worker would end the tokens of all its running workloads. The number of the instance is enough, because an instance stays with the worker that claimed it.

## Workload API

| Route | Token for | Does |
| --- | --- | --- |
| `POST /v1/token` | `workload-api` | Gives a new token, a new certificate, or both |
| `GET /v1/workload-instances/{id}/credentials` | `workload-api` | The [values for the proxy](../0019-workload-trust-boundary/credentials.md#from-the-server-to-the-proxy). The worker's ID and claim leave the address |
| `POST /v1/llm/requests` | `llm` | Passes a model request to the [LLM gateway](../../engineering/architecture/workloads/network-credentials.md#a-model-request) |

The route for signatures comes with [`gitSigning`](../0009-credential-brokering/signing.md#gitsigning), and takes only the token for `signing`.

**The request for the credentials is the supervisor's long request.** It lasts as long as the instance runs, and brings the values and the server's orders.

- **The supervisor opens it again with each new token.** Each opening brings the whole set of values.
- **Each order has an ID.** The server keeps an order until the supervisor has acknowledged it, and the supervisor acts on a repeated one only once.

`POST /v1/token` takes a list of audiences and perhaps a certificate request:

```json
{"audiences": ["workload-api", "api", "llm"], "certificateRequest": "-----BEGIN CERTIFICATE REQUEST-----\n…"}
```

- **Each audience gets a token of its own.** `api` needs an `afaktAPI` entry in the workload's spec. `llm` needs a model account, and `signing` a `gitSigning` entry.
- **The certificate has the workload's ID,** from the token. The server takes only the public key from the request.
- **Each answer has the trust bundle** and has `Cache-Control: no-store`.

**An instance ID in an address that isn't the token's own gets 404,** the same as one that doesn't exist.

## A program in the workload

![A program in the guest sends requests for the API and for a model to the workload proxy, each with a placeholder. The supervisor gives the proxy a certificate, and tokens for the API and the models. The proxy replaces the placeholder, and sends requests to the server's REST API and model requests to its workload API. The supervisor requests new tokens from the workload API. The REST API and the workload API read the state of the instance from the server's database.](./tokens.d2)

A workload may call afakt's API if its spec has an entry for that in [`credentials`](../0009-credential-brokering/rules.md#one-kind-for-each-entry):

```yaml
credentials:
  - name: afakt
    afaktAPI: {}
```

- **The entry has no settings.** It covers `https://api.afakt.internal`, and no other address.
- **The programs find `AFAKT_TOKEN`** in the main container. That's a [placeholder](../0009-credential-brokering/rules.md#placeholders), `afakt_placeholder_` with random text. It never runs out, so nothing in the guest tries to renew it.
- **`af` checks its form** before it connects. A wrong setup fails at once that way.
- **The proxy removes `Authorization` and cookies** from the program's request and adds the token for the API. The server refuses a token of any other form before it decodes it.

Without the entry, `api.afakt.internal` fails, as today.

## From a token to an agent

The server finds out by itself who's behind a request:

1. The token gives the workload and the number of its instance.
2. The instance's record says whether an agent's launch is [bound](../../engineering/architecture/agents/execution.md#the-binding) to it.
3. With a launch, the request counts for that launch and its agent, with the [rights from the agent's creation](../../engineering/architecture/agents/identity.md#rights-fixed-at-creation).

| Workload | Before the launch is bound, or after its end | Otherwise |
| --- | --- | --- |
| An agent's | 403 with `LaunchNotRunning`, also for models | The launch's rights |
| One without an agent | Doesn't apply | Its own rights, from its spec |

An instance runs one launch at most. A late request with an old number can't take the next launch.

**A model request of a workload without an agent gets its secret without a launch.** From the token, the server knows the instance. It takes the LLM profile from the workload's spec, and the grant ends with the instance.

## Policies

Each layer can only take rights away:

1. **The route.** Each route of the REST API lists the kinds of caller that it takes, as in [RFC-0022](../0022-passkeys-and-oauth/oauth.md#checking-a-request). A route that doesn't list `workload` refuses one.
2. **The deployment's policies,** which apply to every workload.
3. **The agent's rights,** if there's an agent.
4. **The policies in the workload's spec.**

The worker API and the workload API have no policies. A caller there can only act on its own worker or its own instance.
