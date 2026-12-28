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
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 3 | 9, critical | Reproduced | Stand in |

A secret can expire, or somebody can revoke it at the provider. The provider can then answer a model request with HTTP 401.

## Effect

The agent ends its turn at once, even in the middle of its work, and so does any other agent whose LLM profile uses the same secret. Files and conversations stay. Severity is 3, because a person has to sign in to the provider again and replace the secret.

## Cause

A Claude Code token lasts for a year, and its owner can revoke it at any time. Probability is 3, a guess, because each token expires at some point. Reproduced at `00763aa28` with Claude Code 2.1.330 and a stand-in for the provider, which refused the second request of a turn.

A Codex access token lasts about ten days. afakt records its expiry at import and uses that time when it reads the profile. afakt doesn't renew the token. The SQLite server test exercises an expired profile with a synthetic sign-in. The gateway test covers a token that ChatGPT refuses before it expires.

For an expired `agy` access token, see [The server can't renew an agy sign-in](sign-in-not-renewed.md).

## Prevention

None. afakt estimates when a token expires, but doesn't warn anyone.

## Detection

The agent's program shows the provider's own error. Claude Code 2.1.346 shows `Failed to authenticate. API Error: 401`, with the provider's text. Codex 0.180.0, set up with placeholders and without an account ID, shows `Your access token could not be refreshed because you have since logged out or signed in to another account. Please sign in again.` in place of the provider's text. Seen with a stand-in for ChatGPT. In the server's log, the line `model request` has the status 401, the reason `secret-refused`, and the LLM profile. In the API, the LLM profile has `secret-refused` as its `state_reason`, until the provider accepts a request with the secret, the profile gets another secret, or the server restarts. Its state stays `ready` or `not-loaded`, because an agent can provoke a 401 with a strange request.

When a saved Codex access token expires, the profile shows `needs-rotation` with reason `secret-needs-rotation`.

An upload with an expired token gets HTTP 422 with `value-invalid`. The message says `tokens.access_token.exp has passed. Sign in to Codex again.`

The server rejects an upload without `tokens.id_token` with HTTP 422 and `value-invalid`, saying `tokens.id_token must be a nonempty string`.

The server rejects an upload with a disallowed `tokens.oauth_provenance` with HTTP 422 and `value-invalid`, saying `tokens.oauth_provenance must be absent, null, or an object with the OpenAI issuer and client ID`.

## Handling

### What afakt does

After a saved Codex access token expires, the server refuses to load the profile's credential.

The LLM gateway passes the provider's 401 on unchanged. Whether to try again is up to the agent's program, and Claude Code 2.1.346 sent the request twice. afakt doesn't mark the secret as broken. New requests with it still go to the provider.

### What to do

If somebody else may have the token, first [stop all model use and revoke it](../../../manual/guides/workloads/stop-model-use.md).

Make a new token with `claude setup-token`, or prepare a new Codex or `agy` sign-in. Use the server's API to replace the profile's secret.

1. Create a second secret with the new token through `POST /api/v1/secrets`, [import the new Codex sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server), or [send the new `agy` sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server).
2. View the LLM profile and keep the `ETag`. Use `GET /api/v1/llm-profiles/claude-code:primary` for Claude Code, `GET /api/v1/llm-profiles/codex:primary` for Codex, or `GET /api/v1/llm-profiles/agy:primary` for `agy`, substituting your profile name for `primary`.
3. Point the profile to the second secret with `PATCH` on the same address. [The server's manual page](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) has the body.

The profile loses the reason `secret-refused` at once. From the next model request on, agents use the new token, and nothing has to restart. The old secret stays in the store.

### Not built yet

The plan is that the server checks the secret after such an answer. If the provider refuses it again, the secret gets the state `needs-rotation`, and an alarm tells a person. `afakt secret rotate` then replaces the value.
