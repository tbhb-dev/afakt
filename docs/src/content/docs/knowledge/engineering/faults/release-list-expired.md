---
type: Fault
title: The signed list of releases has expired
description: The list of releases that afaktup downloads isn't valid anymore, so new versions don't arrive.
x-afakt-id: 01mamxr85fewnsadmq5r954w7j
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: check-release
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/releasefeed/releasefeed_test.go#TestReaderTellsTheFailuresApart"
    shows: stand-in
  - test: "internal/cmd/afaktup/afaktup/releases_test.go#TestCheckShowsBothTimesOfAnExpiredList"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/releasefeed/releasefeed.go
    names: [refresh, classify, expired]
  - file: internal/adapter/outbound/releaselist/releaselist.go
    names: [Renew]
---

# The signed list of releases has expired

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 1 | 3 | 3 | Reproduced | Stand in |

A signed list says which release is the newest. Its shortest signature lasts one day, so that nobody can hide a new release for longer than that. A job signs the list again when that signature is more than six hours old.

## Effect

New versions don't arrive, and a new computer can't install afakt. Severity is 1, because an installed version keeps working.

## Cause

- **Nobody signed the list again.** The job is the workflow `afakt list` in the repository `tbhb-dev/releases`. It failed or didn't start for about 18 hours. It also fails while a new release doesn't pass its checks.
- **The computer's clock is wrong.** If it runs a day fast, each list looks expired.

Reproduced at `00763aa28` with a list on a local web server, 24 hours after its signature. A list from 30 hours ago stood for a clock that's 30 hours fast. Probability is 3, a guess, because the job needs services on the internet, and those have outages.

## Prevention

The job renews the list without a new release. A timer starts it every 15 minutes, and the next run makes up for a failed one. GitHub's own schedule starts it too, but can be late.

## Detection

The check fails with `the release list has expired`. The error then has the time on the computer, in UTC. In most cases it also has the time until which the list was valid. It leaves that time out when only a file that lists the releases has expired.

Maintainers hear about it earlier. Grafana alerts them before the list expires if the renewal keeps failing or its timer stops.

## Handling

### What afakt does

`afaktup` doesn't use an expired list, and leaves the installation alone. The next check works again once there's a new list.

A clock that was wrong can also leave a wait after a failed update far in the future. `afaktup update` ignores a wait that's more than an hour ahead.

### What to do

Compare the computer's time in the error with a clock that you trust. If they differ, correct the computer's clock, and run `afaktup check` again. Otherwise wait for a new list, or tell the maintainer of the releases.

A maintainer looks at the latest runs of the workflow `afakt list` in `tbhb-dev/releases`. If one failed, fix the cause that its log shows. If none ran, start it by hand.

### Not built yet

Nothing.
