#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
if [ "$1" = "--version" ]; then
  cat "$HOME/version" 2>/dev/null || echo 1.6.4
  exit 0
fi
dir="$HOME/.gemini/antigravity-cli"
file="$dir/antigravity-oauth-token"
printf '%s\n' "$@" >"$HOME/args" && env >"$HOME/env"
ls -ld "$HOME/.gemini" "$dir" "$file" >"$HOME/modes"
cp "$file" "$HOME/seen"
# Like a tool that prints its sign-in, before and after.
cat "$file" && cat "$file" >&2
[ -f "$HOME/after" ] && cp "$HOME/after" "$file" && cat "$file" && cat "$file" >&2
[ -f "$HOME/remove" ] && rm "$file"
[ -f "$HOME/sleep" ] && exec sleep 30
exit "$(cat "$HOME/status" 2>/dev/null || echo 0)"
