---
type: Host Guarantee
title: "No credentials (G2)"
sidebar:
  order: 2
description: "afakt gives the guest no credential but the key for its own connection."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gspfjj8abq7tfcg89df
x-afakt-label: G2
---

# No credentials (G2)

afakt gives the guest no credential of the user or of a service. With an LLM profile, programs get a placeholder instead.

A guest gets one secret, [the key of its boot](../assets/boot-key.md), which works only for the guest's own connection to the supervisor. This is true whatever the guest does, unless it takes over a process on the Mac.

`TestBootKey` in [`boot_test.go`](../../../../../../../../internal/adapter/outbound/vz/boottest/boot_test.go) boots a real guest and has it save its workspace. After that, neither of the guest's two writable disks holds that key in one piece, as PEM or DER. The test doesn't look for the key in another form, or before a save.

## Upheld by

- Minimal supervisor environment ([C8](../controls/minimal-supervisor-environment.md))
- Credential stays in the server ([C12](../controls/credential-in-the-server.md))
