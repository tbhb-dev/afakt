---
type: RFC Page
title: Pieces and verification
description: Lists the order of the work and the tests.
x-afakt-id: 01mb9ar7r2f6gr68bbt0v38fw2
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:12:00Z"
x-afakt-relations: {part-of: [index.md]}
sidebar: {label: Pieces, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Pieces and verification

Plan for at most 400 added lines of code per piece, including tests. Split any larger piece.

| Piece | Waits for | Test |
| --- | --- | --- |
| 1. Native intake for agy | RFC 0033 approval and its authenticated intake, filter, relay, and proxy | Send recorded agy protobuf logs and traces through the proxy. Check server identity, content and secret removal, and survival of safe unknown fields and error text. Try a forged identity and a second instance. |
| 2. Intake admission | 1 | Admit a batch once per sequence and instance. Lose the HTTP acknowledgment after server enqueue, resend, and observe one collector record. A concurrent duplicate also produces one record. Check token renewal and old epoch rejection after server restart. |
| 3. Proxy replay and drain | 2 | Keep the same sequence on lost acknowledgment and discard only the ambiguous batch after an epoch change. Saturate the proxy queue while a run ends. Check bounded drain and reported drops. Check that tool and model traffic continues. |
| 4. Native export in both launch modes | 3 | Compare requests at the stand-in provider with the exact launch settings on and off. Check headers and bodies and compare values after normalizing known per-run values. Send marked prompts, tool data, and a reflected error. Confirm the collector gets the expected spans and logs through the shared filter. Check a tool that inherits the variables. This is the first release. |
| 5. Gateway attempts and purpose | Gateway receives authenticated instance and launch context | Exercise a refusal before dispatch, an upstream retry, an Agent Client Protocol (ACP) checkpoint, and an unfamiliar purpose. Check distinct attempts, status and timing, including a broken stream. |
| 6. Gateway completion and usage | 5 | Reconcile final usage, cached and thinking tokens, repeated finalization, missing usage, and duplicate native spans. Check the all-traffic totals and the agent-only view. |
| 7. Launcher and process lifecycle | 4 and existing workload lifecycle controls | Compare all three streams byte for byte in both modes. Kill agy and then the launcher in separate runs. Check child wait reporting, teardown of descendants, and supervisor termination reporting. |
| 8. Print observations | 7 | Replay result, refusal, and shell failure fixtures. Check partial outcomes, forwarded bytes, bounded parsing, and loss when the collector stalls. |
| 9. ACP observations and outcome | 6 and 7 | Replay permission allow, deny and cancellation, plus a nonzero shell exit. With a provider HTTP 400 followed by `end_turn`, the view must never show success on stop reason alone. Include an uncorrelated checkpoint failure and a recovered retry. |

After these pieces, run one print launch and one ACP launch on the operator's subscription. Look up each launch's logs and spans in the operator's stack using the server-stamped launch ID. Check model attempts, known and unknown usage, and checkpoint purpose in the gateway records and dashboards. Exercise a tool in each run and an ACP permission exchange. Start the work after the operator rules on the proposal.
