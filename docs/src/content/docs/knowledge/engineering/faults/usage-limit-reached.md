---
type: Fault
title: An account reaches its usage limit
description: The model provider refuses requests until the limit of the account starts over.
x-afakt-id: 01mam1k3z6e979c4h73t5zeh7m
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:50:00Z"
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
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/stream.go
    names: [forward, record]
---

# An account reaches its usage limit

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

Each account has a limit for a period of time, such as 5 hours or a week. Once agents have used it up, each request gets status 429 from the provider.

## Effect

Every agent with that account stops, and nothing starts it again when the limit starts over. What's left depends on how it started:

- **With `exec` or `shell`,** its files and its conversation stay in the workload.
- **With `run --rm` or an agent launch,** afakt removes the workload when the agent ends, and both are gone.

Severity is 4, because people can lose the files of an agent that hadn't finished.

## Cause

Parallel agents, or one long run. People can use the same account without afakt too. Probability is 3, a guess, because heavy use gets there from time to time. Reproduced at `00763aa28` with Claude Code 2.1.330 and a stand-in for the provider. Nobody has compared the stand-in's answer with a real one from Anthropic.

## Prevention

None. afakt doesn't count what's left of a limit.

## Detection

The server's log has a line `model request` with `"status":429,"reason":"","outcome":"upstream-error"`. For an agent launch, the program's message is in `stdout` or `stderr` of [the result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch). If a turn of Codex fails, the launch has `failed` with `harness-failed`, and `stderr` starts with the message of Codex's `turn.failed` event. If the last result of `agy` has another status than `SUCCESS`, the launch has `failed` with `harness-failed` too, and `stderr` starts with its `error`. Nobody has tried a usage limit with `agy`. Claude Code reacted to two kinds of answers:

- **With the time when the limit starts over,** Claude Code ended its turn at once, with `You've hit your`, the name of the limit, such as `5-hour limit`, and that time.
- **Without it,** as when the provider only slows an account down, the program tried 10 more times in three minutes. Then it ended with `Server is temporarily limiting requests (not your usage limit)`.

## Handling

### What afakt does

The LLM gateway passes the provider's answer on, with the fields that say when the limit starts over. It doesn't remember the limit, so new requests go to the provider too.

### What to do

If you can't explain the usage, or don't want to pay for more, stop all model use. That ends the server. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). [The guide](../../../manual/guides/workloads/stop-model-use.md) has the steps.

In any other case, wait until the limit starts over. Is the agent's program still open? Leave it open, and go on there afterward. Closing it deletes the workload and its files if you used `run --rm`. Otherwise, the next step depends on how the agent started:

- **With `exec` or `shell`:** start it again in the same workload. `claude --continue` takes up the last conversation in the same folder. In a trial with a stand-in for the provider, it sent that conversation, but nobody saw the turn finish.
- **As the main process of a workload that you kept:** `exec` and `shell` no longer work there. Don't delete the workload before you [copy its files](main-process-ends-first.md#what-to-do).
- **With `run --rm` or an agent launch:** repeat the run, or send the request again. The agent starts from the beginning.

Run fewer agents at once after that.

### Not built yet

The plan is that the gateway remembers when the limit starts over. For each instance, the server picks an account from the profile's [`llmProfiles`](../architecture/agents/tasks-and-conversations.md#llm-profiles), or takes the one that `spec.agent.llmProfile` sets in the task or conversation. After a turn that the limit stopped, a new launch would continue the work on another account of the list. Is none free, or did the spec set the account? Then the work would wait until the provider answers again.
