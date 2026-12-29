---
type: Fault
title: The model provider is down or doesn't answer
description: An agent's model requests fail or wait, because the provider is away, silent, overloaded, or refused by afakt.
x-afakt-id: 01mam1k3z2ev5v8jcb4kak4tbb
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:47:00Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmupstream/client_test.go#TestBlocked"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardRefuses"
    shows: stand-in
  - test: "internal/app/llmgateway/stream_test.go#TestForwardCuts"
    shows: stand-in
  - test: "internal/adapter/outbound/llmupstream/forward_test.go#TestHostileProvider"
    shows: stand-in
  - test: "internal/adapter/outbound/llmupstream/provider_test.go#TestSilentProvider"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/llmupstream/client.go
    names: [Send, pieceTimeout]
  - file: internal/app/llmgateway/stream.go
    names: [forward, answerTimeout, unreachable, record]
  - file: internal/adapter/outbound/llmupstream/options.go
    names: [Strict]
  - file: internal/app/llmgateway/timeout.go
    names: [Timeout]
---

# The model provider is down or doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

The LLM gateway sends each model request to the provider. The provider can be down, or the server can lose its network. An answer can also begin and then stop. afakt itself refuses a provider whose address isn't public or whose certificate isn't accepted.

## Effect

Agents wait, and then stop. When the provider is back, a person has to start them again. In a workload that you created, you keep the files and the conversation. When an agent that started with `run --rm` or an agent launch ends, afakt removes the whole workload, with both. Severity is 4, because people can lose the files of an agent that hadn't finished. A request that the agent sends again can cost money again, because the provider may have worked on the first one.

## Cause

An outage at the provider, or a broken network between it and the server. Providers have outages from time to time, so probability is 3, a guess. Something on the way can also replace the provider. A name server that filters, or software for a private network, sometimes answers with an address that isn't public, and a program that decrypts traffic shows its own certificate. Reproduced at `8b067635d` with a stand-in for the provider and a simulated clock, and at `00763aa28` with Claude Code 2.1.330 in real time.

## Prevention

None.

## Detection

If the gateway can't connect to the provider, or can't read the start of its answer, the agent's program gets status 502 and `upstream-unreachable: the model provider gave no answer`. `error` in the server's `model request` line can have the network's reason.

If the provider doesn't answer by the deadline, the program gets status 504 and `upstream-timeout: the model provider didn't start its answer in time`. The server also logs an unresolved `provider-unreachable` fault, with `no response head within the time limit`.

The 4-minute-and-45-second limit includes the upload. A slow upload can leave the provider only seconds to answer, so this fault alone doesn't prove the provider is down.

Claude Code can try again before showing an error. With its default ten retries, eleven attempts that each take 4 minutes and 45 seconds add up to about 55 minutes including pauses. That estimate differs from the earlier measurements below, taken with Claude Code 2.1.330 before the gateway returned a 504 for silence.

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
| `upstream-unreachable: afakt refused the model provider's address` | `refused the address of`, the provider's name, and `private address` |
| `upstream-unreachable: afakt refused the model provider's certificate` | `model provider's certificate isn't accepted` |

In place of `private address`, the first one can have:

- `unspecified address`, such as `0.0.0.0`, a usual answer of filters
- `loopback address`
- `link-local address`
- `multicast address`
- `shared address`, in `100.64.0.0/10`, which some private networks use
- `special-purpose address`, for the other reserved ranges
- `invalid address`
- `the host's own address`
- `address in the host's own network`
- `address that can't be compared with the host's networks`, if afakt can't list those

The log never has the refused address, or anything that the provider sent.

## Handling

### What afakt does

From the request's arrival at the gateway, the provider has 4 minutes and 45 seconds to send a complete response head. An `agy` or Codex sign-in can need renewing first. That extends the limit by up to about a minute. When time runs out during forwarding, the gateway cancels the exchange and sends a 504 with the code `upstream-timeout`. Preparation that uses the whole budget gives a 408 `request-timeout` without contacting the provider.

Earlier connection failures, refused addresses or certificates, and unusable response heads give a 502. Provider errors and redirects go straight to the agent. afakt never follows a redirect or replays a request. Five minutes without progress after the response head cuts the answer.

In an agent launch, the agent's run ends at the latest when the launch's time limit passes, after 30 minutes unless its request names another. Its result then has the outcome `timed-out` and the reason `time-limit`. If the agent gave up first with an exit status other than 0, it has `failed` and `harness-failed`.

### What to do

Look at the provider's status page, and check the network of the computer with the server. Then wait, or start the agent again later. For an agent launch, send the request again. It starts from the beginning, because its workload is gone.

If afakt refused the provider, waiting doesn't help:

- **For an address,** look up the provider's name on that computer: `api.anthropic.com` for a `claude-code` profile, `chatgpt.com` for a `codex` one, and `daily-cloudcode-pa.googleapis.com` and `www.googleapis.com` for an `agy` one. If an answer isn't a public address, or is in the computer's own network, allow the name in the filter, or change the settings of the name server.
- **For a certificate,** check the computer's clock, and look for a proxy or a security program that decrypts traffic. Exempt the same names there.

### Not built yet

The plan is an alert for a provider that's away. It shows the error rate and the last success, and clears when requests succeed again. The server would also continue the session of a stopped agent when the provider answers again.
