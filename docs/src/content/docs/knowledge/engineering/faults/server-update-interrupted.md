---
type: Fault
title: Something interrupts an update script
description: The script that updates a Docker server or a worker stops partway, and the next run doesn't finish the job.
x-afakt-id: 01mamxr859fhh8t84w8cm9kx00
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:59:00Z"
x-afakt-fault-step: update
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: deploy/compose/server/update.py
  - file: deploy/worker/worker_update.py
---

# Something interrupts an update script

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | No |

Python scripts update afakt today, one for the server in Docker and another for workers. Each has steps that belong together. An interruption leaves something else behind in each, and the fix differs too.

## Effect

- **Server:** the new version runs, but `.env` names the old one. The server works, and gets no more updates.
- **Worker on Linux or a Mac:** the old worker keeps running until the next release, although the new program is in place. Nobody finds out before the next restart if that program doesn't work.
- **Worker on Windows:** the script stops the worker before it replaces the program. After that, the worker stays off until someone starts it, the computer restarts, or the next release comes.

Severity is 3, because a person has to repair each of these.

## Cause

The computer restarts, or someone stops the update.

- **Server:** it has to happen after the new container started and before the script saves the version. The script waits up to 100 seconds for the new server there.
- **Worker:** it's the moment between the new file and the restart.

Reproduced at `00763aa28` with the real scripts and `SIGTERM`. Stand-ins took the place of Docker, Git, and the service manager. The case on Windows comes from a test at `5d711b36b` on Linux, with stand-ins for the download and the service. Nobody has tried any of this on a real installation. Probability is 2, a guess.

## Prevention

None.

## Detection

- **Server:** every two minutes, the journal of `afakt-update.service` says `Healthy server's image differs from .env`.
- **Worker:** nothing. The script exits with status 0. `afakt --version` shows the new version, although the old one runs, or none on Windows.

Both leave a folder whose name starts with `tmp`, beside `.env` or beside the program.

## Handling

### What afakt does

- **Server:** the script fails at each run, and doesn't change anything. If the new server later becomes unhealthy, the script installs the newest release again and repairs `.env` that way.
- **Worker:** the script takes the update for finished, because the program already has the new version. It doesn't look at whether the worker runs.

If the interruption comes earlier, during the download, the next run starts the update again.

### What to do

- **Server:** put the version that runs into `.env`. `docker compose ps` shows it. The README of the script goes back to the version in `.env` instead. Don't do that if the update changed the database, because [the old version refuses it](server-older-than-database.md).
- **Worker:** restart the service `afakt-worker`, or start it if it's off. A restart ends the jobs that the worker is doing.

Then delete the `tmp` folder.

### Not built yet

The plan is that `afaktup` replaces the script for workers. Nobody has decided how the script for the server should recover.
