---
type: Fault
title: The model provider compresses its answer
description: The LLM gateway refuses a compressed answer, because it can't look for the secret in it, and the agent asks again for nothing.
x-afakt-id: 01mamyhpraej5b47f6qck0y2ch
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:20:00Z"
x-afakt-fault-step: request
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/echo_test.go#TestRelayRefusesWhatItCantCheck"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/echo.go
    names: [Relay, compressionOff]
---

# The model provider compresses its answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

The LLM gateway looks through each answer for the secret before the agent gets it. It can't do that with a compressed answer that arrives in pieces, so it refuses the answer.

## Effect

The agent can't work at all. afakt also sends each try to the provider, which may charge for an answer that nobody gets. Severity is 2, because work stops until a person changes a setting.

## Cause

Claude Code 2.1.330 accepts compressed answers, unless `CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION=1` is in its environment. afakt doesn't set that variable in a workload. Reproduced at `00763aa28` with that version and a stand-in for the provider.

Probability is 3, a guess, because nobody has tried whether Anthropic then compresses its answers. No command starts a workload that sends model requests yet.

## Prevention

The variable. With it, the program asked for an answer without compression.

## Detection

The agent's program shows `compressed-stream: a compressed stream can't be checked as it arrives: set CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION=1`. For a shorter answer in one piece, the code is `response-unscannable`. The program shows either one only when it gives up. The server's log has the code as the `reason` of each `model request`, with the status 502.

## Handling

### What afakt does

The LLM gateway sends the request to the provider and refuses the answer with status 502. The agent's program takes that for a short outage. In the test, it sent the same request 11 times in three minutes, and each one went to the provider.

### What to do

Set `CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION=1` for the agent's program in the workload, and start the program again.

### Not built yet

Nobody has decided whether afakt sets the variable by itself, or refuses such a request before it reaches the provider.
