---
base: main
draft: false
---

# feat(workload): decode caller specifications and fill defaults

## Why

Callers need a workload specification they can decode and resolve before building the boot record. See tbhb-dev/afakt#511.

## Behavior change

The package now decodes a JSON workload specification. An unknown field is an error that names it, and that covers the fields that aren't supported yet. Trailing data fails too. Input over the byte or list limit fails as well.

Resolution fills in the defaults for each workload type, including the restart policy and default container. An init container with the always restart policy counts as a sidecar.

Semantic validation follows in a second pull request stacked on this one, to keep each under the size limit.

## Decisions

The decoder accepts at most 1 MiB of JSON and 128 entries per list. It reports every list over the limit at once.

## Verification

The workload package tests cover strict decoding, defaults for all workload types, resolution idempotence, and JSON round trips.
