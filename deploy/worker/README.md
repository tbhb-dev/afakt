<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Run an afakt worker

Run these commands from `deploy/worker`. Install the release binary as
`~/.local/bin/afakt` for the agent on Linux and macOS. Windows uses the
operator account and the paths below. Updates and pinning belong to tbhb-dev/afakt#169.

## Configure the connection

Create `~/.config/afakt/worker.env` (mode 600) or
`$env:ProgramData\afakt\worker.env` on Windows. Use UTF-8 with LF endings,
one literal `NAME=value` per line, without quotes, shell expansion or
`export`. Get values from the deployment inventory for this environment.
Set `AFAKT_LINK_ADDRESS` to the address where the server accepts secure links in `host:port`
form. It has no corresponding address flag.

Set the Temporal endpoint and namespace to poll the compute queue.
This revision reads both Temporal variables directly. PR tbhb-dev/afakt#185 for tbhb-dev/afakt#162
adds the flags below and support for the last two variables. With that
change, flags override environment variables, which override TOML.

| Variable | Flag | Value |
| --- | --- | --- |
| `AFAKT_TEMPORAL_ADDRESS` | `--temporal-address` | Temporal host and port |
| `AFAKT_TEMPORAL_NAMESPACE` | `--temporal-namespace` | Namespace |
| `AFAKT_POSTGRES_URL` | `--postgres-url` | PostgreSQL URL |
| `AFAKT_NATS_URL` | `--nats-url` | Message bus URL |

Keep credentials out of URLs and arguments. With tbhb-dev/afakt#185, use
`AFAKT_POSTGRES_PASSWORD_FILE` and `AFAKT_NATS_CREDS_FILE` for absolute
paths to protected files. Restart after changing settings.

## Linux and WSL2

Enable systemd in WSL2 first. The distribution must be running.
Give the agent access to `/dev/kvm` through the device group and start a
fresh session after group changes. The unit keeps the host devices visible.
Systemd creates writable state and runtime directories under
`$XDG_STATE_HOME` (default `~/.local/state`) and `$XDG_RUNTIME_DIR`,
each named `afakt`. Enable user namespaces so systemd can isolate mounts.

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
`systemctl --user start afakt-worker`. After repeated failures, fix the
cause and run `systemctl --user reset-failed afakt-worker` before starting.

## macOS

A LaunchAgent starts at the agent's GUI login after boot and ends at logout.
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
tail -F ~/Library/Logs/afakt/worker.*.log
```

Stop with `launchctl bootout "gui/$(id -u)/dev.afakt.worker"`.
Repeat the bootstrap command to start.

## Windows

Use an elevated PowerShell session. Grant the operator **Log on as a service**.
Create a protected `$env:ProgramData\afakt` directory. Allow administrators
and SYSTEM full control and the operator read and execute access with
the `Modify` permission to the `logs` subdirectory. Place `afakt.exe`, `worker.env`
and the WinSW 2.x service wrapper renamed to `afakt-worker.exe` there.
WinSW handles service controls and captures both output streams.

```powershell
./install-worker.ps1 -Credential (Get-Credential)
Start-Service afakt-worker
Get-Content "$env:ProgramData\afakt\logs\afakt-worker.*.log" -Tail 50 -Wait
```

Stop with `Stop-Service afakt-worker`. After editing the environment file,
rerun the installer while stopped to regenerate the adjacent XML and
start again. The credential sets the service identity on first install.

## Collect logs

Configure Alloy outside this repository. On Linux, give Alloy journal
access and match `_SYSTEMD_USER_UNIT=afakt-worker.service` and
`SYSLOG_IDENTIFIER=afakt-worker`. On macOS and Windows, grant read access
and tail the absolute paths matching the preceding log globs. Rotate files
on the host. Preserve each line and attach `environment` from the deployment
inventory and `host` from the local machine before forwarding to Loki.
Check both labels and confirm the worker appears on the intended server.
