---
type: Fault
title: The release servers don't answer
description: afaktup can't reach the list of releases, the registry, or the signature service.
x-afakt-id: 01mamxr85hetz8xxa6t2hahh9s
x-afakt-fault-status: approved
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
  - test: "internal/adapter/outbound/releasefeed/releasefeed_test.go#TestReaderNamesHost"
    shows: stand-in
  - test: "internal/adapter/outbound/bundlefetch/fetch_test.go#TestErrorNamesHost"
    shows: stand-in
  - test: "internal/adapter/outbound/releasebundle/trust_test.go#TestTrustedRootNamesHost"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestInstallAndUpdate"
    shows: stand-in
  - test: "test/e2e/afaktup/install_test.go#TestInstallAfterADrop"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/releasefeed/releasefeed.go
    names: [DownloadFileContext, named]
  - file: internal/adapter/outbound/bundlefetch/fetch.go
    names: [Signature, Archive, save, name]
  - file: internal/adapter/outbound/releasebundle/trust.go
    names: [trustedRoot, named]
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [Classify]
  - file: internal/cmd/afaktup/afaktup/afaktup.go
    names: [Main]
---

# The release servers don't answer

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 3 | 3 | Reproduced | Stand in |

An update reads the signed list from a web server and the files from a container registry. A third service, `tuf-repo-cdn.sigstore.dev`, has the keys for the signatures. Each of them can be down.

## Effect

New versions don't arrive, and a new computer can't install afakt, until the service answers again. An installed version keeps working. Severity is 1.

A download that's slow but still moves can go on for six hours. An install or update holds its lock all that time. Another one says `waiting for another afaktup`, and gives up after ten minutes.

The new `afakt` is in place once its own trial passes, also on a first install. If the connection drops after that, during the trial of the new `afaktup`, only `afaktup` doesn't move to the new version.

## Cause

The computer is offline, a proxy or firewall blocks a service, or the service is down. Reproduced at `00763aa28` with the committed tests, which use local servers. Probability is 3, a guess, because laptops are often offline.

## Prevention

`afaktup` checks the signature before it downloads the large file, so it doesn't download anything in vain. For the signature, it saves a copy of the public keys and uses it while that's valid.

## Detection

| Service | Gives up after | Error |
| --- | --- | --- |
| List of releases | 30 seconds for each file | `could not download the release list` and the host in the reason |
| Registry | 30 seconds without a byte, or six hours for one file | One of the messages below |
| Signatures | One minute, if the saved copy isn't valid anymore | `get Sigstore's trusted root` and the host in the reason |

Each message about a failed download has the host of the server that failed. In an error about the list or the signatures, it can be part of an address, such as `Get "https://releases.tbhb.dev/afakt/metadata/2.root.json"`. After a redirect, only the host of the new address is there.

An error from the registry says what `afaktup` was downloading, then the host, and then the reason. The host is `ghcr.io`, or that of its storage, `pkg-containers.githubusercontent.com`:

- **No connection:** `download the signature: ghcr.io: the host name lookup failed`, `download the signature: ghcr.io: connection refused`, or `download the signature: ghcr.io: the connection failed`
- **No data for 30 seconds:** `download the signature: ghcr.io: no data arrived within the time limit`
- **A certificate that isn't trusted:** `download the signature: ghcr.io: the TLS certificate isn't trusted`
- **An error status:** `download the signature: ghcr.io: the registry answered`, with the status
- **A connection that's reset or breaks before the large file:** `download the signature: ghcr.io: unexpected EOF`
- **A connection that breaks during the large file:** `download: pkg-containers.githubusercontent.com: unexpected EOF`, or the same with `the connection failed` or `no data arrived within the time limit`

If a service fails during the trial of the new `afaktup`, the error has `try afaktup check of` with the version and the reason. The trial has one minute. If it takes longer, the reason is context deadline exceeded.

Each command of `afaktup` also ends after ten minutes, not counting the download of a release. That limit applies before the download, and again after it. The error then starts with `afaktup stopped after ten minutes`.

## Handling

### What afakt does

`afaktup` deletes the part that it downloaded. A failed download doesn't change the installed version. `afaktup` doesn't try again by itself. The next run starts the download from the beginning.

If the registry or the signature service fails, `afaktup update` refuses to try that release again for 10 minutes, and after more failures for up to an hour. A list of releases that it can't read doesn't start such a wait. On a Mac, `afaktup service enable updater` lets the system run `afaktup update` every five minutes, and each run follows the same rule.

### What to do

Check the connection. Then run the command again, or `afaktup install` if `afaktup update` still refuses to try, because `install` doesn't wait. If the certificate isn't trusted, look for a proxy or a filter that replaces it.

A download that needs more than six hours fails again on the same connection, so use a faster one. You can cancel it with Ctrl-C. The installed version still works afterward.

### Not built yet

Unattended scheduling for Linux and Windows isn't wired up yet.
