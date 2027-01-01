---
type: CLI Reference
title: af-next-auth-status(1)
description: Show the sign-in on this computer.
sidebar:
  label: af-next auth status
  order: 2.2
tags: [af, cli, credentials]
status: draft
x-afakt-paths:
  - internal/modules/identity/internal/cli/af/auth/status/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-auth-status(1)

## Name

af-next-auth-status - show the sign-in on this computer

## Synopsis

```text
af-next auth status [--json]
```

## Description

See where this computer signed in, when the certificate expires, and whether it has expired. The output includes the server address, trust domain, SPIFFE ID, computer name, and key location. Any agent attributes come from this shell.

Run this command offline or inside a workload. In a workload it reports the use of the workload identity. Elsewhere it reads the saved sign-in and leaves the private key untouched.

## Options

`--json`
: Write the sign-in state and its available fields as JSON.

## Exit status

`0`
: The command showed the status or help.

`1`
: The command couldn't read the saved sign-in.
