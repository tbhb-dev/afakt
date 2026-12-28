---
type: Fault
title: A downloaded release is wrong
description: afaktup refuses a release with a wrong signature or a wrong archive.
x-afakt-id: 01maykq27fedr91r5t44rjyme4
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:20:32Z"
x-afakt-fault-step: download-release
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/releasebundle/releasebundle_test.go#TestVerify"
    shows: stand-in
  - test: "internal/app/update/install_test.go#TestInvalidSignatureNeverDownloads"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestArchive"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestArchiveDiffersFromList"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestMissingLayerNamesLayer"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/add_test.go#TestRefusedArchives"
    shows: stand-in
  - test: "internal/adapter/outbound/installation/add_test.go#TestAddChecksTheVersion"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallKeepsWhatWorks"
    shows: stand-in
  - test: "test/e2e/afaktup/update_test.go#TestBrokenReleases"
    shows: stand-in
  - test: "test/e2e/afaktup/update_test.go#TestChangedArchive"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/releasebundle/releasebundle.go
    names: [Verify, check]
  - file: internal/adapter/outbound/bundlefetch/fetch.go
    names: [Signature, Archive, find, save]
  - file: internal/adapter/outbound/installation/archive.go
    names: [Unpack, extract, plain]
  - file: internal/adapter/outbound/installation/add.go
    names: [Add]
  - file: internal/app/update/install.go
    names: [add]
---

# A downloaded release is wrong

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

Before it installs a release, `afaktup` checks what it gets from the registry. The signature of the release workflow has to fit the listed digest. Then come the file's digest and size. Last, the archive can have only plain files.

## Effect

The release isn't installed, and the version that you had keeps working. A new computer can't install afakt until a good release is out. Severity is 1.

## Cause

- **Wrong signature.** A damaged signature fails, as does one for other bytes or another commit. `afaktup` accepts only the signature of the release workflow on `main`.
- **Wrong digest or size.** A registry, proxy, or network can change the file. In other cases, the list has the wrong digest.
- **Missing file.** For this system, the registry doesn't have the archive or the signature.
- **Unsafe archive.** Examples are a file in a folder or above it, a link, two names that differ only in case, and a name with characters that aren't allowed. An archive with more than 1 GiB or without any file counts too, as does an incomplete one or one that isn't in the `gzip` format.
- **Long version.** A version of more than 100 characters doesn't fit the name of a folder.

Reproduced at `f4a7102c8` with the command code of `afaktup`, a list and a registry on local servers, and temporary home folders. In that trial, a stand-in refused a signature, and a byte of the file changed. Unsafe names, an empty archive, and a long version also failed. For each kind of wrong signature, the message comes from the real check with a test copy of the signature service, not from a published release. Reading the code is the only proof for the other archives, a missing file, and the limit of 1 GiB. Nobody has seen any of them in use. Probability is 2, a guess.

A full disk during unpacking isn't this fault. See [the disk is full](mac-disk-full.md).

## Prevention

`afaktup` checks the signature before it downloads the large file. A wrong one never costs that download. It unpacks into a separate folder, and moves it into place only when all files are there.

## Detection

The command fails with status 1. Standard error has `install` or `update to` with the version, then one of these:

- **A signature:** `verify signature:` and the reason, such as `artifact does not match digest`, `no matching CertificateIdentity found`, or `transparency log signature does not match`. If the list doesn't give a full commit, the error is `release can't be verified`.
- **A digest, a size, or a missing file:** `invalid release bundle`, such as with `got` and `want` followed by a size and a digest, or `missing` and the filename.
- **An archive:** `not a bundle of afakt`, such as with `unexpected entry` and the name, `unexpected EOF`, or `it unpacks to more than` and the limit in bytes.
- **A long version:** `not the name of a version`.

`afaktup check` verifies only the signature. It fails for a wrong signature. It still says that an update is out for a wrong file or archive.

A failure to get the public keys of the signature service isn't a wrong signature. See [the release servers don't answer](release-services-unreachable.md).

## Handling

### What afakt does

It deletes what it downloaded and unpacked, and leaves the installed version. `afaktup update` waits 10 minutes before it tries that release again, and after more failures up to an hour. A newer release doesn't wait. `afaktup install` doesn't wait either.

### What to do

1. Run `afaktup install` once, to rule out a damaged download. If the computer uses a proxy or a filter, try without it.
2. If the error stays, keep the installed version, and wait for the next release.
3. Tell the maintainer of the releases about a wrong signature or an unsafe archive. Don't install that release by hand.

### Not built yet

Nothing.
