---
type: Term
title: workload certificate authority
x-afakt-id: 01mak23wfyfgx8esptrr630hh1
description: The authority that signs the proxy's certificates for one boot of a workload.
x-afakt-term-status: approved
tags: [gateways, credentials]
x-afakt-synonyms:
  - label: door CA
    status: deprecated
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

In the [proxy certificate design](../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy), each boot of a workload gets an authority of its own, which [only works for a list of names](../rfcs/0009-credential-brokering/requests.md#decrypted-connections): the internal names and the hosts of the entries in `credentials`. The supervisor makes the authority and [gives the workload proxy its key](../rfcs/0019-workload-trust-boundary/processes.md#information-from-the-supervisor), and the proxy signs the certificates for those names. Only the public certificate goes to the guest, whose software uses it to verify the proxy. Today, there's no separate proxy. For a workload with an [LLM profile](llm-profile.md), `afakt-workload` makes the authority and signs for the model's names. That workload's container gets the public certificate.
