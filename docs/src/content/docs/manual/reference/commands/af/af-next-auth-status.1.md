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

Run this command offline or inside a workload. In a workload it reports the use of the workload identity. Elsewhere it reports the recorded key location without checking whether the key is still there.

If the computer has no sign-in, run `af-next auth login`.

## Options

`--json`
: Write the sign-in state and its available fields as JSON.

## JSON output

The result is one object. `schema_version` is `v1`. `state` is one of the following values.

| State | Meaning |
| --- | --- |
| `signed-in` | The saved certificate has yet to expire. |
| `sign-in-expired` | The saved certificate has expired. |
| `not-signed-in` | This computer has no saved sign-in. |
| `workload` | `af-next` uses the workload's identity. |

| Field | When present and what it contains |
| --- | --- |
| `address` | The server address for a saved sign-in. |
| `trust_domain` | The trust domain for a saved sign-in. |
| `id` | The SPIFFE ID for a saved sign-in. |
| `computer` | The computer name for a saved sign-in. |
| `key` | The recorded key location for a saved sign-in. |
| `expires_at` | The saved certificate's expiry time in RFC 3339 format, in UTC. |
| `hint` | `af-next auth login` when the state is `not-signed-in`. |
| `agent` | When available, the detected `harness` and any detected `session`, `subagent`, `model`, `effort`, and `surface`. |

## Exit status

`0`
: The command showed the status or help.

`1`
: The command failed, for example because it found a damaged sign-in.

`2`
: The caller interrupted the command.
