---
type: Security Control
title: "Digests on each image (C10)"
sidebar:
  order: 10
description: "afakt checks the VM image against its digest before every boot, and a container image when it makes a disk from it."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gsmepnb18m6ytn926ab
x-afakt-label: C10
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/unpublished-image.md
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/cache.go
    names: [Place, give, verify]
  - file: internal/adapter/outbound/vmimage/archive.go
    names: [Unpack]
x-afakt-requirements:
  - id: cached-copy
    text: The command replaces a cached part that doesn't match its digest with a new download.
    evidence:
      - test: internal/adapter/outbound/vmimage/cache_test.go#TestDamaged
        shows: stand-in
  - id: archive
    text: A downloaded VM archive that doesn't match its digest stops the launch.
    evidence:
      - test: internal/adapter/outbound/vmprovider/stage_test.go#TestWrongDigestStopsLaunch
        shows: stand-in
  - id: manifest
    text: A VM manifest that doesn't match its digest stops the launch.
    evidence: []
  - id: container-image
    text: A container image that doesn't match its digest stops the launch.
    evidence:
      - test: internal/adapter/outbound/vmimage/image_test.go#TestImageWrongDigest
        shows: stand-in
---

# Digests on each image (C10)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R4](../threats/unpublished-image.md) | In part |

## How it works

Each `afakt` names its VM image by digest. For the container image, `afakt` resolves a tag once and fetches by digest from then on, so it doesn't matter if somebody moves the tag during a download. Before the boot, it checks each manifest, the VM archive, each file in that archive, and each part of the container image.

It checks each cached part again on every use, and fetches a damaged one again. It removes a VM archive from the cache if its files fail their checks.

## Requirements

| What must be true | Tests |
| --- | --- |
| The command replaces a cached part that doesn't match its digest with a new download. | `TestDamaged` |
| A downloaded VM archive that doesn't match its digest stops the launch. | `TestWrongDigestStopsLaunch` |
| A VM manifest that doesn't match its digest stops the launch. | None |
| A container image that doesn't match its digest stops the launch. | `TestImageWrongDigest` |

## Limits

- The digest of the container image comes from the same registry as the image. It doesn't show who published the image.
- A file named `digest` in the folder where `afakt` keeps its disks turns these checks off. Tests that prepare their own images use it.
- CI signs the images. For afakt's private image, `create` and `run` ask the server to check the signature before each start ([C15](private-image-signature.md)). A named worker and starts from other images don't check a signature.
- The guest mounts a disk that the computer made from the container image and kept in the cache. A later workload with the same layers uses that file without another check of it or of the layers.
- The tests use a registry inside the test. `TestImageWrongDigest` also sends a wrong manifest for a container image, and no test sends a wrong VM manifest.

## Source files

[`cache.go`](../../../../../../../../internal/adapter/outbound/vmimage/cache.go) and [`archive.go`](../../../../../../../../internal/adapter/outbound/vmimage/archive.go). `TestDamaged` in [`cache_test.go`](../../../../../../../../internal/adapter/outbound/vmimage/cache_test.go), `TestImageWrongDigest` in [`image_test.go`](../../../../../../../../internal/adapter/outbound/vmimage/image_test.go) and `TestWrongDigestStopsLaunch` in [`stage_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/stage_test.go) check them.
