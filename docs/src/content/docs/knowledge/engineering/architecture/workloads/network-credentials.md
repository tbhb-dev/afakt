---
type: Architecture
title: Network credentials
description: How a workload uses models, forges, and other services without holding a secret. Covers the place of each secret, who adds it to a request and for which profile, and the gateway for models.
x-afakt-id: 01mag7aztkfs3sneqz0t0kskec
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:27:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:27:19Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network credentials

An agent needs a model, and most agents need code from a forge. Both require a secret, such as an API key. A program in a workload could print a secret or send it somewhere. An agent that reads a malicious file might do that. For that reason, the secret never enters the virtual machine.

**The guest sends its request without the real secret, and afakt adds it outside.** Even an attacker with full control of a guest doesn't find a secret there. They can still use the service through afakt until the launch ends, within its limits.

[Workload model](model.md) defines the terms. [Workload identity](identity.md) has the keys that afakt makes for its own connections.

## Place of each secret

| Secret | Stored in | Who adds it to a request | In the guest |
| --- | --- | --- | --- |
| For a model provider: a sign-in or an API key | Server | Gateway for models, in the server | Never. A placeholder |
| Forge token for reading | Server | Server (proposed) | Never |
| Forge token for writing | Server | Server, in the steps after a run | Never |
| Key for signing commits | Server | Server, in the steps after a run | Never |
| For reports about usage and cost | Server | Server, for its own reports | Never |
| For other services, later | Server | Server (proposed) | Never. A placeholder |
| For servers of the Model Context Protocol, later | Server | A gateway in the server | Never |
| Launch token | Supervisor's memory | Proxy (proposed) | Never |
| Certificate authority of the workload | Supervisor's memory | Signs certificates | Its certificate, without the key |

- **The server keeps secrets in a store** behind an interface. The first one is the keychain of the operating system. Other parts of afakt refer to a secret by its name. How people create, rotate, and delete secrets has pages of its own, which tbhb-dev/afakt#716 tracks.
- **No process on the host of a workload has a provider's secret.** That includes the supervisor and the proxy.
- **Secrets are never in a log, an error message, or an audit record.**

## A model request

A **harness** is the program that talks to the model, such as Claude Code, Codex, or agy. Most have a setting for the address of the provider's API, and afakt points it to `llm.afakt.internal`. From there, the request goes to the **gateway**, a part of the server that has the secrets.

![First, afakt-workload signs a certificate for afakt-workload-proxy. With a placeholder in it, the harness in the guest sends its request to the proxy. That passes on the same request with the launch token, over the supervisor link that afakt-workload holds, to the gateway in the server. The gateway finds the launch and its profile, and replaces the placeholder. The request with the secret goes to the model provider. In the answer, the gateway looks for the secret before it sends the answer to the harness.](./network-credentials.d2)

| Step | What happens | Who |
| --- | --- | --- |
| 1 | Connect to `llm.afakt.internal`, port 443, like to any other site. See [Network egress](network-egress.md) | Harness |
| 2 | Recognize the name, and pass the connection to the proxy's endpoint. No other port works on this name | Supervisor |
| 3 | End the encrypted session, with a certificate for this name | Proxy |
| 4 | Read the request's head and check it. The names in `CONNECT`, in the handshake, and in `Host` have to match | Proxy |
| 5 | Send one `POST /v1/llm/requests` over the supervisor link, with the harness's request as its body | Proxy |
| 6 | Find the workload, its running launch, and the launch's profile | Gateway |
| 7 | Write a record of the request. Without the record, the request fails | Gateway |
| 8 | Look up the path in the list of allowed routes | Gateway |
| 9 | Read the whole body, up to 32 MiB | Gateway |
| 10 | Check the placeholder, the state of the secret, and the spending limit | Gateway |
| 11 | Replace the placeholder with the secret, and send the request to the provider | Gateway |
| 12 | Check each part of the answer for the secret, and pass it on at once | Gateway |

**The harness's request doesn't say who it's from.** Step 6 uses the supervisor link and the server's own records. A copied placeholder or a forged header can't change the profile.

**The harness's request is the body of another one,** which keeps their headers apart (proposed):

| | Outer request, on the link | Inner request, in its body |
| --- | --- | --- |
| Written by | Proxy | Harness |
| `Authorization` | Launch token | Placeholder |
| Other headers | `Afakt-Door-Name` with the name that the harness connected to, and `traceparent` for telemetry | As the harness sent them, in the same order. Without `Host`, `Expect`, and headers for the connection itself |
| Format | HTTP/2 | [`message/http`](https://www.rfc-editor.org/rfc/rfc9112#section-10.1) |

For other internal names, the proxy removes credentials from the guest's request, as [Workload identity](identity.md) describes. Here, the gateway needs to see the placeholder. It treats it as nothing more than that.

**The launch token** goes from the supervisor to the proxy (proposed), because the proxy writes the HTTP/2 of the link. A proxy under the guest's control could misuse it, but only for the same launch on the same link. Without the token, it could do that anyway.

### Profiles

The gateway knows six **LLM providers**. Each accepts secrets of one type:

| Provider | Secret's type | Goes to | Field in the request |
| --- | --- | --- | --- |
| `claude-code` | `claude-code-oauth-token` | `api.anthropic.com` | `Authorization: Bearer` |
| `codex` | `codex-login` | `chatgpt.com` | `Authorization: Bearer`, `ChatGPT-Account-Id` |
| `agy` | `agy-login` | Google's hosts for agy | `Authorization: Bearer` |
| `anthropic-api` | `anthropic-api` | `api.anthropic.com` | `x-api-key` |
| `openai-api` | `openai-api` | `api.openai.com` | `Authorization: Bearer` |
| `gemini-api` | `gemini-api` | `generativelanguage.googleapis.com` | `x-goog-api-key`, or `key` in the query |

**A profile pairs a provider with a secret,** and has a name such as `claude-code:primary`. Whoever starts a launch picks the profile. The server stores the choice with the launch, and it doesn't change until the launch ends (proposed).

- **The agent profile can limit the choice.** It has a list of the allowed ones (proposed).
- **afakt never switches to another profile by itself.** Picking one automatically may come later.
- **A new version of the secret** applies from the next request. The launch doesn't restart.

### Settings in the guest

| Harness | Settings |
| --- | --- |
| Claude Code | `ANTHROPIC_BASE_URL=https://llm.afakt.internal`. A placeholder in `CLAUDE_CODE_OAUTH_TOKEN`, or in `ANTHROPIC_API_KEY` for an API key |
| Codex with a sign-in | In `config.toml`: `openai_base_url` with the path `/backend-api/codex`, `chatgpt_base_url` with `/backend-api`, and `cli_auth_credentials_store = "file"`. An `auth.json` with placeholders and dates far in the future, so that Codex doesn't try to renew it |
| Codex with an API key | `openai_base_url` with the path `/v1`, and the placeholder stored with `codex login --with-api-key` |
| Gemini's command-line tool | `GOOGLE_GEMINI_BASE_URL=https://llm.afakt.internal`, and a placeholder in `GEMINI_API_KEY` |

- **For a sign-in, the placeholder is a constant.** It says nothing about the account.
- **For an API key, each launch gets its own.** The gateway accepts only the placeholder of the running launch, and answers `401` with `unknown-credential` to any other value.

**agy has no such setting.** It always talks to Google's own hosts. For a launch with agy, the supervisor would have to pass connections to those names to the proxy's endpoint. That goes beyond a documented setting, so it's an open question below.

### Allowed routes

The gateway compares the path as it arrived, without cleaning it up. `//` and `%2F` don't match anything. All other routes get `404` with `route-not-allowed`.

| Provider | Routes |
| --- | --- |
| `claude-code` | `POST /v1/messages`, with no query except `beta=true` |
| `codex` | `POST /backend-api/codex/responses`, `GET /backend-api/codex/models`, `GET /backend-api/wham/accounts/check` |
| `anthropic-api` | `POST /v1/messages`, `POST /v1/messages/count_tokens`, `GET /v1/models`, `GET /v1/models/ID` |
| `openai-api` | `POST /v1/responses`, `POST /v1/responses/input_tokens`, `GET /v1/models`, `GET /v1/models/ID` |
| `gemini-api` | `GET /v1beta/models`, `GET /v1beta/models/MODEL`, and `POST` for `streamGenerateContent`, `generateContent`, and `countTokens` of a model |

- **Routes for administration are never on the list.**
- **Before a harness counts as supported,** somebody records a session with it. The session includes a change of the model, turns with tools, and a long conversation. Routes that are missing join the list, with a reason.
- **The answer of `wham/accounts/check`** contains the real account ID and could send Codex to another host. The gateway replaces both, and refuses an answer that it doesn't know.
- **An empty list of models stops Codex.** If the gateway can't get the list, it answers with an error and never with an empty one.

### Changes to a request

**Only the credential changes.** The body goes to the provider byte for byte, and the headers keep their order. The gateway has its own small client for HTTP/1.1, because the one in Go's standard library sorts headers. It doesn't imitate another program's way of encrypting.

- **It never asks a provider for anything by itself.** The exceptions are a check of a secret, which runs the provider's own program, and reading reports about usage.
- **It doesn't follow redirects.** A redirect becomes `502`.
- **Launches never share a connection to a provider,** so that an error can't mix up their answers.

**The secret must not come back in an answer.** A provider could quote it in an error, or an attacker could find a way to make it do so. The gateway searches headers and body for each secret value, before the bytes go on. If it finds one, it cuts the answer off with `credential-echo` and raises an alarm. For a compressed answer, it has to read the whole body first, with a limit of 8 MiB.

### Limits

| What | Limit |
| --- | --- |
| Connections to the endpoint | 16 for each workload, and 16 new ones per second |
| Model requests at a time | 16 for each launch |
| New requests on the supervisor link | 32 per second, with bursts of 16 |
| Head of a request | 64 KiB, within 10 seconds |
| Body of a request | 32 MiB. 64 MiB at a time for each launch, and 512 MiB for the server |
| Upload | 30 seconds without progress, or 5 minutes in total |
| Start of the provider's answer | 10 minutes. Claude Code gives up after 5 |
| Gap in the answer | 5 minutes |
| Idle connection of a harness | 60 seconds |
| End of a launch | Its open requests end within 1 second |

One connection has one request at a time. The endpoint offers HTTP/1.1 only.

### Errors

An error from afakt has the format of the provider's own errors, so that the harness shows its text. The header `Afakt-Gateway-Error` has the code.

| Status and code | Reason |
| --- | --- |
| 400 `invalid-request`, `ambiguous-authority` | The head has a mistake, or the names don't match |
| 400 `ambiguous-credential` | More than one credential, or one in the wrong field |
| 401 `unknown-credential` | It isn't the placeholder of this launch |
| 401 `profile-needs-sign-in`, `profile-needs-key` | The provider doesn't accept the secret anymore |
| 402 `profile-out-of-credit`, `spend-cap-reached`, `provider-cap-reached` | The provider or afakt stopped the spending |
| 403 `launch-not-running` | The workload doesn't have a running launch |
| 404 `route-not-allowed` | The route isn't on the list |
| 408, 413, 431 | Too slow, or too large |
| 426 `upgrade-refused` | The harness asked for a WebSocket. Codex goes on without one |
| 502 `upstream-unreachable`, `credential-echo`, `response-unscannable` | The provider doesn't answer, or its answer isn't safe to pass on |
| 503 `launch-busy`, `gateway-busy`, `record-unavailable` | Over a limit, or no record is possible |

Codes with `profile-` are a proposal. When an error comes from the provider, the gateway passes it on, but hides the last four characters of an API key in it.

## Broken secrets

A guest can provoke a `401` from a provider with a strange request. One refused request isn't enough to call a secret broken.

1. The harness gets the `401`.
2. The server runs the provider's own program once with the secret, in an empty home folder. This happens at most every 10 minutes for each secret.
3. If that fails too, the server marks the secret as broken. New launches with the profile fail, and an alarm tells the operator.

| Type | Renewal | What an operator has to do |
| --- | --- | --- |
| `claude-code-oauth-token` | None | Sign in again |
| `codex-login`, `agy-login` | The gateway runs the provider's own program when the token has less than 5 minutes left. One run at a time for each secret, and requests wait for up to 60 seconds. The new version goes to the store | Sign in again, if the renewal fails |
| API keys | None | Store a new key, or add credit |

**A renewal that broke off counts as failed.** Tokens for renewal work once. After a crash, nobody knows whether the provider has already used the old one up.

**A usage limit isn't an error of the secret.** When a provider refuses a request for that reason, the gateway remembers the time of the reset. New launches with this profile fail until then. A running launch can go on trying, because the provider decides. Only answers from the provider count here. The harness's own text about a limit doesn't, because an agent could write it.

## Spending

With an API key, each request costs money. The gateway adds up the cost from the numbers in each answer and a price list. An operator can set limits for a key and for a provider. They cover a calendar month in Coordinated Universal Time (UTC).

- **The gateway checks before each request.** Requests that are already running finish, so the sum can go over the limit by one answer for each of them.
- **The sum is an estimate.** With a separate secret for usage reports, the server reads the provider's own numbers every hour. The higher of the two counts.
- **Sign-ins don't have a sum.** Their providers limit them by time window.

## Git

A workload reads its repository from a forge. For a private one, that needs a token.

**The guest runs plain Git without a token.** For the forge's host, the proxy ends the encrypted session, as for a model. It then sends the request to the server, which adds the token (proposed).

| Request | Answer |
| --- | --- |
| `GET /OWNER/REPO.git/info/refs?service=git-upload-pack` for the workload's repository | Goes to the forge, with the token |
| `POST /OWNER/REPO.git/git-upload-pack` for the same repository | Goes to the forge, with the token |
| Everything else, such as a push, another repository, or the forge's API | `403` |

- **It only works during a fetch that afakt starts.** The first one fills the workspace, and afakt opens this route for that time. It closes before any code from the repository runs. A later `fetch` or `pull` that a person starts through afakt opens it again (proposed).
- **At other times,** the forge's host is an ordinary site. Public repositories work, and private ones don't.
- **The token reads one repository** and can't write.
- **The server pushes.** After a run, it signs the commits from the workspace and pushes them with its own token. No code of the agent runs in these steps.
- **For a repository on the host's disk,** the host answers these requests itself, without a token.

## Other services

Later, the same method works for services such as a package registry. A program in the guest gets a placeholder in a variable such as `NPM_TOKEN`. When a request goes to the right host, the server replaces it.

- **A rule with `inject` has to allow it** for this host. See [Network policies](network-policies.md).
- **The secret comes from the launch's record.** Neither the placeholder nor the name of the program can pick another one.
- **Forges are never part of this,** because agents don't get to act on them directly.

## Certificates for the proxy

To read a request, the proxy has to be the other end of the encrypted session. The guest must trust it for that.

1. The supervisor makes a certificate authority for each workload. Its key stays in the supervisor's memory.
2. Its certificate goes into the boot files. [Container images](container-images.md) describes how it gets into the containers.
3. When the proxy needs a certificate for a name, it asks the supervisor, which signs one for this name and a short time.

- **The authority only works for a list of names** (proposed). It has the internal names and the workload's forge, as well as names with `inspect` or a placeholder. The [limit is part of its certificate](https://www.rfc-editor.org/rfc/rfc5280#section-4.2.1.10), so programs in the guest refuse others. After the boot, the list can't change. [Network policies](network-policies.md) says what happens to a name that comes later.
- **The supervisor has the same list,** and doesn't sign anything else.
- **For all other sites,** afakt doesn't decrypt anything. See [Network egress](network-egress.md).

## Audit

**Each grant gets an audit record.** A grant is a launch that starts with a profile, or a read from the store. Renewals, checks, and reports about usage count too. If writing the record fails, so does the grant.

Single requests aren't in the audit log. Each has a row in the gateway's own table, with the ID of the grant. That way, every use of a secret leads back to a grant, without writing each of them twice.

## When something fails

| Failure | Result |
| --- | --- |
| The supervisor link breaks during an answer | The harness sees a broken connection and tries again by itself. afakt never repeats a model request |
| The server is down | Model requests fail. The workload runs on |
| The launch ends | Open requests end, and new ones get `403` |
| The keychain doesn't open | A renewal or a first use fails. Secrets in the gateway's memory go on working |
| The provider is down | Its error goes to the harness |
| Somebody deletes the secret | Its open requests end, and new ones fail |
| An operator blocks the workload's egress | Model requests stop too (proposed). See [Containment](containment.md) |

## In the first iteration

**A workload has no network and no secrets.** [No credentials](../../security/guarantees/no-credentials.md) is a guarantee today, and [No secrets in guests](../../security/assumptions/no-secrets-in-guests.md) describes what people have to avoid.

The first agent in a workload runs with `--local`. It already uses the gateway in `afakt server`:

- **The server has to run on the same computer.** It doesn't need a worker.
- **A person signs in once,** on the server. Nobody signs in inside a workload.
- **The supervisor connects to the server's Unix socket** (proposed), and there's no launch token yet.
- **`afakt` tells the server about the launch and its profile first** (proposed). Without that, the gateway couldn't know which secret to use.

## Open questions

- **Who adds the forge's token?** Recommendation: the server, so that no process on the host has it. All clones then go through the server, so measure a large one first. If that's too slow, the supervisor could add the token to a request that the proxy writes in a small and fixed form.
- **How does the launch token get into a request?** Recommendation: the supervisor gives it to the proxy. Otherwise the supervisor would have to write HTTP/2 itself, which the split avoids.
- **How does the gateway serve agy?** Recommendation: pass connections to Google's hosts to the endpoint. That applies to launches with agy only, and a list limits the routes. Without this, agy can't run in a workload.
- **How does the server recognize a local workload?** The binding of a launch to a profile depends on this. Recommendation: by the Unix socket, which only the same user can open. [Workload identity](identity.md) has the details.
- **Can a launch use another model than its own?** Harnesses do that for small tasks. Recommendation: an API key costs money, so refuse models that aren't on a list for the harness. With a sign-in, only record it.
- **What happens with compressed answers?** A provider may compress a stream, and the gateway would have to hold it back until the end. Recommendation: remove `Accept-Encoding` from requests for model answers.
- **Does Codex work without a WebSocket?** Recommendation: refuse WebSockets, and test a full session with an API key.
- **Does an operator's limit for spending follow the calendar month?** Recommendation: yes, in UTC.
- **How does a launch name its profile?** Recommendation: it uses the profile's name, such as `claude-code:primary`. An agent profile can set a default. The commands for secrets are part of tbhb-dev/afakt#716.
