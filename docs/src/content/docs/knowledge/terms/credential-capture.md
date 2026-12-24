---
type: Term
title: credential capture
x-afakt-id: 01mak23wg1e2rb1fteeap91d6t
description: Collecting a vendor tool's sign-in result for storage.
x-afakt-term-status: approved
tags: [credentials]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [sign-in design](../engineering/architecture/secrets/providers.md) runs the vendor's tool with an isolated home folder and collects the files it writes. The [create command reference](../../manual/reference/commands/afakt/afakt-secret-create.1.md) describes a person supplying a Claude token obtained elsewhere, and supplying an API key directly without a tool sign-in. afakt has no sign-in flow of its own. The server can read secret records today, and afakt plans to add the creation flow.
