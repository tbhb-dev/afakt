---
type: Fault
title: The model provider is down or doesn't answer
description: An agent's model requests fail or wait, because the provider is away, silent, overloaded, or refused by afakt.
x-afakt-id: 01mam1k3z2ev5v8jcb4kak4tbb
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmupstream/client_test.go#TestBlocked"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardRefuses"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardCuts"
    shows: stand-in
  - test: "internal/bootstrap/server/models_internal_test.go#TestHostileProvider"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/llmupstream/client.go
    names: [Send, headerTimeout, pieceTimeout]
  - file: internal/app/llmgateway/stream.go
    names: [unreachable, record]
  - file: internal/bootstrap/server/models.go
    names: [dialPublic]
---

# The model provider is down or doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

The LLM gateway sends each model request to the provider. The provider can be down, or the server can lose its network. An answer can also begin and then stop. afakt itself refuses a provider whose address isn't public, whose certificate isn't accepted, or that redirects the request.

## Effect

Agents wait, and then stop. When the provider is back, a person has to start them again. Severity is 2, because their work stops without a loss. A request that the agent sends again can cost money again, because the provider may have worked on the first one.

## Cause

An outage at the provider, or a broken network between it and the server. Providers have outages from time to time, so probability is 3, a guess. Something on the way can also replace the provider. A name server that filters, or software for a private network, sometimes answers with an address that isn't public, and a program that decrypts traffic shows its own certificate. Reproduced at `8b067635d` with a stand-in for the provider and a simulated clock, and at `00763aa28` with Claude Code 2.1.330 in real time. `afakt server start` runs the LLM gateway on a Mac, but no workload uses it yet.

## Prevention

None.

## Detection

The agent's program shows `upstream-unreachable: the model provider gave no answer`, but only when it gives up. Until then, it tries again without a word to the person. If the provider accepts the request and doesn't send anything, that error never shows, because Claude Code stops waiting before the gateway does.

| What the provider does | What Claude Code did |
| --- | --- |
| Isn't reachable, or answers with a 500 or a 529 | Sent the request 11 times in three minutes, and then ended its turn |
| Breaks off each answer | Sent it 12 times in three minutes, and then ended its turn with `Connection to the API was lost` |
| Accepts the request, but doesn't answer | Waited 6 minutes for each try, and was still trying after an hour |
| Begins an answer, but doesn't finish it | Waited 5 minutes for each of 11 requests, and ended its turn after 57 minutes with `Request timed out` |

The server's log has a line `model request` for each request. Its outcome is `refused` without an answer, `cut-upstream` for one that broke off, and `upstream-error` for an error from the provider. It's `cancelled`, with the status 0, if the agent's program stopped waiting first.

If afakt refused the provider, the agent's program says so, and `error` in that line has the reason:

| The agent's program shows | `error` in the log |
| --- | --- |
| `upstream-unreachable: afakt refused the model provider's address` | `refused the address of api.anthropic.com: private address` |
| `upstream-unreachable: afakt refused the model provider's certificate` | `model provider's certificate isn't accepted` |
| `upstream-redirect: the model provider redirected the request` | `model provider redirected the request` |

In place of `private address`, the first one can have:

- `unspecified address`, such as `0.0.0.0`, a usual answer of filters
- `loopback address`
- `link-local address`
- `multicast address`
- `shared address`, in `100.64.0.0/10`, which some private networks use
- `special-purpose address`, for the other reserved ranges
- `invalid address`
- `address in the host's own network`
- `address that can't be compared with the host's networks`, if afakt can't list those

The log never has the refused address, or anything that the provider sent.

## Handling

### What afakt does

The agent gets status 502 if the provider doesn't send an answer, or if afakt refuses the provider. An error from the provider, such as a 529, gets to the agent unchanged. A request never goes out twice, because the provider may have acted on the first one. Whether to try again is up to the agent's program.

### What to do

Look at the provider's status page, and check the network of the computer with the server. Then wait, or start the agent again later.

If afakt refused the provider, waiting doesn't help:

- **For an address,** look up `api.anthropic.com` on that computer. If the answer isn't a public address, allow the name in the filter, or change the settings of the name server.
- **For a certificate,** check the computer's clock, and look for a proxy or a security program that decrypts traffic. Exempt `api.anthropic.com` there.
- **For a redirect,** look for a proxy or a sign-in page of the network that answers in place of the provider.

### Not built yet

The plan has an error of its own, `upstream-timeout`, for an answer that didn't start in time.
