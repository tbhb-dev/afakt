#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
[ "$1" = "--version" ] && {
  cat "$HOME/version" 2>/dev/null || echo "codex-cli 0.180.0"; exit 0
}
d="$HOME/.codex"
printf '%s\n' "$@" >"$HOME/args" && env >"$HOME/env"
ls -ld "$d" "$d/auth.json" "$d/config.toml" >"$HOME/modes"
cp "$d/auth.json" "$HOME/seen-auth" && cp "$d/config.toml" "$HOME/seen-config" || exit 1
cat "$d/auth.json" && cat "$d/auth.json" >&2
[ -f "$HOME/after" ] && cp "$HOME/after" "$d/auth.json" && cat "$d/auth.json" && cat "$d/auth.json" >&2
[ -f "$HOME/temp" ] && cp "$HOME/temp" "$d/.auth-tmp"
[ -f "$HOME/link" ] && rm -f "$d/auth.json" && ln -s "$HOME/target" "$d/auth.json"
[ -f "$HOME/temp-link" ] && ln -s "$HOME/target" "$d/.auth-link"
[ -f "$HOME/remove" ] && rm -f "$d/auth.json"
[ -f "$HOME/pipe" ] && mkfifo "$d/.auth-pipe"
[ -f "$HOME/sleep" ] && exec sleep 30
exit "$(cat "$HOME/status" 2>/dev/null || echo 0)"
