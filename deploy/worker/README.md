<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Run an afakt worker

Run these commands from `deploy/worker`. Install the release binary as `~/.local/bin/afakt` for the agent on Linux. On macOS install it as `~/Library/Application Support/dev.afakt/bin/afakt`. Windows uses the operator account and the paths below.

## Automatic updates

Install Python 3.10 or newer, Git, ORAS 1.3 and Cosign 3 on the scheduler's `PATH`. Give the worker account unattended read access to the Git repository and the `ghcr.io/tbhb-dev/afakt` package. On Linux use `/usr/bin/python3`. On Windows install Python for all users.

Every two minutes the updater selects the highest numeric dev tag. To pin a version, write its full Git tag including the plus sign to `~/.config/afakt/pin` on Linux, `~/Library/Application Support/dev.afakt/pin` on macOS, or `$env:ProgramData\afakt\bin\pin` on Windows. Use UTF-8 without a byte order mark. An invalid pin stops updates. Remove the file to resume. Switching versions requires a retained release with a Cosign bundle. Older releases lack these bundles.

The updater verifies the release workflow signature and checks the embedded version before replacing the binary. Expect a brief restart. If the process exits or changes during the first 15 seconds, the updater restores the old binary and restarts it. After rollback it skips that release until a newer one arrives or the pin changes. Remove `failed-tag` beside the pin to retry. If recovery fails, inspect the logs and check `afakt.previous` beside the binary.

## Prepare macOS VM launches

The worker fetches the VM and base images from public GHCR packages itself, so it needs no registry program and no sign-in. For `afakt workload --local`, the `afakt` command does the same. It fetches and verifies the images before it starts the workload supervisor, which fetches nothing. Both keep every download by digest in `~/Library/Caches/dev.afakt/`, and a later workload downloads only what changed. Nothing removes old entries. A fetch fails when no data arrives for 30 seconds, and working offline isn't supported. By default, afakt creates local disks under `~/Library/Application Support/dev.afakt/` on first use. With `AFAKT_STORAGE_ASSETS` set, `afakt server` keeps its SQLite database at `run/server.db` in that folder. Keep `scratch`, `workspace.ext4` and any `workspaces/` snapshots there.

Each new managed VM pulls `ghcr.io/tbhb-dev/afakt-vm-base-arm64:latest` on Apple silicon. An empty workspace image selects Alpine. Use `alpine` or `ubuntu` to select the latest published base for that distribution. The worker resolves the platform digest before boot. Running guests keep their own files. Custom digest references use the local `oci/` layout.

## Configure the connection

Create `~/.config/afakt/worker.env` on Linux or `~/Library/Application Support/dev.afakt/worker.env` on macOS with mode 600, or `$env:ProgramData\afakt\worker.env` on Windows after the preparation step below. Use UTF-8 with LF endings, one literal `NAME=value` per line, without quotes, shell expansion or `export`. Get values from the deployment inventory for this environment. Set `AFAKT_LINK_ADDRESS` to the address where the server accepts secure links in `host:port` form. The link also requires three absolute paths to PEM files readable by the service account. Set `AFAKT_LINK_CERT` to the client certificate, `AFAKT_LINK_KEY` to its private key and `AFAKT_LINK_CA` to the CA bundle that verifies the server. Protect the private key. These four link settings come only from the environment.

Set the Temporal endpoint and namespace to poll the compute queue. PostgreSQL and NATS are optional. Explicit flags after `afakt worker` override environment variables, which override TOML settings.

| Variable | Flag | Value |
| --- | --- | --- |
| `AFAKT_TEMPORAL_ADDRESS` | `--temporal-address` | Temporal host and port |
| `AFAKT_TEMPORAL_NAMESPACE` | `--temporal-namespace` | Namespace |
| `AFAKT_POSTGRES_URL` | `--postgres-url` | PostgreSQL URL |
| `AFAKT_NATS_URL` | `--nats-url` | Message bus URL |

With PostgreSQL, start or update the server first. Only the server migrates the database, and a worker that needs a newer version waits one minute, then exits.

Keep credentials out of URLs and arguments. Use `AFAKT_POSTGRES_PASSWORD_FILE` and `AFAKT_NATS_CREDENTIALS_FILE` for absolute paths to protected files. Restart after changing settings.

## Stopping

On a stop, the worker takes no new jobs and gives the running ones up to 45 seconds. It cancels the rest so that Temporal retries them, and exits. A job that ignores the cancellation ends with the process 10 seconds later. A second signal ends the worker at once. systemd and the Windows service wait 90 seconds before they end the process themselves, and launchd 60, the most that it allows. Stopping the worker doesn't wait for a running VM.

Hosts installed before this change need the new service definition. The automatic updater replaces the binary and leaves the service definition and the updater scripts alone, so repeat the install steps below:

- Linux: install `afakt-worker.service` and `worker_update.py` again, then run `systemctl --user daemon-reload`.
- macOS: run `launchctl bootout "gui/$(id -u)/dev.afakt.worker"`, then repeat the steps that copy, edit and bootstrap `dev.afakt.worker.plist`, and copy `worker_update.py` again. Without this, launchd ends a stopping worker after 20 seconds.
- Windows: stop the service and run `./install-worker.ps1 -Credential $credential` again, which regenerates the XML and copies the updater. Without this, WinSW ends a stopping worker after 15 seconds.

A shutdown of Windows itself gives services less time than this, so a reboot there can still cut jobs short.

## Linux and WSL2

Enable systemd in WSL2 first. The distribution must be running. Give the agent access to `/dev/kvm` through the device group and start a fresh session after group changes. The unit keeps the host devices visible. Enable user namespaces so systemd can isolate mounts.

Run as the agent. Linger starts the user manager at boot without a login. An administrator may need to enable it.

```sh
loginctl enable-linger "$USER"
install -m644 ../compose/server/update.py worker_update.py ~/.config/afakt/
install -Dm644 -t ~/.config/systemd/user afakt-worker.service afakt-worker-update.service afakt-worker-update.timer
systemctl --user daemon-reload
systemctl --user enable --now afakt-worker.service afakt-worker-update.timer
journalctl --user -u afakt-worker.service -u afakt-worker-update.service -f
```

Stop with `systemctl --user stop afakt-worker` and start with `systemctl --user start afakt-worker`. The unit retries every ten seconds after any exit, even during a prolonged outage.

## macOS

A LaunchAgent starts at the agent's GUI login after boot and ends at logout. Unattended startup requires automatic login. FileVault disables automatic login, so a user must log in after each reboot when FileVault is on. For virtualization, sign the workload helper on the Mac with `../../cmd/afakt-workload/sign.sh "$HOME/Library/Application Support/dev.afakt/bin/afakt-workload" --sign-only`. Install from the agent's GUI session. Use absolute paths for `launchd` logs.

```sh
support="$HOME/Library/Application Support/dev.afakt"
mkdir -p "$support/bin" ~/Library/LaunchAgents ~/Library/Logs/dev.afakt
plist="$HOME/Library/LaunchAgents/dev.afakt.worker.plist"
cp dev.afakt.worker.plist "$plist"
plutil -replace StandardOutPath -string "$HOME/Library/Logs/dev.afakt/worker.out.log" "$plist"
plutil -replace StandardErrorPath -string "$HOME/Library/Logs/dev.afakt/worker.err.log" "$plist"
launchctl bootstrap "gui/$(id -u)" "$plist"
printf '%s 600 5 10240 * BGN\n' "$HOME/Library/Logs/dev.afakt/worker.*.log" > "$support/newsyslog.conf"
cp dev.afakt.rotate.plist ~/Library/LaunchAgents/
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/dev.afakt.rotate.plist"
install -m644 ../compose/server/update.py worker_update.py "$support/"
cp dev.afakt.update.plist ~/Library/LaunchAgents/
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/dev.afakt.update.plist"
tail -F ~/Library/Logs/dev.afakt/worker.*.log
```

The rotation agent runs `newsyslog` as the user every five minutes. It keeps five archives per stream and rotates at 10 MiB. After rotation it signals the worker to exit so launchd reopens both log files.

Stop with `launchctl bootout "gui/$(id -u)/dev.afakt.worker"`. Repeat the bootstrap command to start.

## Windows

Before installing or updating, remove any credentials from `%ProgramData%\afakt\config.toml`. The installer gives the local Users group read access to this file alone. It creates an empty file if needed.

Use an elevated PowerShell session. Grant the operator **Log on as a service** and **Log on as a batch job**. Start with a new directory. The installer grants SYSTEM and administrators full control. The operator gets read and execute access to the service directory and Modify access to `logs` and `bin`. The installer grants the operator permission to check dependencies, query, start and stop this service. It registers the update task under that account.

```powershell
$credential = Get-Credential
./install-worker.ps1 -Credential $credential -PrepareOnly
```

Copy `worker.env` into `$env:ProgramData\afakt` and `afakt.exe` into its `bin` subdirectory. For an existing installation, stop the service and run the preparation step before copying the current binary into `bin`. Download [WinSW-x64.exe from v2.15.0](https://github.com/winsw/winsw/releases/tag/v2.15.0) and copy it there as `afakt-worker.exe`. The installer checks its SHA-256 before registering the service. WinSW keeps five archives per stream and rotates at 10 MiB. The service manager retries ten seconds after any worker exit. Use the service controls for a deliberate stop.

```powershell
./install-worker.ps1 -Credential $credential
Start-Service afakt-worker
Get-Content "$env:ProgramData\afakt\logs\afakt-worker.*.log" -Tail 50 -Wait
```

Stop with `Stop-Service afakt-worker`. After editing the environment file, rerun the installer while stopped to regenerate the adjacent XML and start again. The credential sets the service identity on first install.

## Collect logs

Use [worker.alloy](worker.alloy) with your existing `loki.write.default` destination. Set `AFAKT_ENVIRONMENT` in Alloy's environment from the deployment inventory. Alloy takes the `host` label from the local machine. Give Alloy journal access on Linux. On macOS and Windows, replace the two journal sources with a file source like this one. Grant Alloy read access and set `AFAKT_LOG_GLOB` to the absolute log pattern shown above.

```alloy
loki.source.file "worker" {
  targets    = [{ __path__ = sys.env("AFAKT_LOG_GLOB") }]
  forward_to = [loki.process.worker.receiver]

  file_match {
    enabled = true
  }
}
```

The file patterns include `worker.update.log` and `afakt-worker.update.log` respectively. The updater rotates each at 1 MiB and keeps three archives. Test with an empty pin and confirm that Loki shows the failure. Check the `environment` and `host` labels in Loki and confirm the worker appears on the intended server.
