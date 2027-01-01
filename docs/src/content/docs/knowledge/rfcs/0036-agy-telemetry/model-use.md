---
type: RFC Page
title: Model use at the gateway
description: Defines which requests, completions and token counts the gateway records.
x-afakt-id: 01mb9ar7qjfe7vkp6r0gw58q4k
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:12:00Z"
x-afakt-relations: {part-of: [index.md]}
sidebar: {label: Model use, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Model use at the gateway

The gateway is the only model path for these agy workloads. Use it for request counts, wire timing, and tokens. The two-turn trial saw four upstream attempts in print mode and five in Agent Client Protocol (ACP) mode, with four native chat spans in each. The extra checkpoint had no native chat span. A separate run showed two native spans for one provider response.

| Event | Proposed record |
| --- | --- |
| Upstream attempt | Set a gateway ID on dispatch. Record the authenticated instance and launch, model, request purpose, and start time. Assign a new attempt ID to each upstream retry. Record a refusal before dispatch without incrementing the attempt count. |
| Terminal outcome | Close the attempt under the same ID with wire duration, HTTP or stream outcome, and provider response ID when present. Mark a completed response only at a successful terminal response. A successful HTTP status with a broken stream is an incomplete response. |
| Checkpoint | Recognize the observed `requestType=checkpoint` and count it as a model attempt. Record the purpose as a request claim. Use `agent`, `checkpoint` and `unknown`, with any unfamiliar value mapped to `unknown`. |
| Missing usage | Keep usage unknown for an incomplete response or missing or invalid final usage. Expose the count of attempts with unknown usage. Never fill missing usage with zero or with an ACP or native total. |

Use the provider's final usage once per attempt. In the trial, prompt tokens included cached tokens, and the answer and thinking counts came separately. Store those counts as received with their meanings. Cached input is a subset of input. Add answer and thinking only when a display needs combined output. Use the provider total when present and keep missing components unknown.

Use one gateway record per attempt. Ignore repeated updates to a closed attempt. Update metrics once from that record without replaying metric deltas. Keep attempt, launch and response IDs on records for investigation. The shared label rules apply to metric totals. Native spans and ACP usage are diagnostics. Join a native span to the gateway record by launch and response ID when both exist. With no join, show it independently and leave it out of gateway totals.

Grafana should show agent calls by default. Use the purpose filter to show checkpoints or calls of unknown purpose. The all-traffic view includes both. Show missing usage in the selected view. Keep account-wide attempts and known token totals available without a turn filter. This describes observed use of the subscription and supplies no billed cost.
