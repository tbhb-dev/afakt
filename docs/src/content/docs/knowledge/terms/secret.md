---
type: Term
title: secret
x-afakt-id: 01mak23wg0fhb9wdye6ttbpvx6
description: A project credential afakt uses to call a service.
x-afakt-term-status: approved
tags: [credentials]
x-afakt-relations:
  distinct-from: [provider-secret.md, usage-credential.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-24T03:39:32Z"
updated: "2026-12-24"
---

The [secret store](../engineering/architecture/secrets/stores.md) keeps the value in the system’s keychain on macOS, or encrypted in the database with a key file, and the database keeps the record. The server exposes metadata through its list and view routes today, and afakt plans a separate [reveal operation](../engineering/architecture/secrets/access.md#reveal) for a person who proves they're present. The [secret types](../engineering/architecture/secrets/types.md) include [provider secrets](provider-secret.md) for model requests. afakt plans to let a workload use a secret as a [brokered credential](brokered-credential.md). It also plans a [usage credential](usage-credential.md) for cost reports, which has no type yet.
