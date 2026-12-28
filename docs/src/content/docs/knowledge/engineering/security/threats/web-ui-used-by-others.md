---
type: Threat
title: "Web UI used by others (R15)"
sidebar:
  order: 15
description: "Another program, page, or person uses the web UI in place of the user."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mayjwh22ezwv4pdg5rbx2wqd
x-afakt-label: R15
x-afakt-threat-severity: low
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T9, T3]
x-afakt-relations:
  carried-out-by:
    - ../actors/another-account.md
    - ../actors/hostile-guest-code.md
---

# Web UI used by others (R15)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Possible` | Low | L4 | T9, T3 | [TA4](../actors/another-account.md), [TA1](../actors/hostile-guest-code.md) |

## Attack

This needs a server with the [web UI](../../architecture/web-ui/index.md) turned on, which isn't built yet. There are four ways:

- **A page in the same browser.** A program in a workload serves a page, and the user opens it through a port forward. The page then sends requests to the web UI. A page from the internet can do the same, or point its own name at the server's address.
- **A program on the web UI's port.** While the server is down, another account listens there. It can show a false web UI. It can also leave a script in the browser that answers later in place of the server.
- **A script inside the web UI's own page.** It comes in with text that the web UI shows, such as a name that an agent chose.
- **Another account, or another device in the private network.** It opens the web UI like the user does, because there's no sign-in.

## Controls

None yet. The design of the [web UI's backend](../../architecture/web-ui/bff.md#checks-of-each-request) has them: a check of the name and the origin of each request, a content security policy, and a closed list of routes that only read.

## Residual

Without a sign-in, everyone who reaches the web UI can read what it shows. That's the server's version, its checks, and the list of LLM profiles with the names of their secrets.

With a [sign-in](../../architecture/web-ui/auth.md), a session can do more, and this threat needs a new rating.
