---
type: Security Control
title: "Signature on the private image (C15)"
sidebar:
  order: 15
description: "The server downloads the private image only with a signature of afakt's publishing workflow."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
x-afakt-id: 01maq2x1j1fmtaabn9bffhmv92
x-afakt-label: C15
x-afakt-tested: automated
x-afakt-relations:
  mitigates:
    - ../threats/unpublished-image.md
x-afakt-code:
  - file: internal/adapter/outbound/releasebundle/releasebundle.go
    names: [imageIdentity, VerifyImage]
  - file: internal/adapter/outbound/vmimage/private.go
    names: [Fetch]
x-afakt-requirements:
  - id: only-the-publisher
    text: A signature by another workflow, from another branch, or for another image doesn't count.
    evidence:
      - test: internal/adapter/outbound/releasebundle/releasebundle_test.go#TestImageSignature
        shows: stand-in
  - id: nothing-arrives
    text: An image without a good signature doesn't get into the cache, not even in part.
    evidence:
      - test: internal/adapter/outbound/vmimage/image_test.go#TestImageSignatures
        shows: stand-in
      - test: internal/bootstrap/server/imagepulls_internal_test.go#TestImagePull
        shows: stand-in
  - id: every-pull
    text: The server checks the signature on every download, also for an image in the cache.
    evidence:
      - test: internal/adapter/outbound/vmimage/image_test.go#TestImageSignatureOfCachedDigest
        shows: stand-in
      - test: internal/adapter/outbound/vmimage/private_test.go#TestPrivate
        shows: stand-in
---

# Signature on the private image (C15)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R4](../threats/unpublished-image.md) | Yes |

## How it works

The workflow that publishes afakt's private image also signs it. The server turns a tag into a digest, and fetches the signatures for that digest. If one of them comes from `afakt-workload-agents.yml` on `main` of `tbhb-dev/tbhbdev-private`, it downloads the image. Otherwise it stops there.

[Signature of the private image](../../architecture/workloads/container-images.md#signature-of-the-private-image) lists every part of the check.

## Requirements

| What must be true | Tests |
| --- | --- |
| A signature by another workflow, from another branch, or for another image doesn't count. | `TestImageSignature` |
| An image without a good signature doesn't get into the cache, not even in part. | `TestImageSignatures`, `TestImagePull` |
| The server checks the signature on every download, also for an image in the cache. | `TestImageSignatureOfCachedDigest`, `TestPrivate` |

## Limits

- It covers the private image when the server downloads it. For the private image, `create` and `run` ask the server each time. A named worker reads only its own cache and doesn't check the signature ([C10](image-digests.md)). It starts whatever image the cache has under the digest of the launch. A cached digest under another name starts without the check.
- A signature says who published an image, and not that it's the newest one. Someone who can move the tag can bring back an older image.
- Whoever can change `main` of the publishing repository can sign an image.
- If `sigstore` doesn't answer, the server uses the keys that it saved earlier, until they expire. It then misses a key that `sigstore` has withdrawn since.
- The tests don't have a signature of the private image itself. `TestImageSignature` uses the signature of another afakt image.

## Source files

`VerifyImage` in [`releasebundle.go`](../../../../../../../../internal/adapter/outbound/releasebundle/releasebundle.go) checks the signature, and `Fetch` in [`private.go`](../../../../../../../../internal/adapter/outbound/vmimage/private.go) downloads the image.
