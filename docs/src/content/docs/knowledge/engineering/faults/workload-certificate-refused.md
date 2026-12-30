---
type: Fault
title: A program refuses the workload's certificate
description: A program in a workload doesn't trust the workload's certificate authority, so it can't connect to a site whose credential afakt adds.
x-afakt-id: 01mb3taetme648n7z3820ftsqb
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T15:50:00Z"
x-afakt-fault-step: use-credential
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/supervisor/modelaccess.go
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
---

# A program refuses the workload's certificate

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | None | 2 | 3 | 6, critical | Assumed | No |

For a site with an entry in `credentials`, the workload proxy [ends the encrypted session itself](../../rfcs/0009-credential-brokering/requests.md#decrypted-connections). The program then sees a certificate from the workload's own authority.

## Effect

The program's connection to that site fails, also for public requests. Its other connections work. Severity is 2.

## Cause

- Like Java or Chromium, the program has a list of authorities of its own.
- It accepts only the site's own certificate.
- The spec or the image replaces a variable such as `SSL_CERT_FILE`, and the new file doesn't have the workload's certificate.
- The image has its list at an unusual path.

The probability is a guess.

## Prevention

The plan has the guest agent add the certificate to [each usual place](../architecture/workloads/container-images.md#certificates) before a container starts.

## Detection

None by afakt. The program shows an error of its own, such as `certificate signed by unknown authority` or `unable to get local issuer certificate`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

Once it's built, check these in the container, in this order:

1. `/.afakt/ca/afakt.pem` is there. It's the workload's certificate.
2. The image's list, `/etc/ssl/certs/ca-certificates.crt`, has that certificate too.
3. `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, and `NODE_EXTRA_CA_CERTS` point to files with it.
4. For a program with its own list, add the certificate there.

A program that accepts only the site's own certificate can't use the entry. Leave the entry out for that workload.
