---
type: Fault
title: The private image has no valid signature
description: The server refuses afakt's private image, because the publisher's signature is missing, lost, or not valid.
x-afakt-id: 01map78sswf9h8e3nvcexfk49w
x-afakt-fault-status: approved
generated:
  by: antigravity/gemini-helium
  at: "2026-12-25T09:10:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/server/server_internal_test.go#TestImagePull"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/private_test.go#TestPrivateFailure"
    shows: stand-in
  - test: "internal/adapter/outbound/releasebundle/releasebundle_test.go#TestImageSignature"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageSignatureUnavailable"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPrivateImageRefused"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/private.go
    names: [Fetch, failure]
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchPrivate, naming]
  - file: internal/adapter/outbound/vmimage/image.go
    names: [checkSigner, ErrSignatureGone, ErrTooManySignatures]
  - file: internal/adapter/outbound/releasebundle/releasebundle.go
    names: [VerifyImage]
---

# The private image has no valid signature

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A workflow in a private repository publishes and signs afakt's image with the agents. Each pull by the server [checks that signature](../architecture/workloads/container-images.md#signature-of-the-private-image) before any part of the image arrives.

## Effect

The server doesn't download the image, so `create` and `run` can't start a workload from it, even if it's already in the cache. A named worker still starts agents from its computer's cache, because it doesn't ask the server or check the signature. Running workloads aren't affected. Severity is 3, because the publisher has to sign the image again or publish a new one.

## Cause

- The workflow stopped between the upload and the signature.
- Somebody else pushed an image to the package.
- The registry lists a signature and doesn't have it anymore.
- Somebody added signatures until the image had more than 16. Past that limit, afakt reads none of them.

The probability is a guess, because nobody has seen it in use. Reproduced on a Mac with the committed tests, whose registry is a stand-in.

## Prevention

None on afakt's side.

## Detection

The pull fails with status 502, `ImageNotSigned`, and `The server couldn't verify the publishing workflow's signature`. `create` and `run` show `image-not-signed`, with the image's name in front of the message. In `create` and `run`, similar failures have codes of their own:

- `image-not-found`: the registry has no such tag or digest.
- `image-pull-failed`: the download or the check itself failed, such as when the disk is full or `sigstore` doesn't answer. That leaves open whether the signature is good.

## Handling

### What afakt does

The server's pull stops before any part of the image arrives. Each pull repeats the check, also for an image in the cache.

### What to do

Look at the last run of the workflow `afakt-workload-agents.yml` in `tbhb-dev/tbhbdev-private`, and run it again if it failed. If it succeeded, find out who pushed the image before you use it.

Another signature on the same image doesn't help if it has more than 16 already, or if the registry has lost one. Publish a new image then. Starting the workflow again publishes nothing while `latest` has the same content. The “Take an image back” section of `docs/runbooks/afakt-workload-agents.md` in `tbhb-dev/tbhbdev-private` moves `latest` back. It also turns off the workflow and deletes the bad image. The new image needs another digest, so the workflow has to build it from a newer commit of afakt's `main` that passed CI.

### Not built yet

Nothing.
