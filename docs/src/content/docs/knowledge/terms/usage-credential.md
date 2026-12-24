---
type: Term
title: usage credential
x-afakt-id: 01mak23wg2eyyb20r9a5ksm47v
description: The separate credential used to read a provider's usage and cost reports.
x-afakt-term-status: approved
tags: [credentials, gateways]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

afakt plans to use reports to reconcile the [spend ledger](spend-ledger.md) for a provider API key. The [spending design](../engineering/architecture/workloads/network-credentials.md#spending) keeps this credential on the server and reserves it for reports, while the [provider secret](provider-secret.md) authorizes model traffic. afakt doesn't collect these reports today.
