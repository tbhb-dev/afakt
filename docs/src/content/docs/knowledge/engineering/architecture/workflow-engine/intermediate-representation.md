---
type: Architecture
title: Intermediate representation
description: What the interpreter needs from a checked definition and what it can derive for itself.
x-afakt-id: 01mb6k6zabe52bmwxjh1brs1q7
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:33:59Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Intermediate representation, order: 15}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Intermediate representation

Suppose a checker resolves a reference to an earlier step. If the value is missing, how could the interpreter point back to the original reference?

Start with one [syntax tree](abstract-syntax.mdx) that tools can exchange as JSON. Could the Go interpreter derive a checked program with resolved references and parsed guards? What would justify a separate format for that program?

Run two instances of the same definition. They might share a resolved reference to a check. The check result belongs to one visit in one [instance's configuration](configuration.md). Which other values belong to that visit?
