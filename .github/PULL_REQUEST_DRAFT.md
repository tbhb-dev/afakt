---
base: main
draft: false
---

# feat(workload): check caller specifications and fill in defaults

## Why

Callers need a workload specification they can decode and resolve before building the boot record. See tbhb-dev/afakt#511.

## Behavior change

The API accepts JSON. It refuses unknown fields, trailing data, and inputs above the size limit. Resolution fills in the defaults for each workload type, including the restart policy and default container, and validation reports the paths of any invalid fields together. An init container can run as a sidecar with the always restart policy.

## Decisions

The decoder accepts at most 1 MiB of JSON and 128 entries per list. The duration limit is 365 days. The resource limits are 1 TiB of memory and 1024 virtual CPUs. The worker resolves images during admission.

## Verification

The workload package tests cover strict decoding, all workload types, semantic errors, resolution idempotence, and JSON round trips. The Bazel workload test passed. The decoder fuzz target passed a three-second run.
