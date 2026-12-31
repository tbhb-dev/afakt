---
type: Threat
title: "Web UI used by others (R13)"
sidebar:
  order: 13
description: "A page, a script, or another device uses the web UI in place of the user."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01mayjwh22ezwv4pdg5rbx2wqd
x-afakt-label: R13
x-afakt-threat-severity: low
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T9, T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/network-reader.md
---

# Web UI used by others (R13)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Possible` | Low | L4 | T9, T3 | [TA1](../actors/hostile-guest-code.md), [TA4](../actors/network-reader.md) |

## Attack

This needs a server with the [web UI](../../architecture/web-ui/index.md) turned on, which isn't built yet. The attack can come from:

- **A page in the same browser.** A program in a workload serves a page, and the user opens it through a port forward. The page then sends requests to the web UI. A page from the internet can do the same, or point its own name at the server's address.
- **A script inside the web UI's own page.** It comes in with text that the web UI shows, such as a name that an agent chose.
- **Another device in the private network,** if the server offers the web UI there. It opens the web UI like the user does, because there's no sign-in.

## Controls

Against other pages, the server's web listener [checks the name and the origin of each request](../../architecture/web-ui/bff.md#checks-of-each-request). Each answer has a policy that allows scripts only from the server itself. `TestEveryRequest` and `TestEveryAPIRoute` in [`web_test.go`](../../../../../../../../internal/adapter/inbound/web/web_test.go) test this.

The listener has no API routes yet. In the design, its short list of them only reads. The listener of the new server, which doesn't replace the present one yet, already has two routes that only read: the server's health and its version.

Against another device or a program, the checks don't help, because either one can write any header.

## Residual

Without a sign-in, everyone who reaches the web UI can read what it shows. That's the server's version, its checks, and the list of LLM profiles with the names of their secrets. The new server's listener shows neither the checks nor the LLM profiles.

With a [sign-in](../../architecture/web-ui/auth.md), a session can do more, and this threat needs a new rating.
