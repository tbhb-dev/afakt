---
type: Fault
title: The guest can't install a workload's trust bundle
description: The guest can't read the image's system trust bundle or write the workload's certificates.
x-afakt-id: 01mb3nfdw9fp8vr4ez0cdk2bhb
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2026-12-30T14:28:00Z"
x-afakt-fault-step: boot
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/modules/workloads/internal/guest/runtime/settings_linux_test.go#TestCertificateCutOff"
    shows: stand-in
  - test: "internal/modules/workloads/internal/guest/runtime/settings_linux_test.go#TestInvalidImageRoots"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/modules/workloads/internal/guest/runtime/settings_linux.go
    names: [writeCertificate, fillCertificates, imageRoots]
---

# The guest can't install a workload's trust bundle

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 1 | 2 | Read in code | Stand in |

The guest installs the trust bundle before it creates the container.

## Effect

The guest refuses to create the container. Its command never starts.

## Cause

The guest can't read the image's system bundle as a regular file, or its disk refuses a certificate write. Tests put a pipe at a bundle path and make writes to both certificate files fail.

The probability is a guess.

## Prevention

The guest resolves the image's trust bundle paths within the image. If these paths are all absent, the bundle contains the workload's authority alone.

## Detection

The create request returns an error starting with `write /usr/lib/afakt/container/ca/afakt.pem:`. The rest of the message identifies the failed read or write.

## Handling

### What afakt does

The guest removes any partially installed certificate files and returns the error before it asks containerd to create the container.

### What to do

Check the image's trust bundle file and the guest disk. Try a new workload with a readable image and enough disk space.

### Not built yet

The supervisor has yet to use this guest API.
