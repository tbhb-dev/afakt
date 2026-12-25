---
type: Fault
title: The model provider refuses a secret
description: An agent's model requests fail, because the provider no longer accepts the secret of the LLM profile.
x-afakt-id: 01mam1k3yzf5z9ykvv422wbv18
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:47:00Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 9
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayAnswers"
    shows: stand-in
  - test: "internal/app/llmgateway/codex_test.go#TestGatewayCodex"
    shows: stand-in
  - test: "internal/app/llmgateway/agy_test.go#TestGatewayAgyExpiry"
    shows: stand-in
  - test: "internal/app/llmgateway/agy_test.go#TestGatewayAgyHostSelection"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/stream.go
    names: [judge, record]
  - file: internal/app/llmprofiles/view.go
    names: [NoteAnswer, withRefusal]
---

# The model provider refuses a secret

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

A secret can expire, or somebody can revoke it at the provider. Each model request then gets status 401 from the provider.

## Effect

The agent ends its turn at once, even in the middle of its work, and so does any other agent whose LLM profile uses the same secret. Files and conversations stay. Severity is 3, because a person has to sign in to the provider again and replace the secret.

## Cause

A Claude Code token lasts for a year, and its owner can revoke it at any time. Probability is 3, a guess, because each token expires at some point. Reproduced at `00763aa28` with Claude Code 2.1.330 and a stand-in for the provider, which refused the second request of a turn.

Codex is different. The access token of its sign-in lasts about ten days, and afakt doesn't renew it yet, which means that a `codex` profile gets here after that time unless somebody replaces its secret. None has so far: the server can't save a Codex sign-in yet.

An `agy` sign-in expires in about an hour, and afakt can't renew it yet either. Before calling Google, the gateway refuses an expired access token (including one that expires while the request body arrives) with status 403 and the code `sign-in-expired`, because `agy` shows a 403 message at once instead of retrying a 503.

## Prevention

None. afakt estimates when a token expires, but doesn't warn anyone.

## Detection

The agent's program shows the provider's own error. Claude Code 2.1.346 shows `Failed to authenticate. API Error: 401`, with the provider's text. Codex 0.180.0, set up with placeholders and without an account ID, shows `Your access token could not be refreshed because you have since logged out or signed in to another account. Please sign in again.` in place of the provider's text. Seen with a stand-in for ChatGPT. In the server's log, the line `model request` has the status 401, the reason `secret-refused`, and the LLM profile. In the API, the LLM profile has `secret-refused` as its `state_reason`, until the provider accepts a request with the secret, the profile gets another secret, or the server restarts. Its state stays `ready` or `not-loaded`, because an agent can provoke a 401 with a strange request.

## Handling

### What afakt does

The LLM gateway passes the provider's 401 on unchanged. Whether to try again is up to the agent's program, and Claude Code 2.1.346 sent the request twice. afakt doesn't mark the secret as broken. New requests with it still go to the provider.

### What to do

If somebody else may have the token, first [stop all model use and revoke it](../../../manual/guides/workloads/stop-model-use.md).

Make a new token with `claude setup-token`. afakt has no command yet that puts it in place of the old one, but the server's API can:

1. Create a second secret with the new token, through `POST /api/v1/secrets`.
2. View the LLM profile with `GET /api/v1/llm-profiles/claude-code:primary`, and keep the `ETag`.
3. Point the profile to the second secret with `PATCH` on the same address. [The server's manual page](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) has the body.

For a `codex` or `agy` profile, there's no way to make the new secret yet. For an expired `agy` sign-in, create a new profile with a new sign-in once the server can save `agy` sign-ins.

The profile loses the reason `secret-refused` at once. From the next model request on, agents use the new token, and nothing has to restart. The old secret stays in the store.

### Not built yet

The plan is that the server checks the secret after such an answer. If the provider refuses it again, the secret gets the state `needs-rotation`, and an alarm tells a person. `afakt secret rotate` then replaces the value.
