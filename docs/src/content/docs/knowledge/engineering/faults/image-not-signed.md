---
type: Fault
title: The private image has no valid signature
description: afakt refuses its private image, because the publisher's signature is missing, lost, or not valid.
x-afakt-id: 01map78sswf9h8e3nvcexfk49w
x-afakt-fault-status: draft
generated:
  by: antigravity/gemini-helium
  at: "2026-12-25T09:10:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestPullImageUnsigned"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestPullImageFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/releasebundle/releasebundle_test.go#TestImageSignature"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSignatureUnavailable"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [PullImage, pullFailure]
  - file: internal/adapter/outbound/vmimage/image.go
    names: [checkSigner, ErrSignatureGone, ErrTooManySignatures]
  - file: internal/adapter/outbound/releasebundle/releasebundle.go
    names: [VerifyImage]
---

# The private image has no valid signature

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A workflow in a private repository publishes and signs afakt's image with the agents. Each pull [checks that signature](../architecture/workloads/container-images.md#signature-of-the-private-image) before any part of the image arrives.

## Effect

No new workload starts from that image, even if it's already in the cache. Running workloads aren't affected. Severity is 3, because the publisher has to sign the image again or publish a new one.

## Cause

- The workflow stopped between the upload and the signature.
- Somebody else pushed an image to the package.
- The registry lists a signature and doesn't have it anymore.
- Somebody added signatures until the image had more than 16. Past that limit, afakt reads none of them.

The probability is a guess, because nobody has seen it in use. Reproduced on a Mac with the committed tests, whose registry is a stand-in. No command of afakt calls the function yet.

## Prevention

None on afakt's side.

## Detection

The pull fails with `image-not-signed`. Similar failures have names of their own:

- `image-not-found`: the registry has no such tag or digest.
- `image-pull-failed`: the registry or `sigstore` didn't answer, which leaves open whether the signature is good.

## Handling

### What afakt does

The pull stops before any part of the image arrives. It never uses an image without the check.

### What to do

Look at the last run of the workflow `afakt-workload-agents.yml`, and run it again if it failed. If it succeeded, find out who pushed the image before you use it.

### Not built yet

The server exposes `POST /api/v1/image-pulls` on a Mac and passes `image-not-signed` with these steps. No workload command calls the route yet.
