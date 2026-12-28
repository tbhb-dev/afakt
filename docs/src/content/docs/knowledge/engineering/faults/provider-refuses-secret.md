---
type: Fault
title: The model provider refuses a secret
description: An agent's model requests fail, because the provider no longer accepts the secret of the LLM profile.
x-afakt-id: 01mam1k3yzf5z9ykvv422wbv18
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
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayAnswers"
    shows: stand-in
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayRefuses"
    shows: stand-in
  - test: "internal/app/llmgateway/codex_test.go#TestGatewayCodex"
    shows: stand-in
  - test: "internal/app/llmgateway/agy_test.go#TestGatewayAgyRefusals"
    shows: stand-in
  - test: "internal/bootstrap/server/signin_internal_test.go#TestCodexSignIn"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/codexlogin/check_test.go#TestCheckExpiry"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/stream.go
    names: [judge, record]
  - file: internal/app/llmgateway/gateway.go
    names: [unresolved]
  - file: internal/app/llmprofiles/view.go
    names: [NoteAnswer, withRefusal]
  - file: internal/adapter/outbound/store/records/llmprofile.go
    names: [llmProfileQuery]
  - file: internal/adapter/outbound/secretprovider/codexlogin/codexlogin.go
    names: [Check]
---

# The model provider refuses a secret

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

A secret can expire, or somebody can revoke it at the provider. The provider can then answer a model request with HTTP 401. Once a saved Codex access token has expired, afakt refuses the request itself, with HTTP 403.

## Effect

The agent ends its turn, even in the middle of its work, and so does any other agent whose LLM profile uses the same secret. After a 401, Claude Code 2.1.330 ended it at once, and 2.1.346 after a second try. Codex ends it after up to five more tries. What's left when the agent's program ends depends on how it started:

- **With `exec` or `shell`,** its files and its conversation stay in the workload.
- **With `run --rm` or an agent launch,** afakt removes the workload, and both are gone.

Severity is 4, because people can lose that work. A person also has to sign in to the provider again and replace the secret.

## Cause

A Claude Code token lasts for a year, and its owner can revoke it at any time. Probability is 3, a guess, because each token expires at some point. Reproduced at `00763aa28` with Claude Code 2.1.330 and a stand-in for the provider, which refused the second request of a turn.

A Codex access token lasts about ten days. afakt records its expiry at import, checks it at each model request, and doesn't renew the token. `TestCodexSignIn` shows the state of a profile with an expired sign-in, and `TestGatewayRefuses` shows the 403 for a secret in that state. `TestGatewayCodex` covers a token that ChatGPT refuses before it expires.

For an expired `agy` access token, see [The server can't renew an agy sign-in](sign-in-not-renewed.md).

## Prevention

None. afakt records or estimates when a token expires, but doesn't warn anyone.

## Detection

**When the provider answers 401,** the agent's program shows an error. Claude Code 2.1.346 shows `Failed to authenticate. API Error: 401`, with the provider's text. Codex 0.180.0, set up with placeholders and without an account ID, shows `Your access token could not be refreshed because you have since logged out or signed in to another account. Please sign in again.` in place of the provider's text. Seen with a stand-in for ChatGPT.

In the server's log, the line `model request` has the status 401, the reason `secret-refused`, and the LLM profile. In the API, the LLM profile has `secret-refused` as its `state_reason`, until the provider accepts a request with the secret, the profile gets another secret, or the server restarts. Its state stays `ready` or `not-loaded`, because an agent can provoke a 401 with a strange request.

**When a saved Codex access token has expired,** the agent gets HTTP 403 with `secret-needs-rotation`, the profile's name, and `its secret is broken`. The log line `model request` has the status 403 and the reason `secret-needs-rotation`. The profile shows the state `needs-rotation` with the same reason. If it shows another state, [afakt can't read the sign-in](codex-sign-in-unreadable.md).

An upload with an expired token gets HTTP 422 with `value-invalid`. The message says `tokens.access_token.exp has passed. Sign in to Codex again.`

## Handling

### What afakt does

After a saved Codex access token expires, the LLM gateway refuses each model request, and none reaches ChatGPT.

The gateway passes a provider's 401 on unchanged. Whether to try again is up to the agent's program, and Claude Code 2.1.346 sent the request twice. afakt doesn't mark the secret as broken. New requests with it still go to the provider.

### What to do

If somebody else may have the token, first [stop all model use and revoke it](../../../manual/guides/workloads/stop-model-use.md).

Make a new token with `claude setup-token`, or prepare a new Codex or `agy` sign-in. Use the server's API to replace the profile's secret.

1. Create a second secret with the new token through `POST /api/v1/secrets`, [import the new Codex sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server), or [send the new `agy` sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server). Use a name that no secret has yet, and leave out the last command of the linked steps, which creates a profile.
2. View the LLM profile and keep the `ETag`. Use `GET /api/v1/llm-profiles/claude-code:primary` for Claude Code, `GET /api/v1/llm-profiles/codex:primary` for Codex, or `GET /api/v1/llm-profiles/agy:primary` for `agy`, substituting your profile name for `primary`.
3. Point the profile to the second secret with `PATCH` on the same address. [The server's manual page](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) has the body.

The profile loses the old reason at once. From the next model request on, agents use the new token, and neither the server nor the workload has to restart. If the agent's program is still open, tell the agent to continue. Otherwise, start it again. After `run --rm` or an agent launch, it starts from the beginning. The old secret stays in the store.

### Not built yet

The plan is that the server renews a Codex sign-in before it ends, as it does for `agy`. A person would also get a warning before a token expires.

The server would also check the secret after a 401. If the provider refuses it again, the secret gets the state `needs-rotation`, and an alarm tells a person. `afakt secret rotate` then replaces the value.
