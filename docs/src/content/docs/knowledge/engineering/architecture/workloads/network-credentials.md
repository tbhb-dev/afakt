---
type: Architecture
title: Network credentials
description: How a workload uses models, forges, and other services without holding a secret. Covers where each secret is, its type, who adds it to a request and for which profile, the LLM gateway as a workload sees it, and Git.
x-afakt-id: 01mag7aztkfs3sneqz0t0kskec
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 21}
x-afakt-paths:
  - internal/adapter/inbound/llmproxy/
  - internal/app/llmgateway/
  - internal/modules/models/
  - api/workloads/v1/schemas/WorkloadCredential.yaml
  - api/workloads/v1/schemas/GitHubPersonalAccessToken.yaml
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/no-credentials.yaml
    - ../../../../../../requirements/server/higher-cost-counts.yaml
    - ../../../../../../requirements/server/locked-credential-store.yaml
    - ../../../../../../requirements/server/other-accounts-refused.yaml
    - ../../../../../../requirements/server/replace-sign-in.yaml
    - ../../../../../../requirements/server/spending-limits.yaml
    - ../../../../../../requirements/server/stop-model-streams.yaml
    - ../../security/controls/credential-in-the-server.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network credentials

An agent needs a model, and most agents need code from a forge. Both require a secret, such as an API key. A program in a workload could print a secret or send it somewhere. An agent that reads a malicious file might do that. For that reason, the secret never enters the virtual machine.

**The guest sends its request without the real secret, and afakt adds it outside.** Even an attacker with full control of a guest doesn't find a secret there. They can still use the service through afakt until the launch ends, within its limits.

This design counts on the virtual machine as the boundary. Whatever the guest says about itself can take a right away, and never add one.

[Workload model](model.md) defines the terms. [Workload identity](identity.md) has the keys that afakt makes for its own connections.

## Place of each secret

| Secret | Stored in | Who adds it to a request | In the guest |
| --- | --- | --- | --- |
| For a model provider: a sign-in or an API key | Server | LLM gateway, in the server | Never. A placeholder |
| Forge token for reading | Server | Server (proposed) | Never |
| Forge token for writing | Server | Server, for the [push of a build](snapshots.md#the-build-workflow) | Never |
| Key for signing commits | Server | Server, when a maker signs its commits | Never |
| For reports about usage and cost | Server | Server, for its own reports | Never |
| For other services, later | Server | Server (proposed) | Never. A placeholder |
| For pulling private images: a GitHub packages token | Server | The server checks it with GitHub before storing it, and uses it on `POST /api/v1/image-pulls` on a Mac. No command or worker gets it. See [image pulls](container-images.md#sign-in-to-a-private-registry) | Never |
| For servers of the Model Context Protocol, later | Server | A gateway in the server | Never |
| Launch token | Supervisor's memory | Proxy (proposed) | Never |
| Certificate authority of the workload, a new one for each boot | Supervisor's memory, and during a suspension the encrypted file with the saved memory | Signs certificates | Its certificate, without the key |

- **The server keeps secrets in a store** behind an interface. The first one is the keychain of the operating system. LLM profiles and grants refer to a secret by its ID, and settings by its [name](../secrets/types.md#names-and-references). They don't say which store has it.
- **No process on the host of a workload has a provider's secret.** That includes the supervisor and the proxy.
- **Secrets are never in a log, an error message, or an audit record.**

### Types of secrets

Each secret has a [type](../secrets/types.md#types), such as `codex-login`. Each type has a [secret provider](../secrets/providers.md), whose Go code runs in `afakt server`, and not in a program of its own. [Secrets architecture](../secrets/index.md) covers how people create, list, rotate, and delete secrets.

## A model request

A **harness** is the program that talks to the model, such as Claude Code, Codex, or Antigravity (`agy`). Most have a setting for the address of the provider's API, and afakt points it to `llm.afakt.internal`. From there, the request goes to the **LLM gateway**, a part of the server that has the secrets. This page calls it the gateway from here on. afakt uses those settings so it doesn't have to change the harness.

![First, afakt-workload signs a certificate for afakt-workload-proxy. With a placeholder in it, the harness in the guest sends its request to the proxy. That passes on the same request with the launch token, over the supervisor-server connection that afakt-workload holds, to the gateway in the server. The gateway finds the launch and its LLM profile, and replaces the placeholder. The request with the secret goes to the model provider. The gateway passes the provider's answer on to the harness unchanged.](./network-credentials.d2)

| Step | What happens | Who |
| --- | --- | --- |
| 1 | Connect to `llm.afakt.internal`, port 443, like to any other site. See [Network egress](network-egress.md) | Harness |
| 2 | Recognize the name, and pass the connection to the proxy's **model endpoint**. No other port works on this name | Supervisor |
| 3 | End the encrypted session, with a certificate for this name | Proxy |
| 4 | Read the request's head and check it. The names in `CONNECT`, in the handshake, and in `Host` have to match | Proxy |
| 5 | Send one `POST /v1/llm/requests` over the [proxy-server connection](../../../terms/proxy-server-connection.md), with the harness's request as its body | Proxy |
| 6 | Find the workload and its instance from the [token for models](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences), the [LLM profile](#profiles) that the instance started with from the server's record of it, and the instance's open launch | Gateway |
| 7 | Write a record of the request. Without the record, the request fails | Gateway |
| 8 | Check the state of the secret and the spending limit, if the request has the placeholder | Gateway |
| 9 | Read the whole body, up to 32 MiB | Gateway |
| 10 | Replace the placeholder with the secret, and send the request to the provider | Gateway |
| 11 | Pass each part of the answer on at once, unchanged | Gateway |

**The harness's request doesn't say who it's from.** Step 6 uses the token and the server's own records. A copied placeholder or a forged header can't change the LLM profile.

**The harness's request is the body of another one,** which keeps their headers apart (proposed):

| | Outer request, on the connection | Inner request, in its body |
| --- | --- | --- |
| Written by | Proxy | Harness |
| `Authorization` | The token for models | Placeholder |
| Other headers | `X-Forwarded-Host` with the name that the harness connected to, and `traceparent` for telemetry | As the harness sent them, in the same order. Without `Expect` and headers for the connection itself |
| Format | HTTP/2 | [`message/http`](https://www.rfc-editor.org/rfc/rfc9112#section-10.1) |

**`afakt-server-next` takes this request on its [workload API](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#workload-api).** The token gives the workload, and the record of its instance gives the LLM profile. It doesn't look up a launch yet. `afakt-workload-proxy-next` sends the request there, over its link to the server. `afakt-workload-next` gets the token for these requests with its own token, and gives the proxy that one alone. The programs in use today send the request over [`link.sock`](#in-the-first-iteration).

**Only the outer `X-Forwarded-Host` counts.** The proxy always writes it itself, from the name that it has checked. A harness can put a header with the same name into its own request. That one is part of the inner request, where the gateway doesn't look for it.

For other internal names, the proxy removes credentials from the guest's request, as [Workload identity](identity.md) describes. Here, the gateway needs to see the placeholder. It treats it as nothing more than that.

### Profiles

The gateway knows six **LLM providers**. Unlike a secret provider, an LLM provider sets where requests go and in which form. Each accepts secrets of one type:

| Provider | Secret's type | Goes to | Field in the request |
| --- | --- | --- | --- |
| `claude-code` | `claude-code-oauth-token` | `api.anthropic.com` | `Authorization: Bearer` |
| `codex` | `codex-login` | `chatgpt.com` | `Authorization: Bearer`, `ChatGPT-Account-Id` |
| `agy` | `agy-login` | `daily-cloudcode-pa.googleapis.com`, and `www.googleapis.com` for `/oauth2/v2/userinfo` | `Authorization: Bearer` |
| `anthropic-api` | `anthropic-api-key` | `api.anthropic.com` | `x-api-key` |
| `openai-api` | `openai-api-key` | `api.openai.com` | `Authorization: Bearer` |
| `gemini-api` | `gemini-api-key` | `generativelanguage.googleapis.com` | `x-goog-api-key`, or `key` in the query |

**An LLM profile pairs an LLM provider with a secret,** and has a name such as `claude-code:primary` or `codex:primary`. A second sign-in for the same provider gets another profile, such as `claude-code:secondary`. A one-off workload has its own in `llmProfile`. For a task or conversation, [the server picks one](../agents/tasks-and-conversations.md#llm-profiles) from the agent's `llmProfiles` for each instance. You find it in the instance's `status.llmProfile`, and it doesn't change until the launch ends (proposed).

With `agy`, the gateway compares the raw request path before the first `?` and leaves encodings and dot segments untouched. Only `/oauth2/v2/userinfo` goes to `www.googleapis.com`. Every other path goes to `daily-cloudcode-pa.googleapis.com`. Guests don't choose either host, and idle connections serve one host alone.

- **A new version of the secret,** or a profile that somebody points to another secret, applies from the next request. The launch doesn't restart.
- **To stop every profile,** end the server. [Stop all model use at once](../../../../manual/guides/workloads/stop-model-use.md) has the steps.

### Settings in the guest

| Harness | Settings |
| --- | --- |
| Claude Code | `ANTHROPIC_BASE_URL=https://llm.afakt.internal`. A placeholder in `CLAUDE_CODE_OAUTH_TOKEN`, or in `ANTHROPIC_API_KEY` for an API key |
| Codex with a sign-in | In `config.toml`: `openai_base_url` with the path `/backend-api/codex`, `chatgpt_base_url` with `/backend-api`, and `cli_auth_credentials_store = "file"`. An `auth.json` with placeholders, as described after this table |
| Codex with an API key | `openai_base_url` with the path `/v1`, and the placeholder stored with `codex login --with-api-key` |
| Antigravity (`agy`) | `CLOUD_CODE_URL=https://llm.afakt.internal`, `USER_INFO_OVERRIDE_URL=https://llm.afakt.internal/oauth2/v2/userinfo`, and `AGY_CA_CERT=/.afakt/ca/afakt.pem`. The first two are undocumented |
| Gemini's command-line tool, which no image of afakt has yet | `GOOGLE_GEMINI_BASE_URL=https://llm.afakt.internal`, and a placeholder in `GEMINI_API_KEY` |

- **For a sign-in, the placeholder is a constant.** It says nothing about the account.
- **Codex gets an inert sign-in file.** Its `auth.json` has `auth_mode: "chatgpt"`, a `last_refresh` in the year 2099, and placeholder tokens. It omits `tokens.account_id` so Codex can start a turn without choosing an account from the workspace list. The gateway adds the account header from the server's sign-in.
- **For an API key, each launch gets its own.** The gateway puts the key in place of that one only. It passes any other value on unchanged, and the provider refuses it.

**The harness has to trust the certificate** of the model endpoint. [Certificates for the proxy](#certificates-for-the-proxy) describes that.

**For `agy`, the gateway picks between two fixed hosts by path** (proposed). Requests to `/oauth2/v2/userinfo` go to `www.googleapis.com`, and every other path goes to `daily-cloudcode-pa.googleapis.com`. Both hosts get the real token in place of the placeholder, kept connections aren't shared between them, and Google's answer comes back unchanged.

**The supervisor handles token requests for `agy` profiles.** It answers `POST /token` on `oauth2.googleapis.com:443` with the placeholder and a 3600-second expiry. It discards the form body without logging its fields. The connection ends in the supervisor.

**The gateway isn't the only connection to a provider.** With open rules, a harness can also connect to the provider's hosts directly. In a test, Codex did so in 2 of 25 launches. It has only a placeholder there, and that doesn't open anything. A [rule](network-policies.md) can forbid such hosts.

### Every request passes

**The gateway has no list of routes.** Any method and any path of a harness go to the fixed host or hosts of its LLM provider, as the harness wrote them.

- **If `Authorization` has the placeholder,** the token takes its place. A second such header gets it too, and the provider decides about that.
- **A request without the placeholder** passes unchanged and never gets the token, even with another credential in it. It doesn't need the secret, so a locked store doesn't stop it.
- **The provider answers whatever it can.** For that reason, the gateway leaves paths, `anthropic-beta`, and the number of credentials unchecked, and refuses only what it can't read or send on. [Errors](#errors) lists that.
- **The gateway never connects to another host.** A redirect goes back to the harness, and the gateway doesn't follow it. That way, the token doesn't go anywhere else.
- **Before a harness counts as supported,** somebody records a session with it. The session includes a change of the model, turns with tools, and a long conversation.

### Changes to a request

**Only the credential changes,** and what HTTP needs for each connection. The body goes to the provider byte for byte, and the headers keep their order and case. `Host` gets the provider's name. Headers about one connection, such as `Connection`, end at the gateway, and a body in chunks gets a `Content-Length`. The gateway has its own small client for HTTP/1.1, because the one in Go's standard library sorts headers. It doesn't imitate another program's way of encrypting.

- **It never asks a provider for anything by itself.** The exception is reading reports about usage. A [check of a secret](../secrets/providers.md#checks) is the work of the secrets service, and doesn't go through the gateway.
- **Launches never share a connection to a provider,** so that an error can't mix up their answers.

### The answer

**The body of a model's answer goes to the harness byte for byte,** and each part as soon as it arrives. Errors, redirects, and cookies pass unchanged too. The harness doesn't get trailers, interim answers such as `103`, the headers about one connection, or an `Afakt-Llm-Gateway-Error` header, which only afakt may set. Header names can arrive in another order and case.

- **Compression works as usual.** `Accept-Encoding` goes to the provider as the harness sent it. The answer comes back with its `Content-Encoding`, and nothing on the way unpacks or packs it.
- **afakt doesn't search an answer for secrets.** If a provider quotes the secret in one, the harness gets it.

### Limits

| What | Limit |
| --- | --- |
| Connections to the model endpoint | 16 for each workload, and 16 new ones per second. One more closes at once |
| Model requests at a time | 16 for each launch |
| New requests on the supervisor-server connection | 32 per second, with bursts of 16 |
| Encrypted handshake | 10 seconds |
| Head of a request | 64 KiB, within 10 seconds |
| Body of a request | 32 MiB. 128 MiB at a time for each workload, and 512 MiB for the server |
| Upload | 30 seconds without progress, or 5 minutes in total |
| Supervisor-server connection without a frame from the server | Send an HTTP/2 ping after 15 seconds |
| Supervisor-server connection read without progress | 30 seconds |
| Supervisor-server connection write without progress | 30 seconds, including the connection preface |
| Complete provider response head | 4 minutes and 45 seconds from arrival at the gateway, including preparation |
| Gap in the answer, or a harness that stops reading | 5 minutes |
| Idle connection of a harness | 60 seconds |
| End of a launch or an instance | Its open requests end within 1 second |

An answer that keeps making progress can last for the rest of the launch, unless the caller leaves sooner.

Pending requests on a [frozen server connection](../../faults/server-hangs.md) fail together after about 30 seconds without incoming bytes or after a write stalls for 30 seconds. A later attempt can open a new connection and has its own timeout. An answer in progress ends incomplete.

**The model endpoint speaks HTTP/1.1 only,** with one request at a time on a connection:

- **It's strict about the head.** It refuses folded lines, a carriage return or line feed on its own, a space before a colon, control characters, and a request with two lengths. `chunked` is the only transfer coding. Otherwise, an attacker could use a head that the proxy and the provider read differently.
- **It answers `Expect: 100-continue` itself.**
- **An error can come before the upload is complete.** The endpoint then stops reading, answers with `Connection: close`, and closes.
- **If a harness gives up,** the request to the provider ends too.
- **A broken answer never looks complete.** The endpoint leaves out the last chunk, which the harness treats as a network error.

### Errors

An error from afakt has the format of the provider's own errors, so that the harness shows its text. The text starts with `afakt LLM gateway:`, and never contains a secret. The header `Afakt-Llm-Gateway-Error` has the code.

| Status and code | Reason |
| --- | --- |
| 400 `invalid-request`, `ambiguous-authority` | The head has a mistake, or the names don't match |
| 402 `profile-out-of-credit`, `spend-cap-reached`, `provider-cap-reached` | The provider or afakt stopped the spending |
| 403 `launch-not-running` | The workload has no launch that's still open |
| 403 `profile-invalid`, `profile-not-found` | The LLM profile's name has a wrong format, or no profile has it |
| 403 `provider-unsupported` | The gateway can't send requests for this LLM provider yet |
| 403 `secret-needs-rotation` | The secret expired, or the provider revoked it |
| 403 `secret-missing` | The secret store doesn't have the secret's value |
| 403 `secret-not-found` | Somebody deleted the secret |
| 403 `sign-in-not-renewed` | afakt couldn't get a usable access token when it tried to renew an `agy` or Codex sign-in |
| 403 `model-not-allowed` | The model isn't on the harness's list (proposed) |
| 401 `token-invalid` | The request lacks one token for models that the server accepts now, or has two |
| 403 `instance-not-current` | Its instance has ended, a newer one has its place, or no worker holds it |
| 403 `profile-missing` | An instance that started without an LLM profile |
| 404 `route-not-allowed` | The local token endpoint received a method or path other than `POST /token` |
| 408 `head-timeout`, `upload-timeout` | The head or the body was too slow |
| 408 `request-timeout` | The local token endpoint timed out reading the body, or the gateway ran out of time reading the request or preparing to contact the provider |
| 413 `request-too-large`, 431 `head-too-large` | Too large |
| 426 `upgrade-refused` | The harness asked for a WebSocket. Codex goes on without one |
| 502 `upstream-unreachable` | No connection to the provider, or an answer that the gateway can't read. afakt also refuses some addresses and certificates |
| 503 `launch-busy`, `llm-gateway-busy` | Over a limit. `Retry-After: 1` says when to try again |
| 503 `record-unavailable` | The gateway can't write its record |
| 503 `server-unavailable` | The model endpoint can't connect to the server. The message gives the command to start it, `afakt server start`, or to restart it if it's running |
| 503 `secret-store-locked`, `secret-store-unanswered`, `secret-store-denied`, `secret-store-unavailable` | In this order: a person has to open the secret store. The store didn't answer in time, such as while its prompt waits for a person. The store refused access. afakt can't get the secret for another reason |
| 503 `database-unavailable` | afakt can't read the LLM profile or the secret's record from its database |
| 503 `audit-unavailable` | afakt can't write to its audit log |
| 503 `tool-missing` (proposed) | A renewal needs the vendor's tool, and it's missing |
| 504 `upstream-timeout` | The gateway began forwarding and timed out before it had a complete provider response head |
| 504 `server-hung` | The supervisor's connection stopped responding before the response head |

`profile-out-of-credit` is a proposal. A problem with the LLM profile or its secret gets a `403`. A `401` with the header `Afakt-Llm-Gateway-Error` comes from afakt, and every other `401` from the provider. After one of afakt's own, the proxy gets new tokens, [without showing it to the program](../../../rfcs/0023-spiffe-identities/lifecycle.md#restarts) (planned). Answers about the instance, the LLM profile, and its secret have `X-Should-Retry: false`, which ends the agent's turn. Answers about the secret store, the database, and the audit log have `Retry-After: 5` instead, because those can come back by themselves.

When an error comes from the provider, the gateway passes it on unchanged. That includes a `401`. If the request had the secret, the log has the reason `secret-refused` for it.

## Broken secrets

A guest can provoke a `401` from a provider with a strange request. One refused request isn't enough to call a secret broken.

The harness gets the provider's `401`. The LLM profile keeps its state, with the reason `secret-refused` until the provider accepts a request with the secret again or the profile gets another one. The server then [checks the stored value](../secrets/rotation.md#refused-requests). If the vendor refuses the value, the secret gets the state `needs-rotation`. New launches that need this account wait in the queue (proposed). One alarm for the account tells the operator, who has to [rotate the secret](../secrets/rotation.md#rotation-by-a-person) or sign in again. After that, the launches start. For an API key without credit, the operator adds credit instead.

**During a renewal,** requests go on with the current version of the sign-in while it's valid. Otherwise, they wait for up to 60 seconds. [Rotation and versions](../secrets/rotation.md#sign-ins-that-change-in-use) describes how the server renews a sign-in, and what it does [after a crash](../secrets/rotation.md#after-a-crash).

**A usage limit isn't an error of the secret.** When a provider refuses a request for that reason, the gateway remembers the time of the reset. New launches with this LLM profile wait in the queue until then (proposed), and so do those with another profile that uses the same secret. A task or conversation whose agent has another account [can go on with that one](../agents/execution.md#an-account-at-its-limit). Only answers from the provider count here. The harness's own text about a limit doesn't, because an agent could write it.

## Spending

With an API key, each request costs money. The gateway adds up the cost from the numbers in each answer and a price list. An operator can set limits for a key and for a provider. They cover a calendar month in Coordinated Universal Time (UTC).

- **The gateway checks before each request.** Requests that are already running finish, so the sum can go over the limit by one answer for each of them.
- **The sum is an estimate.** With a separate secret for usage reports, the server reads the provider's own numbers every hour. The higher of the two counts.
- **Sign-ins don't have a sum.** Their providers limit them by time window.

## Git

A workload whose workspace has a repository reads it from a forge. For a private one, that needs a token. The **forge proxy** is the part of afakt that adds it.

**The guest runs plain Git without a token.** The token for a request comes from an entry of [`credentials`](../../../rfcs/0009-credential-brokering/rules.md), which has the secret's name, the site, and what a program may do there. For each host and port with an entry, the proxy ends the encrypted session, as for a model. It then sends a matching request to the server, which adds the token (proposed). A request that matches no entry [goes on without the token](../../../rfcs/0009-credential-brokering/requests.md#a-request-that-doesnt-match).

- **An entry allows its requests as long as the instance has it,** whoever in the workload makes them. With an entry for a private repository, every program of the workload can read it and [send it anywhere that the network allows](../../../rfcs/0009-credential-brokering/security.md#limits-of-the-protection).
- **The kinds for GitHub only read,** and only with Git, for the repositories in the entry's list. The list comes from the entry, and not from the request. [Kinds for GitHub](../../../rfcs/0009-credential-brokering/rules.md#kinds-for-github) has the addresses.
- **It only works over HTTPS.** Git over SSH would need a proxy of its own.
- **A build pushes from a workload of its own.** The maker commits, and a [workload from its snapshot](snapshots.md#the-build-workflow) pushes that one commit, with a [`gitPush`](../../../rfcs/0009-credential-brokering/signing.md#gitpush) entry.
- **A [`folder` workspace](../workspaces/volume.md#folder) doesn't need a token.** The server reads the commit from the repository on disk.
- **The [rules for the network](network-policies.md) and the audit log** apply to these requests too.

## Other services

An entry of the kind `http` in the workload's `credentials` does this for any other service, such as a package registry or a private image registry (proposed). [RFC-0009](../../../rfcs/0009-credential-brokering/index.md) has its rules. The proxy adds the secret to each request that matches the entry's host, method, and path, whichever program sends it. Programs don't need a placeholder for that. Other requests go on without the secret.

## Certificates for the proxy

To read a request, the proxy has to be the other end of the encrypted session. The guest must trust it for that.

1. The supervisor makes a certificate authority for each boot of a workload. Its key stays in the supervisor's memory, and is gone when the virtual machine stops. A [suspension](instances.md#idle-conversations) is the exception. The key then goes into the encrypted file with the saved memory, and nowhere else. The new supervisor reads it once, and the worker deletes the file.
2. Its certificate goes to the guest in [`container.create`](vm-control-api.md#containers), and not in the boot files. Both ends refuse anything but the one certificate, so the key can't go with it. In the container, it's a file on the scratch disk, which is new for each boot. [Container images](container-images.md#certificates) has the details.
3. When the proxy needs a certificate for a name, it asks the supervisor, which signs one for this name and a short time. The proxy never gets the authority's key.

- **The authority only works for a list of names** (proposed). It has the internal names and the [hosts of the entries](../../../rfcs/0009-credential-brokering/requests.md#decrypted-connections), as well as names with `inspect` or a placeholder. The [limit is part of its certificate](https://www.rfc-editor.org/rfc/rfc5280#section-4.2.1.10), so programs in the guest refuse others. The list can't change until the next boot. [Network policies](network-policies.md) says what happens to a name that comes later.
- **The supervisor has the same list,** and doesn't sign anything else.
- **The model proxy's authority covers `llm.afakt.internal`.** For an `agy` profile it also covers `oauth2.googleapis.com`. Each name has its own server certificate.
- **The signatures are classical for now** (proposed). A later quantum computer could forge them.
- **For all other sites,** afakt doesn't decrypt anything. See [Network egress](network-egress.md).

## Audit

**Each grant gets [one audit record](../audit/record.md#the-grant-of-a-credential).** These are grants:

- a launch that uses one version of a secret through its LLM profile,
- each renewal of a secret,
- each check of a secret,
- each use for a report about usage and cost,
- each time a person looks at an LLM profile and the server has to load its secret.

The record comes first. If writing it fails, so does the grant. Loading the value for a launch isn't another grant (proposed). It never has the secret itself. The [audit log](../audit/index.md) has its format, and what else afakt records.

Single requests aren't in the audit log. Each has a row in the gateway's own table, with the ID of the grant (proposed). That way, every use of a secret leads back to a grant, without writing each of them twice.

## When something fails

| Failure | Result |
| --- | --- |
| The supervisor-server connection breaks during an answer | The harness sees a broken connection and tries again by itself. afakt never repeats a model request |
| The server is down | Model requests get `503` with `server-unavailable`. The workload runs on |
| The server stops answering on an open connection | The supervisor logs `server-hangs` for each affected request. A request waiting for its response head gets `504` with `server-hung` if the harness can still read it |
| The launch ends | Open requests end, and new ones get `403` |
| The keychain doesn't open | A renewal or a first use fails. Secrets in the gateway's memory go on working |
| A secret doesn't load for a request | For one minute, requests that need the secret get the same error, which says so. They don't cause another prompt or audit record. A new version of the secret ends this pause at once. After a failure of the database or the audit log, the next request tries again without a pause |
| The provider is down | Its error goes to the harness |
| afakt refuses the provider's address or certificate | Requests get `502`. The server's log has [the reason](../../faults/provider-unreachable.md#detection). For an address, that's the name and the kind, such as `private address` |
| Somebody deletes the secret | Requests that the gateway has already sent finish, and new ones fail. See [Deletion](../secrets/rotation.md#deletion) |
| An operator blocks the workload's egress | Model requests stop too (proposed). See [Containment](containment.md) |

## Tests that have to pass

**For models:**

- A request with the placeholder of another workload fails, and so does one from a launch that has ended.
- A provider's program sends a request to a logging service. It goes out without the secret.
- A provider sends a compressed stream, and another time a compressed answer in one piece. The harness gets the same bytes, and each part of the stream before the provider sends the next one.
- A launch ends during an upload, an answer, or a renewal. The request ends within 1 second.
- An upload of 32 MiB, an answer that takes 10 minutes, and 16 requests at a time, on each hypervisor.

**For Git:**

- A workload without an entry can't read a private repository, and the server doesn't add a token to its requests.
- With an entry for one repository, a request for another one and a push go without the token.
- After somebody removes the entry, no request gets the token, and the server ends the requests that are running.
- After the instance ends, its open requests end within 1 second.

## In the first iteration

- **afakt doesn't put a secret into a workload.** [No credentials](../../security/guarantees/no-credentials.md) is a guarantee today, and [No secrets in guests](../../security/assumptions/no-secrets-in-guests.md) describes what people have to avoid. A workload connects to public addresses, and afakt doesn't add a credential to those connections. Only a model request gets one, on the server.
- **The LLM gateway runs on macOS and Linux.** `afakt server` takes model requests on [`link.sock`](../../../../manual/reference/commands/afakt/afakt-server-start.1.md#files), the Unix socket that workers also use for repository downloads. It closes each connection from another user. The supervisor's half is `connectModel` in `internal/bootstrap/workload`. `Open` in `internal/adapter/inbound/llmproxy` makes the proxy, and `NewLocal` in `internal/adapter/outbound/llmlink` connects it to the server. `ModelDialer` in `internal/app/supervisor` routes connections, and `AllowModel` in `internal/adapter/supervisor` gives the container its certificate and settings. For `agy` profiles, the dialer directs `oauth2.googleapis.com:443` to the proxy and refuses that name on other ports or with different capitalization or a final dot. Each proxy name has room for 16 connections. The proxy starts before the guest signs in, and ends after its session.
- **On `link.sock`, the gateway believes the supervisor.** It takes the workload's ID and the LLM profile from the headers of the outer request, and has no record of the launch. The guest can't change those headers, but any other program of the same user can send its own. It can use each LLM profile that way, and never gets a secret.

An agent in a workload on `main` uses these parts:

- **It runs with `--local` and `--llm-profile`,** and uses the gateway in `afakt server`. The server has to run on the same computer. It doesn't need a worker.
- **A person signs in once,** on the server. Nobody signs in inside a workload.
- **The supervisor connects to `link.sock`.** Before each connection, it checks that the folder and the socket belong to its own user, and that nobody else can open the folder. Before it sends anything, it checks that the server runs as that user, too. There's no launch token.
- **Each request has the LLM profile** that a person chose for the workload. `create` and `run` first ask the server whether it's ready, and check that `link.sock` and its folder exist and belong to the current user, refusing to start otherwise. The boot record passes the profile and the path of `link.sock` to the supervisor.

## Open questions

- **Who adds the forge's token?** Recommendation: the server, so that no process on the host has it. All clones then go through the server, so measure a large one first. If that's too slow, the supervisor could add the token to a request that the proxy writes in a small and fixed form. As a third way, the proxy could have the token itself, limited to reading one repository until the instance ends. That would put it into the process that reads the guest's data.
- **Where do a harness's own connections to its provider go?** Recommendation: record them for each harness, and leave its settings alone. Later, add built-in rules that refuse a provider's sign-in hosts.
- **Does Codex work without a WebSocket?** Recommendation: refuse WebSockets, and test a full session with an API key.
- **Does an operator's limit for spending follow the calendar month?** Recommendation: yes, in UTC.
- **May other people use afakt with a sign-in?** afakt runs for one person at the moment, with that person's own sign-ins. Recommendation: ask each provider before more people use it, or give them API keys.
- **How does afakt know how much of an account's usage limit remains?** The gateway can read the limit headers in the provider's answers. Recommendation: also read the usage report of each account on a schedule, and skip that while the headers are fresh.
