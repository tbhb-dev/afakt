---
type: Fault
title: Something interrupts an update script
description: An update stops partway. The next run recovers the Docker server, while a worker can still need a restart.
x-afakt-id: 01mamxr859fhh8t84w8cm9kx00
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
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

Python scripts update the Docker server and the workers. The server script records the target tag so it can finish an interrupted switch. The worker script can leave a new program in place before the service starts it.

## Effect

- **Server:** the new container can start while `.env` still names the old version. The next run brings them into agreement.
- **Worker on Linux or a Mac:** the old worker keeps running until the next release, although the new program is in place. Nobody finds out before the next restart if that program doesn't work.
- **Worker on Windows:** the script stops the worker before it replaces the program. After that, the worker stays off until someone starts it, the computer restarts, or the next release comes.

Severity is 3 because an interrupted worker update can still require a person to start or restart the service.

## Cause

The computer restarts, or someone stops the update.

- **Server:** it has to happen after the new container started and before the script saves the version. The script waits up to 100 seconds for the new server there.
- **Worker:** it's the moment between the new file and the restart.

Reproduced at `00763aa28` with the real scripts and `SIGTERM`. Stand-ins took the place of Docker, Git, and the service manager. The case on Windows comes from a test at `5d711b36b` on Linux, with stand-ins for the download and the service. Nobody has tried any of this on a real installation. Probability is 2, a guess.

## Prevention

None.

## Detection

- **Server:** `pending-update` beside `.env` records the target tag. If the target is already healthy on the next run, the journal of `afakt-update.service` says `Finished interrupted update to` followed by the tag.
- **Worker:** nothing. The script exits with status 0. `afakt-worker --version` shows the new version, although the old one runs, or none on Windows.

Both leave a folder whose name starts with `tmp`, beside `.env` or beside the program.

## Handling

### What afakt does

- **Server:** if the container matches `pending-update` and passes its health check, the script saves its tag to `.env` and rotates the rollback image. It then removes the record. If the server is still starting or has stopped, the script can retry the update and roll back if startup fails. Tests in `deploy/compose/server/test_update.py` interrupt the updater with `SIGTERM` during startup and rollback.
- **Worker:** the script takes the update for finished, because the program already has the new version. It doesn't look at whether the worker runs.

If the interruption comes earlier, during the download, the next run starts the update again.

### What to do

- **Server:** let the timer run the updater again. If it reports `Healthy server's image differs from .env`, check the journal and run `docker compose ps`. Confirm the running image before reconciling `.env`. Check whether [the database supports the older version](server-older-than-database.md) before attempting a downgrade.
- **Worker:** restart the service `afakt-worker`, or start it if it's off. A restart ends the jobs that the worker is doing.

Then delete the `tmp` folder.

### Not built yet

The plan is that `afaktup` replaces the script for workers.
