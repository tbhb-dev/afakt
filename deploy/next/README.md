<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Keep the new server and worker running

These files start `afakt-server-next` and `afakt-worker-next` of one computer as services of your account, and start them again when they end. They're a step until `afaktup service` does this ([tbhb-dev/afakt#575](https://github.com/tbhb-dev/afakt/issues/575)), and then they go away.

Install a release with `afaktup-next install` first, and run the commands here from `deploy/next`.

## Settings

Everything you write and everything the programs keep is in `~/afakt-next`. Make the folder, an empty settings file of the server, and the key of its secrets. These commands keep what's there:

```sh
mkdir -p -m 700 ~/afakt-next
touch ~/afakt-next/server.toml
[ -s ~/afakt-next/secrets.key ] || (umask 077 && openssl rand -base64 32 >~/afakt-next/secrets.key)
```

The server starts with an empty `server.toml`. It needs a table only for what you turn on, such as the web UI on port 8093:

```toml
[web]
origin = "http://127.0.0.1:8093"
```

To run workloads, the worker needs the path of the server's link socket. On Linux, write it into `worker.env`. On macOS, it's in the worker's LaunchAgent.

```sh
printf 'AFAKT_NEXT_LINK_SOCKET=%s\n' "$HOME/afakt-next/server/link.sock" >~/afakt-next/worker.env
```

A worker takes its identity from a join. For that, the server needs the address of its worker API in `server.toml`:

```toml
[server]
worker_api_origin = "https://127.0.0.1:9440"
```

## Join the worker

A new worker waits until you join it, once. Start the services as below. Then run `worker token create` with the `afakt-next` and the `--socket` that `worker list` has for your system. It prints a command to paste. The worker of these services has its own data folder, so add `--data-dir "$HOME/afakt-next/worker"` to that command. [afakt-next-worker-join(1)](../../docs/src/content/docs/manual/reference/commands/afakt/afakt-next-worker-join.1.md) describes the join.

## A restart of the worker

A stop, a crash, a restart, or an update of the worker leaves its running workloads alone. Each one goes on until its command ends, or until its deadline or time to live. The worker takes it over when it starts again. On Linux, your account needs a user manager for that, because the worker has it start each supervisor in a scope of its own. [Without one](../../docs/src/content/docs/knowledge/engineering/faults/worker-without-user-manager.md), a stop of the worker's service ends them.

A release from before this change ends its workloads with its worker, so update to a release with it while no workload runs that you care about.

## Linux

Your account needs access to `/dev/kvm`. Lingering starts the services at boot and keeps them after you sign out. Without it, they run only while you're signed in.

```sh
loginctl enable-linger "$USER"
install -Dm644 -t ~/.config/systemd/user afakt-server-next.service afakt-worker-next.service
systemctl --user daemon-reload
systemctl --user enable --now afakt-server-next afakt-worker-next
```

Look at them. Once you've [joined the worker](#join-the-worker), it shows up in the list.

```sh
systemctl --user status afakt-server-next afakt-worker-next
journalctl --user -u afakt-server-next -u afakt-worker-next -f
curl http://127.0.0.1:9450/readyz http://127.0.0.1:9451/readyz
~/.local/share/afaktup-next/current/afakt-next worker list --socket ~/afakt-next/server/server.sock
```

Before you remove the services, stop your workloads with `afakt-next workload stop`.

```sh
systemctl --user disable --now afakt-worker-next afakt-server-next
rm ~/.config/systemd/user/afakt-server-next.service ~/.config/systemd/user/afakt-worker-next.service
systemctl --user daemon-reload
```

## macOS

A LaunchAgent starts only once its user signs in, so nothing runs after a restart of the computer until then. Signing out ends the services and the workloads. Run these commands while signed in:

```sh
mkdir -p ~/Library/LaunchAgents
for role in server worker; do
  plist="$HOME/Library/LaunchAgents/dev.afakt.$role-next.plist"
  sed -e "s|__HOME__|$HOME|g" "dev.afakt.$role-next.plist" >"$plist"
  launchctl bootstrap "gui/$(id -u)" "$plist"
done
```

Look at them. Each program writes its log into `~/afakt-next`, and nothing rotates these files.

```sh
launchctl print "gui/$(id -u)/dev.afakt.server-next"
launchctl print "gui/$(id -u)/dev.afakt.worker-next"
tail -F ~/afakt-next/server.log ~/afakt-next/worker.log
curl http://127.0.0.1:9450/readyz http://127.0.0.1:9451/readyz
"$HOME/Library/Application Support/dev.afaktup-next/current/afakt-next" worker list --socket "$HOME/afakt-next/server/server.sock"
```

`launchctl kickstart -k "gui/$(id -u)/dev.afakt.worker-next"` restarts the worker. Before you remove the services, stop your workloads with `afakt-next workload stop`.

```sh
for role in worker server; do
  launchctl bootout "gui/$(id -u)/dev.afakt.$role-next"
  rm "$HOME/Library/LaunchAgents/dev.afakt.$role-next.plist"
done
```

## Windows

Windows has no service files here. Start the programs by hand.
