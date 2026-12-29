#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Checks the repository layout. Generated from repo_layout.sh.tpl; the
# @@NAME@@ markers are filled in at analysis time.
#
# The manifest lists each file as `path<TAB>runfile`, the path relative to
# the layout's root. The rules file holds `top<TAB>dir`,
# `script<TAB>dir<TAB>kind`, `subdir<TAB>dir<TAB>name`, `closed<TAB>dir` and
# `entry<TAB>dir<TAB>name` lines.

set -euo pipefail

manifest=@@MANIFEST@@
rules=@@RULES@@
shebang='#!/usr/bin/env -S uv run --script'

top=()
script_dirs=()
subdirs=()
closed=()
entries=()
while IFS=$'\t' read -r kind a b; do
  case $kind in
  top) top+=("$a") ;;
  script) script_dirs+=("$a") ;;
  subdir) subdirs+=("$a/$b") ;;
  closed) closed+=("$a") ;;
  entry) entries+=("$a/$b") ;;
  esac
done <"$rules"

# member WORD LIST...: whether WORD is one of LIST.
member() {
  local word=$1 item
  shift
  for item in "$@"; do
    [[ $item == "$word" ]] && return 0
  done
  return 1
}

# Go reads a system or architecture from the end of a file's name only.
goos='aix|android|darwin|dragonfly|freebsd|illumos|ios|js|linux|netbsd|openbsd|plan9|solaris|wasip1|windows|zos'
goarch='386|amd64|arm|arm64|loong64|mips|mipsle|mips64|mips64le|ppc64|ppc64le|riscv64|s390x|wasm'
suffix_os="_($goos)$"
suffix_arch="_($goarch)$"
middle="_($goos|$goarch)(_|$)"

problems=()
unknown=()
count=0
while IFS=$'\t' read -r path runfile; do
  count=$((count + 1))
  if [[ $path == *.go && /$path != */testdata/* ]]; then
    stem=${path##*/}
    stem=${stem%.go}
    stem=${stem%_test}
    [[ $stem =~ $suffix_arch ]] && stem=${stem%_*}
    [[ $stem =~ $suffix_os ]] && stem=${stem%_*}
    if [[ $stem =~ $middle ]] && ! grep -q '^//go:build ' "$runfile"; then
      problems+=("$path: Go ignores a system or architecture inside a name; move it to the end or add //go:build")
    fi
  fi
  dir=.
  rest=$path
  [[ $path != */* ]] || dir=${path%%/*} rest=${path#*/}
  if member "$dir" ${closed[@]+"${closed[@]}"} &&
    ! member "$dir/${rest%%/*}" ${entries[@]+"${entries[@]}"}; then
    problems+=("$path: ${rest%%/*} is not on the list of what $dir/ holds; put it beside what it's about")
  fi
  [[ $path == */* ]] || continue
  if ! member "$dir" ${top[@]+"${top[@]}"}; then
    member "$dir" ${unknown[@]+"${unknown[@]}"} || unknown+=("$dir")
    continue
  fi
  member "$dir" ${script_dirs[@]+"${script_dirs[@]}"} || continue
  if [[ $rest == */* ]]; then
    if ! member "$dir/${rest%%/*}" ${subdirs[@]+"${subdirs[@]}"}; then
      problems+=("$path: $dir/ holds no subdirectory ${rest%%/*}/")
    fi
    continue
  fi
  if [[ $rest == *.* ]]; then
    problems+=("$path: $dir/ scripts carry no file extension")
    continue
  fi
  first=$(head -n 1 "$runfile")
  if [[ $first != "$shebang" ]]; then
    problems+=("$path: must start with '$shebang'")
  elif ! awk 'NR > 1 && $0 == "# /// script" { found = 1; exit } END { exit !found }' "$runfile"; then
    problems+=("$path: must declare inline script metadata (# /// script)")
  fi
done <"$manifest"

if ((count == 0)); then
  echo "repo_layout: FAIL: no files to check, which proves nothing" >&2
  exit 1
fi

# The process substitution's status is not read, so a masked one is harmless.
# shellcheck disable=SC2312
while IFS= read -r dir; do
  [[ -n $dir ]] && problems+=("$dir/: top-level directory is not in the layout")
done < <(printf '%s\n' ${unknown[@]+"${unknown[@]}"} | LC_ALL=C sort)

if ((${#problems[@]} > 0)); then
  printf '%s\n' "${problems[@]}"
  echo "repo_layout: FAIL: ${#problems[@]} problems in $count files" >&2
  exit 1
fi
echo "repo_layout: ok, $count files conform"
