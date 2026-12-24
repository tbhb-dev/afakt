#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
if [ "$1" = "--version" ]; then
  cat "$HOME/version" 2>/dev/null || echo '2.1.346 (Claude Code)'
  [ -f "$HOME/block-work" ] && rm -rf "$HOME/work" && echo 1 >"$HOME/work"
  exit 0
fi
printf '%s\n' "$@" >"$HOME/args" && env >"$HOME/env" && echo 1 >"$HOME/ran"
s="$CLAUDE_CONFIG_DIR/settings.json"
[ -f "$s" ] && cp "$s" "$HOME/seen-settings.json" && ls -l "$s" >"$HOME/seen-mode"
[ -f "$HOME/sleep" ] && exec sleep 30
[ -f "$HOME/out" ] && cat "$HOME/out"
exit "$(cat "$HOME/status" 2>/dev/null || echo 0)"
