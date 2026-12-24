---
type: Term
title: spend ledger
x-afakt-id: 01mak23wg2f0883mf43c2j6hxa
description: The gateway's running estimate of a provider API key's spending in the current Coordinated Universal Time calendar month.
x-afakt-term-status: approved
tags: [gateways, credentials]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [spending design](../engineering/architecture/workloads/network-credentials.md#spending) adds up the cost of responses and uses the higher total when the provider also supplies usage reports. afakt plans for the gateway to check the cap before each request, so requests already running can take the total past the limit. This plan covers API keys. Providers set time-window limits on subscriptions.
