<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Update a Linux server

Run the updater on a Compose installation in `/etc/afakt/server`, and use that same directory and default project name for the initial deployment. Keep the directory and files under root control. Use a regular, root-only `.env` based on `.env.example` with one unquoted `AFAKT_VERSION` line containing the current registry tag. The updater replaces this file after a successful health check.

Use Python 3.10 or newer, Git with SSH signature support, OpenSSH and Docker Compose v2 with `up --wait-timeout`. Check that the system service can read the Git repository and pull the server image without interaction. Keep the running image tagged locally for rollback. The signature authenticates the Git tag, but the updater doesn't check that the registry serves the image of that tag.

## Install the updater

From the repository root, install the updater as root.

```sh
install -m 644 ci/release/allowed_signers deploy/compose/server/update.py /etc/afakt/server/
install -m 644 deploy/compose/server/afakt-update.{service,timer} /etc/systemd/system/
systemctl daemon-reload
```

Add `update.alloy` to the Alloy configuration with the existing `loki.write.default` receiver. Give Alloy journal access and reload it. Then run `systemctl enable --now afakt-update.timer`. Check `journalctl -u afakt-update.service` and query Loki for `{job="afakt-update"}`.

## Choose a release

The timer checks every two minutes after the last run finishes. To select a release, put its full Git tag (including the plus sign) in `/etc/afakt/server/pin`. Remove the file to follow the highest numeric dev version again. An empty or malformed pin stops updates. Pin before registry pruning if the updater still needs to pull the release.

## During an update

Compose replaces the container during an update. Expect a short interruption.

Before replacing the container, the updater records the target tag in `pending-update`. If the new container passes its health check after an interruption, the next run uses that record to save the version and finish the update. The updater removes the record after completion or rollback.

After a successful update, the updater keeps the previous server image for rollback and records its tag in `rollback-image`. It removes the older rollback tag unless the server still needs it. Check the journal for cleanup errors. They don't stop the server.

## Outages

Not every unhealthy server needs a new release. NATS, PostgreSQL and Temporal run outside the server, so a replacement can't bring them back. Each time there's a server to replace, the updater first runs `/afakt server healthcheck` in its container.

When only checks of those three services fail, the journal says `Leaving the server as it is` and the run exits with status 0. A later run installs the waiting release once the server is ready. Without an answer, or with a failed check of the server's own files, the updater goes on as usual.

## Failed updates

If startup or saving the version fails, the updater starts the previous image from local storage and waits for health. It records the failed tag and pin status in `failed-tag`, unless an outage of NATS, PostgreSQL or Temporal made the new version fail. Automatic updates wait for a newer dev version. Changing, adding or removing a pin lets the updater try the selected release. To retry the same release manually, remove `failed-tag` after fixing the problem.

If the previous image doesn't start either, for example because the failed release changed the database, the journal says `Server is down`. The updater then installs the next newer release by itself. It does the same for any server that has no container, or whose health check hasn't passed for another reason than [an outage](#outages). Without a newer release, each run fails without a change. To keep a server stopped, first run `systemctl stop afakt-update.timer`.

If the server passes its health check with an image different from `.env`, the updater treats it as a manual change unless the image matches `pending-update`. If the updater refuses the change, check `journalctl -u afakt-update.service` and run `docker compose ps` in the install directory. Confirm which version should be running before reconciling `.env` with the server. Check database compatibility before changing the running image.

## Verify

From the repository root run `bazel test //deploy:server_update_test`. On a test server compare `docker compose ps` with the published image within ten minutes of a tag push. Pin that version through two more releases, remove the pin and check that the server catches up. Try an invalid pin to confirm that Loki shows the error and the server still passes its health check.
