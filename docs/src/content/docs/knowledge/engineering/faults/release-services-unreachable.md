---
type: Fault
title: The release servers don't answer
description: afaktup can't reach the list of releases, the registry, or the signature service.
x-afakt-id: 01mamxr85hetz8xxa6t2hahh9s
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: download-release
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/releasefeed/releasefeed_test.go#TestReaderTellsTheFailuresApart"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestArchive"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestArchiveSilenceLimit"
    shows: stand-in
  - test: "internal/adapter/outbound/releasebundle/trust_test.go#TestTrustedRoot"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestInstallAfterADrop"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/releasefeed/releasefeed.go
    names: [DownloadFileContext]
  - file: internal/adapter/outbound/bundlefetch/fetch.go
    names: [Signature, Archive, save]
  - file: internal/adapter/outbound/releasebundle/trust.go
    names: [trustedRoot]
---

# The release servers don't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 3 | 3 | Reproduced | Stand in |

An update reads the signed list from a web server and the files from a container registry. A third service, `tuf-repo-cdn.sigstore.dev`, has the keys for the signatures. Each of them can be down.

## Effect

New versions don't arrive until the service answers again. The installed version keeps working. Severity is 1.

On a first install, a connection drop during the `afaktup` trial leaves `afakt` available if its trial passed.

## Cause

The computer is offline, a proxy or firewall blocks a service, or the service is down. Reproduced at `00763aa28` with the committed tests, which use local servers. Probability is 3, a guess, because laptops are often offline.

## Prevention

`afaktup` checks the signature before it downloads the large file, so it doesn't download anything in vain. For the signature, it saves a copy of the public keys and uses it while that's valid.

## Detection

| Service | Gives up after | Error |
| --- | --- | --- |
| List of releases | 30 seconds for each file | `could not download the release list`, with the reason |
| Registry | 30 seconds without a byte, or six hours for one download | `no data arrived within the time limit`, or a short reason |
| Signatures | One minute, if the saved copy isn't valid anymore | `get Sigstore's trusted root` |

A registry that sends a byte now and then reaches only the limit of six hours. The signature and the archive are separate downloads, so each has that limit. Until then, the update holds its lock, and other runs of `afaktup` wait.

## Handling

### What afakt does

`afaktup` deletes the part that it downloaded, and leaves the installed version alone. It doesn't try again by itself. The next run starts the download from the beginning.

`afaktup update` makes one attempt, and `afaktup service enable updater` runs it every five minutes where the system has a driver (today on a Mac). A list that `afaktup update` can't read doesn't start a wait. A download that fails starts a wait for that release.

### What to do

Check the connection and try again later. You can cancel a download that doesn't end with Ctrl-C, and afterward the installed version still works.

### Not built yet

Unattended scheduling for Linux and Windows isn't wired up yet.
