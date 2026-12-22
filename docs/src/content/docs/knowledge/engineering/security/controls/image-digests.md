---
type: Security Control
title: "Digests on each image (C10)"
sidebar:
  order: 10
description: "afakt checks each image against a digest before every boot."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsmepnb18m6ytn926ab
x-afakt-label: C10
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/unpublished-image.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/images.sh
x-afakt-requirements:
  - id: archive
    text: A cached archive that doesn't match its digest stops the launch.
    evidence:
      - test: internal/adapter/outbound/vmprovider/images_test.go#TestCachedArchiveVerification
        shows: stand-in
      - test: internal/adapter/outbound/vmprovider/images_darwin_test.go#TestCorruptCacheStopsLaunch
        shows: stand-in
  - id: archive-removed
    text: The command deletes a cached archive that fails the check.
    evidence:
      - test: internal/adapter/outbound/vmprovider/images_darwin_test.go#TestCorruptCacheManagedRetry
        shows: stand-in
  - id: manifest
    text: A manifest that doesn't match its digest stops the launch.
    evidence: []
  - id: container-image
    text: A container image that doesn't match its digest stops the launch.
    evidence: []
---

# Digests on each image (C10)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R4](../threats/unpublished-image.md) | In part |

## How it works

`afakt` resolves the `latest` tag once, and fetches by digest from then on. Before the boot, it checks the manifest, the archive, and each file in the archive.

It checks a cached archive again each time, and deletes it if the check fails.

For the container image, `afakt` relies on the `oras` program to check what it downloads.

## Requirements

| What must be true | Tests |
| --- | --- |
| A cached archive that doesn't match its digest stops the launch. | `TestCachedArchiveVerification`, `TestCorruptCacheStopsLaunch` |
| The command deletes a cached archive that fails the check. | `TestCorruptCacheManagedRetry` |
| A manifest that doesn't match its digest stops the launch. | None |
| A container image that doesn't match its digest stops the launch. | None |

## Limits

- The digest comes from the same registry as the image. It doesn't show who published the image.
- A file named `digest` in the folder where `afakt` keeps its images turns these checks off. Tests that prepare their own images use it.
- CI signs the images, and `afakt` doesn't check the signature.
- Tests check the archive with the kernel and system disk. No test checks that `oras` refuses a container image that doesn't match.

## Source files

[`images.sh`](../../../../../../../../internal/adapter/outbound/vmprovider/images.sh). `TestCachedArchiveVerification` in [`images_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/images_test.go) and `TestCorruptCacheStopsLaunch` in [`images_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/images_darwin_test.go) check the archive. `TestCorruptCacheManagedRetry` in the second file shows that a later launch gets a new one.
