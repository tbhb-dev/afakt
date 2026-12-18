<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Run an afakt worker

Run these commands from `deploy/worker`. Install the release binary as
`~/.local/bin/afakt` for the agent on Linux and macOS. Windows uses the
operator account and the paths below. Updates and pinning belong to tbhb-dev/afakt#169.

## Prepare macOS VM launches

Put the ORAS CLI on the workload supervisor's `PATH` and give it read
access to the image packages in GHCR. The embedded worker uses
`AFAKT_VM_ASSETS` for private state and writable disk templates. Keep
`scratch`, `workspace.ext4` and any `workspaces/` snapshots there.

Each new managed VM pulls `ghcr.io/tbhb-dev/afakt-vm-base-arm64:latest`
on Apple silicon. An empty workspace image selects Alpine. Use `alpine`
or `ubuntu` to select the latest published base for that distribution.
The supervisor resolves the platform digest before boot. Running guests
keep their own files. Custom digest references use the local `oci/` layout.

## Configure the connection

Create `~/.config/afakt/worker.env` (mode 600) or
`$env:ProgramData\afakt\worker.env` on Windows after the preparation step below.
Use UTF-8 with LF endings,
one literal `NAME=value` per line, without quotes, shell expansion or
`export`. Get values from the deployment inventory for this environment.
Set `AFAKT_LINK_ADDRESS` to the address where the server accepts secure links in `host:port`
form. The link also requires three absolute paths to PEM files readable
by the service account. Set `AFAKT_LINK_CERT` to the client certificate,
`AFAKT_LINK_KEY` to its private key and `AFAKT_LINK_CA` to the CA bundle
that verifies the server. Protect the private key. These four link
settings come only from the environment.

Set the Temporal endpoint and namespace to poll the compute queue.
PostgreSQL and NATS are optional. Explicit flags after `afakt worker`
override environment variables, which override TOML settings.

| Variable | Flag | Value |
| --- | --- | --- |
| `AFAKT_TEMPORAL_ADDRESS` | `--temporal-address` | Temporal host and port |
| `AFAKT_TEMPORAL_NAMESPACE` | `--temporal-namespace` | Namespace |
| `AFAKT_POSTGRES_URL` | `--postgres-url` | PostgreSQL URL |
| `AFAKT_NATS_URL` | `--nats-url` | Message bus URL |

Keep credentials out of URLs and arguments. Use
`AFAKT_POSTGRES_PASSWORD_FILE` and `AFAKT_NATS_CREDS_FILE` for absolute
paths to protected files. Restart after changing settings.

## Linux and WSL2

Enable systemd in WSL2 first. The distribution must be running.
Give the agent access to `/dev/kvm` through the device group and start a
fresh session after group changes. The unit keeps the host devices visible.
Enable user namespaces so systemd can isolate mounts.

Run as the agent. Linger starts the user manager at boot without a login.
An administrator may need to enable it.

```sh
loginctl enable-linger "$USER"
install -Dm644 afakt-worker.service ~/.config/systemd/user/afakt-worker.service
systemctl --user daemon-reload
systemctl --user enable --now afakt-worker.service
journalctl --user -u afakt-worker.service -f
```

Stop with `systemctl --user stop afakt-worker` and start with
`systemctl --user start afakt-worker`. The unit retries every ten seconds
after any exit, even during a prolonged outage.

## macOS

A LaunchAgent starts at the agent's GUI login after boot and ends at logout.
Unattended startup requires automatic login. FileVault disables automatic
login, so a user must log in after each reboot when FileVault is on.
For virtualization, sign the workload helper on the Mac with
`../../cmd/afakt-workload/sign.sh "$HOME/.local/bin/afakt-workload" --sign-only`.
Install from the agent's GUI session. Use absolute paths for `launchd` logs.

```sh
mkdir -p ~/Library/LaunchAgents ~/Library/Logs/afakt
plist="$HOME/Library/LaunchAgents/dev.afakt.worker.plist"
cp dev.afakt.worker.plist "$plist"
plutil -replace StandardOutPath -string "$HOME/Library/Logs/afakt/worker.out.log" "$plist"
plutil -replace StandardErrorPath -string "$HOME/Library/Logs/afakt/worker.err.log" "$plist"
launchctl bootstrap "gui/$(id -u)" "$plist"
printf '%s 600 5 10240 * BGN\n' "$HOME/Library/Logs/afakt/worker.*.log" > "$HOME/.config/afakt/newsyslog.conf"
cp dev.afakt.rotate.plist ~/Library/LaunchAgents/
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/dev.afakt.rotate.plist"
tail -F ~/Library/Logs/afakt/worker.*.log
```

The rotation agent runs `newsyslog` as the user every five minutes.
It keeps five archives per stream and rotates at 10 MiB. After rotation
it signals the worker to exit so launchd reopens both log files.

Stop with `launchctl bootout "gui/$(id -u)/dev.afakt.worker"`.
Repeat the bootstrap command to start.

## Windows

Use an elevated PowerShell session. Grant the operator **Log on as a service**.
Start with a new directory. The installer grants SYSTEM and administrators
full control. The operator gets read and execute access to the service
directory and Modify access to its `logs` subdirectory.

```powershell
$credential = Get-Credential
./install-worker.ps1 -Credential $credential -PrepareOnly
```

Copy `afakt.exe` and `worker.env` into `$env:ProgramData\afakt`.
Download [WinSW-x64.exe from v2.15.0](https://github.com/winsw/winsw/releases/tag/v2.15.0)
and copy it there as `afakt-worker.exe`. The installer checks its SHA-256
before registering the service. WinSW keeps five archives per stream
and rotates at 10 MiB. The service manager retries ten seconds after any
worker exit. Use the service controls for a deliberate stop.

```powershell
./install-worker.ps1 -Credential $credential
Start-Service afakt-worker
Get-Content "$env:ProgramData\afakt\logs\afakt-worker.*.log" -Tail 50 -Wait
```

Stop with `Stop-Service afakt-worker`. After editing the environment file,
rerun the installer while stopped to regenerate the adjacent XML and
start again. The credential sets the service identity on first install.

## Collect logs

Use [worker.alloy](worker.alloy) with your existing `loki.write.default`
destination. Set `AFAKT_ENVIRONMENT` in Alloy's environment from the
deployment inventory. Alloy takes the `host` label from the local machine.
Give Alloy journal access on Linux. On macOS and Windows, replace the
journal source with a file source like this one. Grant Alloy read access
and set `AFAKT_LOG_GLOB` to the absolute log pattern shown above.

```alloy
loki.source.file "worker" {
  targets    = [{ __path__ = sys.env("AFAKT_LOG_GLOB") }]
  forward_to = [loki.process.worker.receiver]

  file_match {
    enabled = true
  }
}
```

Check the `environment` and `host` labels in Loki and confirm the worker
appears on the intended server.
