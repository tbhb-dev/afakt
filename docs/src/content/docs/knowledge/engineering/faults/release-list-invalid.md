---
type: Fault
title: The signed list of releases is wrong
description: afaktup refuses the list of releases that it downloads, so it can't check, install, or update.
x-afakt-id: 01maykq27bfnbrfmncsmnwt9da
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:20:32Z"
x-afakt-fault-step: check-release
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/releasefeed/releasefeed_test.go#TestReaderRefusesAnOlderList"
    shows: stand-in
  - test: "internal/adapter/outbound/releasefeed/releasefeed_test.go#TestReaderTellsTheFailuresApart"
    shows: stand-in
  - test: "internal/adapter/outbound/releasefeed/expired_test.go#TestReaderShowsNoDateThatNobodySigned"
    shows: stand-in
  - test: "internal/adapter/outbound/releasefeed/expired_test.go#TestReaderRefusesAListWithoutARelease"
    shows: stand-in
  - test: "internal/app/update/check_test.go#TestInvalidNewestVersion"
    shows: stand-in
  - test: "internal/app/update/check_test.go#TestCheck"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestCheck"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/releasefeed/releasefeed.go
    names: [Newest, refresh, classify, newest]
  - file: internal/adapter/outbound/releasefeed/state.go
    names: [repair, notOlder]
  - file: internal/app/update/check.go
    names: [newest]
  - file: internal/app/update/update.go
    names: [Update, unread]
---

# The signed list of releases is wrong

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 2 | 2 | Reproduced | Stand in |

A signed list says which release is the newest. `afaktup` keeps a copy of it, and refuses a list with a wrong signature, one that's older than that copy, one without a release, and one whose newest version it can't compare. A list that's too old to use is [a fault of its own](release-list-expired.md).

## Effect

`afaktup check`, `install`, and `update` stop before they download a release. New versions don't arrive, and a new computer can't install afakt. An installed version keeps working. Severity is 1.

## Cause

- **A wrong signature.** Something damaged or changed a file of the list, or a key that the root file doesn't trust signed it.
- **Something else answers for the list.** A sign-in page of a public network, or a proxy, sends a web page or a file over its size limit.
- **An older list.** A cache or mirror serves old files, the published list went back to an earlier state, or someone tries to hold this computer on an old release.
- **A list without a release.** The list has no entry, or its entries don't describe a release.
- **A wrong version.** `afaktup` can't compare the newest version with yours if it lacks the leading `v` or has characters that don't belong in a version. The job that signs the list only checks that there's a version.

Reproduced at `f4a7102c8` with the command code of `afaktup`, a list and a registry on local servers, and temporary home folders. A stand-in gave the wrong answer for each cause. That included a changed file and a web page. It also included a file over its limit, an earlier copy of the list, both kinds of list without a release, and two wrong versions. Nobody has seen any of them in use. Probability is 2, a guess.

A lower version in a newer list isn't this fault. That's meant: `afaktup` never moves a command to an older release on its own. `check`, `update`, and `install` then succeed and keep the installed version, though `check` shows the lower one as the newest. You can't ask `afaktup` for an older release.

## Prevention

Only the online key can put a release into effect. Each copy that `afaktup` accepts expires within a day. That limits how long an old list is useful to an attacker, and on a computer that has seen a later one, the stored copy stops it at once.

You lose that second protection if you delete the folder `state/releases`, and a new computer doesn't have it yet. In both cases, `afaktup` accepts any list that has good signatures and hasn't expired. At `f4a7102c8`, deleting the folder made `check` accept the older list that it had refused before.

## Detection

For a wrong signature, list, or file, the command fails with status 1, and standard error has `the release list or its signatures are wrong`, followed by the reason:

- **A signature:** `unsigned metadata error`, with `not enough signatures` and the file.
- **A web page:** `invalid character '<' looking for beginning of value`.
- **A file over its limit:** `download length mismatch error`.
- **An older list:** `bad version number error`, then either `new timestamp version` with two numbers, or `older than the list seen before`.
- **No release:** `no list of releases`. With an empty list, `target dev/latest.json not found` follows.

The words `no list of releases` also come before the reason when the file that lists the releases has a wrong signature or is older.

A wrong version gives `invalid release version`, with the version in quotes.

On a computer without afakt, `afaktup update` says that afakt isn't installed, and doesn't mention the list.

## Handling

### What afakt does

It leaves the installation alone. A list that it can't use doesn't start a wait. The next run reads it again. `afaktup update` also writes the reason into the record of its last run. While it waits before it tries a failed release again, the record keeps the reason of that failure. The new one is then only on the terminal. It removes a stored file of the list that it can't parse, and downloads that file again.

### What to do

1. On a public network, open a web page and sign in, or use another network. Look for a proxy or a filter that changes downloads.
2. Run `afaktup check` again later.
3. If the error stays, keep the installed version, and tell the maintainer of the releases. A maintainer checks the files of the published list and the history of the repository that serves it, then publishes a correct list.

Don't delete `state/releases` in [the folder of `afaktup`](../../../manual/reference/commands/afaktup/afaktup-install.1.md#description) to get past the error. That removes the protection from an older list, and also the newer root keys that `afaktup` has stored. If a maintainer confirms that the published list went back, wait for a corrected one.

### Not built yet

The plan is that `afaktup` refuses to go on when it loses its stored copy of the list without expecting to.
