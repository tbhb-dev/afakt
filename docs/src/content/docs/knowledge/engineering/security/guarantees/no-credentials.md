---
type: Host Guarantee
title: "No credentials (G2)"
sidebar:
  order: 2
description: "afakt gives the guest no credential but the key for its own connection."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gspfjj8abq7tfcg89df
x-afakt-label: G2
---

# No credentials (G2)

afakt gives the guest no credential of the user or of a service. It doesn't look for credentials in what the user puts there, such as the files that `create --repo` copies ([A2](../assumptions/no-secrets-in-guests.md)). With an LLM profile, programs get a placeholder instead.

A guest gets one secret, [the key of its boot](../assets/boot-key.md), which works only for the guest's own connection to the supervisor. This is true whatever the guest does, unless it takes over a process on the computer. In the new programs, the guest doesn't get that key either.

No test shows this for the present programs with a real guest. What about the new ones? `TestNoPrivateKey` in [`bootfiles_internal_test.go`](../../../../../../../../internal/modules/workloads/internal/adapters/bootfiles/bootfiles_internal_test.go) reads the files that their guest boots from, and fails on a private key of the connection.

## Upheld by

- Minimal supervisor environment ([C8](../controls/minimal-supervisor-environment.md))
- Credential stays in the server ([C12](../controls/credential-in-the-server.md))
