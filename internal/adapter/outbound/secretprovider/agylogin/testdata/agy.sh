#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
if [ "$1" = "--version" ]; then
  cat "$HOME/version" 2>/dev/null || echo 1.6.4
  exit 0
fi
dir="$HOME/.gemini/antigravity-cli"
file="$dir/antigravity-oauth-token"
unified="$file-unified"
printf '%s\n' "$@" >"$HOME/args" && env >"$HOME/env"
ls -ld "$HOME/.gemini" "$dir" "$file" "$unified" >"$HOME/modes"
cp "$file" "$HOME/seen" || exit 1
[ -f "$unified" ] && cp "$unified" "$HOME/seen-unified"
# Like a tool that prints its sign-in, before and after.
cat "$file" && cat "$file" >&2
if [ -f "$HOME/after" ]; then
  target="$unified"
  [ -f "$HOME/write-old" ] && target="$file"
  cp "$HOME/after" "$target" && cat "$target" && cat "$target" >&2
fi
[ -f "$HOME/after-old" ] && cp "$HOME/after-old" "$file" && cat "$file" && cat "$file" >&2
[ -f "$HOME/remove" ] && rm -f "$file" "$unified"
[ -f "$HOME/sleep" ] && exec sleep 30
exit "$(cat "$HOME/status" 2>/dev/null || echo 0)"
