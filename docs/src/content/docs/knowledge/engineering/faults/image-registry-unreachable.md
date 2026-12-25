---
type: Fault
title: The image registry doesn't answer
description: A new workload can't get its image, unless the image is on the Mac and the command names it by digest.
x-afakt-id: 01maff46vafx3rfw6vpayme9wk
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:50:00Z"
x-afakt-fault-step: fetch
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/vmimage/fetch_test.go#TestFetchCore"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/archive_test.go#TestArchiveFromCache"
    shows: stand-in
  - test: "internal/adapter/outbound/vmimage/image_test.go#TestImageDigestCachedOffline"
    shows: stand-in
  - test: "internal/adapter/outbound/vmprovider/images_test.go#TestPinnedImageGone"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/local_darwin_test.go#TestPullImageFailure"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/vmimage/fetch.go
    names: [resolve]
  - file: internal/adapter/outbound/vmimage/image.go
    names: [cachedDescriptor]
  - file: internal/adapter/outbound/vmprovider/images.go
    names: [fetchVM, fetchContainer]
  - file: internal/bootstrap/localworkload/local_darwin.go
    names: [PullImage, pullFailure]
---

# The image registry doesn't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

Each workload needs two images. The VM image belongs to the installed afakt, which knows its digest. The container image is afakt's own or the one from `--image`. For a container image with a tag, such as `latest`, `create` and `run` ask the registry for the current digest.

## Effect

No new workload starts from an image with a tag, though that image may already be on the Mac. That includes a `create` without `--image`. Running workloads aren't affected. Severity is 2.

## Cause

No network, or a registry outage. The probability is a guess, because nobody has counted.

A registry can also answer that it no longer has the VM image of an older afakt. That stops new workloads too, but only on a Mac without a copy.

## Prevention

- **The VM image** boots from the cache without the registry, once it's there.
- **A container image by digest** does too, such as `--image debian@sha256:` with the rest of the digest.
- **A container image by tag** always needs the registry.
- **afakt's private image** always needs it too, even by digest, because each pull checks the signature again. The check also needs the public keys of `sigstore`. afakt saves a copy of them, and uses it while it's valid. No command pulls this image yet.

## Detection

`create` fails, names the image it couldn't resolve, and says why. `run` returns 125. The original run change reproduced a dead proxy. The current command-line test uses a stand-in image error. If afakt resolved the image before, the error also says that `afakt` doesn't work offline yet.

For a missing VM image, the error is `the registry no longer has the VM image that this afakt boots`, with its name and `install a newer afakt`.

For the private image, the error is `image-pull-failed` with a reason in afakt's own words, such as `the registry or the download failed` or `Sigstore's trusted root can't be loaded`.

## Handling

### What afakt does

`create` fails. For a container image by tag, it doesn't use the saved image.

### What to do

Wait for the network, then run the command again. If the VM image is missing, install a newer afakt.

### Not built yet

Nobody has decided whether `create` should use the saved image when the registry is away.
