#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Lints prose with Vale against pinned style packages. Run by vale_test at
# the root of its copy of the tree, with vale on PATH and the package
# archives under $XDG_CACHE_HOME/vale/packages, named so they sort in the
# order the rule was given them (NNN/<name>.zip).
#
# Usage: vale.sh CONFIG [--baseline FILE] [--include PATTERN]...
#
# Every alert fails, a warning too. FILE lists the files that had alerts when
# the check started to fail, as "COUNT PATH" lines. Such a file fails when it
# has more alerts than that. With fewer, the check only says so, because two
# changes that both had to lower the list would conflict. The number can't tell
# a new alert from an old one that went away with it.
#
# Vale skips a rule that takes too long on a file and goes on without it. The
# check fails then, because it would miss alerts.
#
# The files to lint are chosen before the packages are synced, so the
# synced styles are never linted themselves. PATTERN is a bash [[ == ]]
# pattern matched against the tree-relative path and the basename.
#
# Vale reads files named on the command line one after another, and the files
# of a folder in parallel. So it gets a folder that holds only the chosen files.

set -euo pipefail

config=$1
shift
baseline=/dev/null
includes=()
while (($#)); do
  case $1 in
  --baseline)
    baseline=$PWD/$2
    shift 2
    ;;
  --include)
    includes+=("$2")
    shift 2
    ;;
  *)
    echo "vale: unexpected argument '$1'" >&2
    exit 2
    ;;
  esac
done

listing="$TEST_TMPDIR/vale.files"
find . -path ./.git -prune -o -type f -print0 | LC_ALL=C sort -z >"$listing"
files=()
while IFS= read -r -d '' file; do
  file=${file#./}
  for pattern in ${includes[@]+"${includes[@]}"}; do
    # shellcheck disable=SC2053 # The pattern is a glob on purpose.
    if [[ $file == $pattern || ${file##*/} == $pattern ]]; then
      files+=("$file")
      break
    fi
  done
done <"$listing"
if [[ -z ${files[0]+set} ]]; then
  echo "vale: no files match ${includes[*]-}, so nothing was checked" >&2
  exit 1
fi

linted="$TEST_TMPDIR/vale.linted"
printf '%s\n' "${files[@]}" >"$linted"
scan="$TEST_TMPDIR/vale.scan"
mkdir "$scan"
tar -chf - -T "$linted" | tar -C "$scan" -xf -

# StylesPath is relative to the config's directory.
styles=$(sed -nE 's/^[[:space:]]*StylesPath[[:space:]]*=[[:space:]]*(.*[^[:space:]])[[:space:]]*$/\1/p' "$config" | tail -n 1)
if [[ -z $styles ]]; then
  echo "vale: $config sets no StylesPath" >&2
  exit 1
fi
styles="$(cd "$(dirname "$config")" && pwd)/$styles"

# The path as vale.exe reads it on Windows (C:/...); MSYS paths (/c/...) only
# mean something to the shell. Elsewhere it is unchanged.
native_path() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -m "$1"
  else
    printf '%s\n' "$1"
  fi
}

mkdir -p "$styles"

# vale sync from local archives: the same unpacking `vale sync` does from
# the URLs in the config, with nothing fetched.
packages=()
for archive in "$XDG_CACHE_HOME"/vale/packages/*/*.zip; do
  [[ -e $archive ]] || continue
  archive=$(native_path "$archive")
  packages+=("$archive")
done
if [[ -n ${packages[0]+set} ]]; then
  sync_config="$TEST_TMPDIR/vale-sync.ini"
  sync_styles=$(native_path "$styles")
  {
    echo "StylesPath = $sync_styles"
    printf 'Packages = %s' "${packages[0]}"
    for archive in "${packages[@]:1}"; do
      printf ', %s' "$archive"
    done
    echo
  } >"$sync_config"
  vale --config="$sync_config" sync >/dev/null
fi

# Add the shared vocabulary to the scratch config, preserving the project's
# vocabularies and all paths relative to its config directory.
vocabulary="$styles/config/vocabularies/afakt_rules"
mkdir -p "$vocabulary"
cat "$XDG_CACHE_HOME/vale/words.txt" "$XDG_CACHE_HOME/vale/accept.txt" >"$vocabulary/accept.txt"
touch "$vocabulary/reject.txt"
for accept in "$styles"/config/vocabularies/*/accept.txt; do
  # Each expression still requires an accepted base word. Comments and empty
  # lines stay unchanged, and a typo in the base never becomes an exception.
  sed -E "/^#|^[[:space:]]*$/!s/^(.*)$/(\\1)(['’]s)?/" "$accept" >"$accept.tmp"
  mv "$accept.tmp" "$accept"
done
shared_config="$PWD/$(dirname "$config")/.afakt-vale.ini"
awk '
  BEGIN { global = 1; found = 0 }
  /^\[/ && global {
    if (!found) print "Vocab = afakt_rules"
    global = 0
  }
  global && /^[[:space:]]*Vocab[[:space:]]*=/ {
    $0 = $0 ", afakt_rules"
    found = 1
  }
  { print }
  END { if (global && !found) print "Vocab = afakt_rules" }
' "$config" >"$shared_config"

cd "$scan"
# Other tests share the machine. A vale_test for a large tree reserves these
# processors with the tag cpu:4.
export GOMAXPROCS=4

# Vale leaves out some folders, such as node_modules, and doesn't say so. A
# rule that fires once on every file shows which files it reads, even one with
# broken front matter.
reads="$TEST_TMPDIR/vale.reads"
mkdir -p "$reads/reads"
printf '%s\n' 'extends: occurrence' 'message: read' 'level: error' 'scope: raw' \
  'min: 1' "token: '[^\s\S]'" >"$reads/reads/File.yml"
printf '%s\n' 'StylesPath = .' '[*]' 'reads.File = YES' >"$reads/vale.ini"
unread=$({ vale --config="$reads/vale.ini" --ignore-syntax --output=line . || true; } |
  sed 's/:1:1:reads\.File:read$//' | LC_ALL=C sort | LC_ALL=C comm -23 "$linted" -)
if [[ -n $unread ]]; then
  printf 'vale: Vale does not read these files in a folder:\n%s\n' "$unread" >&2
  exit 1
fi

echo "vale: linting ${#files[@]} files with ${#packages[@]} packages"
alerts="$TEST_TMPDIR/vale.alerts"
status=0
vale --config="$shared_config" --output=line . >"$alerts" 2>"$alerts.err" || status=$?
cat "$alerts.err" >&2
# Vale exits 1 for alerts, and with another code when it couldn't run.
if ((status > 1)); then
  cat "$alerts" >&2
  exit "$status"
fi
if grep -q 'Skipped ' "$alerts.err"; then
  echo "vale: a rule didn't finish. Give it a longer timeout in $config, as Vale says above." >&2
  exit 1
fi

awk -v baseline="$baseline" '
  FILENAME == baseline {
    if ($0 !~ /^#/ && NF) {
      count = $1
      sub(/^[0-9]+ /, "")
      if (count + 0 < 1 || $0 in allowed) wrong[++faults] = "the baseline has a second or empty entry for " $0
      allowed[$0] = count
    }
    next
  }
  FILENAME ~ /vale\.linted$/ { linted[$0] = 1; order[++files] = $0; next }
  # PATH:LINE:COLUMN:RULE:MESSAGE
  {
    path = $0
    sub(/:[0-9]+:[0-9]+:.*$/, "", path)
    if (!(path in linted)) {
      wrong[++faults] = "Vale printed a line that names no checked file: " $0
      next
    }
    found[path]++
    text[path] = text[path] $0 "\n"
    total++
  }
  END {
    for (i = 1; i <= faults; i++) print "vale: " wrong[i]
    failed = faults > 0
    for (i = 1; i <= files; i++) {
      path = order[i]
      now = found[path] + 0
      listed = path in allowed
      limit = listed ? allowed[path] + 0 : 0
      if (now == limit) continue
      if (now > limit) {
        failed = 1
        printf "%s", text[path]
      }
      if (!listed) continue
      printf "vale: %s has %d alerts, and the baseline says %d. ", path, now, limit
      if (now > limit) print "Fix the new ones."
      else if (now) printf "Its line can change to: %d %s\n", now, path
      else print "Its line can go."
    }
    for (path in allowed) {
      if (path in linted) continue
      printf "vale: the baseline lists %s, which is not checked. Its line can go, or move with the file.\n", path
    }
    printf "vale: %d alerts in %d files\n", total, files
    exit failed
  }
' "$baseline" "$linted" "$alerts"
