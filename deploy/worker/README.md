<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Run an afakt worker

Run these commands from `deploy/worker`. Install `afakt-worker` from the signed platform bundle as `~/.local/bin/afakt-worker` for the agent on Linux. On macOS install it as `~/Library/Application Support/dev.afakt/bin/afakt-worker`. Windows uses the operator account and the paths below. Replace any service and updater from a previous installation with the ones here.

## Automatic updates

Install Python 3.10 or newer, Git, ORAS 1.3 and Cosign 3 on the scheduler's `PATH`. Give the worker account unattended read access to the Git repository and the `ghcr.io/tbhb-dev/afakt-bundle` package. On Linux use `/usr/bin/python3`. On Windows install Python for all users.

### Choose a version

Every two minutes the updater selects the highest numeric dev tag. To pin a version, write its full Git tag including the plus sign to `~/.config/afakt/pin` on Linux, `~/Library/Application Support/dev.afakt/pin` on macOS, or `$env:ProgramData\afakt\bin\pin` on Windows. Use UTF-8 without a byte order mark. An invalid pin stops updates. Remove the file to resume. Switching versions requires a retained release with a Cosign bundle. Older releases lack these bundles.

### During an update

The updater verifies the bundle's release workflow signature, unpacks `afakt-worker` and checks its embedded version before replacing the binary. Expect a brief restart. If the process exits or changes during the first 15 seconds, the updater restores the old binary and restarts it. After rollback it skips that release until a newer one arrives or the pin changes. Remove `failed-tag` beside the pin to retry. If the old binary doesn't stay up either, the updater still installs the next newer release by itself.

An update also starts a worker that you stopped. On macOS it can't start one after `launchctl bootout`, so it records the release as failed. To keep a worker stopped, stop its updater first: `systemctl --user stop afakt-worker-update.timer` on Linux, `launchctl bootout "gui/$(id -u)/dev.afakt.update"` on macOS, or `Disable-ScheduledTask afakt-worker-update` in an elevated PowerShell session on Windows.

## Prepare macOS VM launches

`afakt` fetches the VM and base images from public GHCR packages itself, so it doesn't need a registry program or a sign-in. That goes for the workloads of `afakt server` and for local ones. For a local workload, it fetches and verifies the images before it starts the workload supervisor, which doesn't fetch anything. `afakt` keeps downloads by digest in `~/Library/Caches/dev.afakt/`, and a later workload downloads only what changed. A cleanup always removes what broken downloads left. In a cache of more than 50 GB, it then removes the files that nobody used for the longest time. It keeps those that a workload uses, even above that size. A fetch fails when no data arrives for 30 seconds, and working offline isn't supported. By default, afakt creates local disks under `~/Library/Application Support/dev.afakt/` on first use. With `AFAKT_STORAGE_ASSETS` set, `afakt server` keeps its SQLite database at `run/server.db` in that folder. Keep `scratch`, `workspace.ext4` and any `workspaces/` snapshots there.

Each new managed VM on Apple silicon boots the `ghcr.io/tbhb-dev/afakt-vm-base-arm64` image that the tests of the installed `afakt` used. An update of `afakt` can bring a newer one. An empty workspace image selects Alpine. Use `alpine` or `ubuntu` to select the latest published base for that distribution. `afakt server` resolves the platform digest before boot. Running guests continue with the files that they have. Custom digest references use the local `oci/` layout.

## Configure the worker

Create `~/.config/afakt/worker.env` on Linux or `~/Library/Application Support/dev.afakt/worker.env` on macOS with mode 600, or `$env:ProgramData\afakt\worker.env` on Windows after the preparation step below. The service definitions read this file, so it must exist. Use UTF-8 with LF endings, one literal `NAME=value` per line, without quotes, shell expansion or `export`.

The worker serves its health probes and doesn't run any work yet, so it doesn't need connection settings and the file can be empty.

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

A LaunchAgent starts at the agent's GUI login after boot and ends at logout. Unattended startup requires automatic login. FileVault disables automatic login, so a user must log in after each reboot when FileVault is on. A release's workload helper has its Developer ID signature, with the virtualization entitlement. Sign only a helper that you built yourself, with `../../cmd/afakt-workload/sign.sh "$HOME/Library/Application Support/dev.afakt/bin/afakt-workload" --sign-only`. Install from the agent's GUI session. Use absolute paths for `launchd` logs.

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

Use an elevated PowerShell session. Grant the operator **Log on as a service** and **Log on as a batch job**. Start with a new directory. The installer grants SYSTEM and administrators full control. It lets the operator read and execute files in the service directory, and gives them the `Modify` permission for `logs` and `bin`. The installer grants the operator permission to check dependencies, query, start, and stop this service. It registers the update task under that account.

```powershell
$credential = Get-Credential
./install-worker.ps1 -Credential $credential -PrepareOnly
```

Copy `worker.env` into `$env:ProgramData\afakt` and the release's `afakt-worker.exe` into its `bin` subdirectory. For an existing installation, stop the service and run the preparation step before copying the current binary into `bin`. Download [WinSW-x64.exe from v2.15.0](https://github.com/winsw/winsw/releases/tag/v2.15.0) and install it as `$env:ProgramData\afakt\afakt-worker.exe`. The installer checks its SHA-256 before registering the service. WinSW keeps five archives per stream and rotates at 10 MiB. The service manager retries ten seconds after any worker exit. Use the service controls for a deliberate stop.

```powershell
./install-worker.ps1 -Credential $credential
Start-Service afakt-worker
Get-Content "$env:ProgramData\afakt\logs\afakt-worker.*.log" -Tail 50 -Wait
```

Stop with `Stop-Service afakt-worker`. After editing the environment file, rerun the installer while stopped to regenerate the adjacent XML and start again. The credential sets the service identity on first install.

## Collect logs

Use [worker.alloy](worker.alloy) with your existing `loki.write.default` destination. Set `AFAKT_ENVIRONMENT` in Alloy's environment from the deployment inventory. Alloy takes the `host` label from the local machine. Give Alloy journal access on Linux. On macOS and Windows, replace the two journal sources with a file source like this one. Grant Alloy read access and set `AFAKT_LOG_GLOB` to the absolute log pattern above.

```alloy
loki.source.file "worker" {
  targets    = [{ __path__ = sys.env("AFAKT_LOG_GLOB") }]
  forward_to = [loki.process.worker.receiver]

  file_match {
    enabled = true
  }
}
```

The file patterns include `worker.update.log` and `afakt-worker.update.log` respectively. The updater rotates each at 1 MiB and keeps three archives. Test with an empty pin and confirm that Loki shows the failure. Check the `environment` and `host` labels in Loki.
