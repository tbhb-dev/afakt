---
type: Threat
title: "Misleading terminal output from a guest (R3)"
sidebar:
  order: 3
description: "Guest output controls the user's terminal."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsnfxfr1bq44y90esk9
x-afakt-label: R3
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: high
x-afakt-layers: [L4, L7]
x-afakt-asi: [T15]
x-afakt-relations:
  carried-out-by:
    - ../actors/hostile-guest-code.md
    - ../actors/image-publisher.md
---

# Misleading terminal output from a guest (R3)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Likely` | High | L4, L7 | T15 | [TA1](../actors/hostile-guest-code.md), [TA2](../actors/image-publisher.md) |

## Attack

A program in the guest sends control sequences in its output. `run`, `exec`, and `shell` write that output to the user's terminal unchanged, and error messages from the guest get there the same way. The effect depends on the terminal. Some terminals let a sequence write to the clipboard, and most let one hide or rewrite text on the screen. The user then pastes a command they didn't copy, or believes false output.

Some sequences are queries. A terminal replies to one with bytes on its input, as if the user had typed them. `shell`, `exec -t`, and `run -it` put the terminal in raw mode and pass those replies to the program in the guest. That program can then learn details of the terminal, and on some terminals a title or clipboard contents.

## Controls

None. An interactive shell needs control sequences to work, so `shell` has to pass them. `exec` and `run` without `-t` pass them too, even though their commands have no terminal of their own.

## Residual

What an attacker can do depends on the user's terminal and its settings. A reply that `afakt` doesn't read, such as one that arrives after a command has ended, goes to whatever reads the terminal next. If that's the user's own shell, it takes the reply for typed text.
