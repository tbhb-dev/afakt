---
type: Fault
title: Something interrupts an update script
description: An update stops partway. The next run recovers the Docker server, while a worker can still need a restart.
x-afakt-id: 01mamxr859fhh8t84w8cm9kx00
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: update
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: recover
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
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
| [Updater](../../../../../systems/updater.yaml) | Recover | 2 | 2 | 4 | Reproduced | No |

Python scripts update the Docker server and the workers. The server script records the target tag so it can finish an interrupted switch. The worker script can leave a new program in place before the service starts it.

## Effect

- **Server:** the new container can start while `.env` still names the old version. If Docker was still replacing the container, the server can be down. The next run, about two minutes later, puts either right.
- **Worker on Linux or a Mac:** the old worker keeps running until the next release, although the new program is in place. Nobody finds out before the next restart if that program doesn't work.
- **Worker on Windows:** the script stops the worker before it replaces the program. If the interruption comes after the replacement, the worker stays off until someone starts it, the computer restarts, or the next release comes.

Severity is 2, because a worker can stay off until a person starts it, without a loss.

## Cause

The computer restarts, or someone stops the update.

- **Server:** this happens after the script records the target tag, and before it saves the version or finishes going back to the old one. Each start can take up to 100 seconds there.
- **Worker:** it's the moment between the new file and the restart. If the new program doesn't work, the 15 seconds after the restart count too. An interruption then keeps the script from putting the old program back.

Reproduced at `00763aa28` with the real scripts and `SIGTERM`. Stand-ins took the place of Docker, Git, and the service manager. The case on Windows comes from a test at `5d711b36b` on Linux, with stand-ins for the download and the service. What happens in the 15 seconds comes from reading the code. Nobody has tried any of this on a real installation. Probability is 2, a guess.

## Prevention

None.

## Detection

- **Server:** `pending-update` beside `.env` records the target tag. If the target is already healthy on the next run, the journal of `afakt-update.service` says `Finished interrupted update to` followed by the tag.
- **Worker:** nothing. The next run exits with status 0. `afakt-worker --version` shows the new version, although the old one runs, or none on Windows.

Both leave a folder whose name starts with `tmp`, beside `.env` or beside the program.

## Handling

### What afakt does

- **Server:** if the container matches `pending-update` and passes its health check, the script saves its tag to `.env` and rotates the rollback image. It then removes the record. If the server is still starting or has stopped, the script can retry the update and roll back if startup fails. Tests in `deploy/compose/server/test_update.py` interrupt the updater with `SIGTERM` during startup and rollback.
- **Worker:** the script takes the update for finished, because the program already has the new version. It doesn't look at whether the worker runs.

If the interruption comes earlier, such as during the download, the next run starts the update again.

### What to do

- **Server:** let the timer run the updater again. If it reports `Healthy server's image differs from .env`, check the journal and run `docker compose ps` in `/etc/afakt/server`. Confirm the running image before reconciling `.env`. Check whether [the database supports the older version](server-older-than-database.md) before attempting a downgrade.
- **Worker:** a restart can end a run that the worker still has, so wait for that run first.
  - **Linux:** run `systemctl --user restart afakt-worker`.
  - **Mac:** run `launchctl kickstart -k "gui/$(id -u)/dev.afakt.worker"`.
  - **Windows:** run `Start-Service afakt-worker` if the service is off.

If the new worker program doesn't work, put `afakt-worker.previous` from the same folder back in its place. The next run then tries the release again, and goes back by itself if it fails.

Once no update is running, delete the `tmp` folder.

### Not built yet

The plan is that `afaktup` replaces the script for workers.
