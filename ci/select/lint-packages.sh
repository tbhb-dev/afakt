#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Usage: lint-packages.sh BASE
# Prints the value of AFAKT_LINT_PACKAGES for the change from BASE to the
# working tree: `only:` and the non-vendor Bazel packages that hold a changed
# file (plus direct importers of changed modules in go.mod), which //:golangci_lint_test
# and //:go_fix_test then check. It prints `all` when the change reaches how
# they check or which linters run, or when it can't read the change.
set -euo pipefail

everything() {
  echo "lint-packages: checking every package: $1" >&2
  echo all
  exit 0
}

# package_of PATH: prints the Bazel package that holds PATH ("" for root).
package_of() {
  local dir=$1
  while [[ $dir == */* ]]; do
    dir=${dir%/*}
    [[ ! -f $dir/BUILD.bazel && ! -f $dir/BUILD ]] || break
    [[ $dir == */* ]] || dir=''
  done
  [[ $dir != "$1" ]] || dir=''
  printf '%s\n' "$dir"
}

# gomod_facts: reads a go.mod on stdin and prints normalized directives.
gomod_facts() {
  awk '
    {
      sub(/\r$/, "")
      sub(/\/\/.*/, "")
      sub(/^[[:space:]]+/, "")
      sub(/[[:space:]]+$/, "")
      if ($0 == "") next
      if (block == "") {
        if ($1 == "go" && NF >= 2) {
          print "GO\t" $2
        } else if ($1 == "toolchain" && NF >= 2) {
          print "TOOLCHAIN\t" $2
        } else if ($2 == "(" && ($1 == "require" || $1 == "replace" || $1 == "exclude" || $1 == "retract" || $1 == "tool")) {
          block = $1
        } else if ($1 == "require" && NF >= 3) {
          print "REQ\t" $2 "\t" $3
        } else if ($1 == "replace" && NF >= 4) {
          rest = $0
          sub(/^replace[[:space:]]+/, "", rest)
          gsub(/[[:space:]]+/, " ", rest)
          print "REP\t" $2 "\t" rest
        } else if ($1 == "exclude" && NF >= 3) {
          print "EXC\t" $2 "\t" $3
        }
      } else if ($0 == ")") {
        block = ""
      } else if (block == "require" && NF >= 2) {
        print "REQ\t" $1 "\t" $2
      } else if (block == "replace" && NF >= 3) {
        rest = $0
        gsub(/[[:space:]]+/, " ", rest)
        print "REP\t" $1 "\t" rest
      } else if (block == "exclude" && NF >= 2) {
        print "EXC\t" $1 "\t" $2
      }
    }
  ' | LC_ALL=C sort -u
}

# check_gomod: prints `all` if go/toolchain changed; otherwise adds direct
# importers of modules whose require/replace/exclude entry changed.
check_gomod() {
  [[ -f go.mod ]] || everything 'go.mod removed'
  git show "$base:go.mod" >"$work/gomod.base" 2>/dev/null || everything 'go.mod added'
  gomod_facts <"$work/gomod.base" >"$work/gomod.base.facts"
  gomod_facts <go.mod >"$work/gomod.head.facts"
  LC_ALL=C comm -3 "$work/gomod.base.facts" "$work/gomod.head.facts" |
    sed 's/^\t//' >"$work/gomod.diff"
  if grep -qE '^(GO|TOOLCHAIN)	' "$work/gomod.diff"; then
    everything 'go.mod changed the Go version'
  fi
  awk -F'\t' '$1 == "REQ" || $1 == "REP" || $1 == "EXC" { print $2 }' "$work/gomod.diff" |
    LC_ALL=C sort -u >"$work/gomod.mods"
  [[ -s $work/gomod.mods ]] || return 0
  # Escape regex metacharacters and match Go import lines for changed modules.
  local mods_re
  mods_re=$(awk '{
    gsub(/[.\\[\]^$()+?{|*]/, "\\\\&")
    if (n++) printf "|"
    printf "%s", $0
  }' "$work/gomod.mods")
  printf '^[[:space:]]*(import[[:space:]]+)?([[:alnum:]_.]+[[:space:]]+)?"(%s)(/|")\n' \
    "$mods_re" >"$work/gomod.re"
  local status=0
  git -c core.quotePath=false grep -lE -f "$work/gomod.re" -- '*.go' ':!vendor' ':!rules' \
    >"$work/gomod.importers" || status=$?
  ((status == 0 || status == 1)) || everything 'git grep failed'
  local imp
  while IFS= read -r imp; do
    [[ -n $imp ]] || continue
    case $imp in
    *,* | '"'*) everything "can't list the package of $imp" ;;
    *) ;;
    esac
    packages+=("$(package_of "$imp")")
  done <"$work/gomod.importers"
}

# module_bazel_lint_stmts: reads a MODULE.bazel on stdin and prints top-level
# statements that touch the Go SDK, rules_go, afakt_rules_go, or Go linters.
module_bazel_lint_stmts() {
  awk '
    function strip_comment_and_depth(line,    i, n, c, c3, esc, out, d) {
      n = length(line)
      out = ""
      d = 0
      for (i = 1; i <= n; i++) {
        c = substr(line, i, 1)
        c3 = substr(line, i, 3)
        if (q != "") {
          out = out c
          if (length(q) == 3) {
            if (esc) {
              esc = 0
            } else if (c == "\\") {
              esc = 1
            } else if (c3 == q) {
              out = out substr(line, i + 1, 2)
              i += 2
              q = ""
            }
          } else {
            if (esc) {
              esc = 0
            } else if (c == "\\") {
              esc = 1
            } else if (c == q) {
              q = ""
            }
          }
        } else if (c == "#") {
          break
        } else if (c3 == "\"\"\"" || c3 == "\047\047\047") {
          q = c3
          out = out c3
          i += 2
        } else if (c == "\"" || c == "\047") {
          q = c
          out = out c
        } else {
          if (c == "(" || c == "[" || c == "{") d++
          else if (c == ")" || c == "]" || c == "}") d--
          out = out c
        }
      }
      depth += d
      if (depth < 0) depth = 0
      return out
    }
    function flush() {
      if (stmt == "") return
      if (stmt ~ /(^|[^[:alnum:]_])(go_sdk|rules_go|afakt_rules_go|afakt_rules_golangci_lint|afakt_rules_go_arch_lint|golangci[-_]lint|go[-_]arch[-_]lint)([^[:alnum:]_]|$)/) {
        gsub(/[[:space:]]+/, " ", stmt)
        sub(/^ /, "", stmt)
        sub(/ $/, "", stmt)
        print stmt
      }
      stmt = ""
    }
    BEGIN { q = ""; depth = 0; stmt = "" }
    {
      clean = strip_comment_and_depth($0)
      if (q == "" && clean ~ /^[[:space:]]*$/) next
      stmt = stmt " " clean
      if (q == "" && depth == 0) flush()
    }
    END { flush() }
  ' | LC_ALL=C sort -u
}

check_module_bazel() {
  [[ -f MODULE.bazel ]] || everything 'MODULE.bazel removed'
  git show "$base:MODULE.bazel" >"$work/module.base" 2>/dev/null || everything 'MODULE.bazel added'
  module_bazel_lint_stmts <"$work/module.base" >"$work/module.base.stmts"
  module_bazel_lint_stmts <MODULE.bazel >"$work/module.head.stmts"
  if ! cmp -s "$work/module.base.stmts" "$work/module.head.stmts"; then
    everything 'MODULE.bazel changed the Go SDK or linter pins'
  fi
}

top=$(git rev-parse --show-toplevel) || everything 'no Git checkout'
cd "$top" || everything 'no Git checkout'
base=$(git merge-base "${1:-}" HEAD) || everything "no base '${1:-}'"
work=$(mktemp -d) || everything 'no temporary directory'
trap 'rm -rf "$work"' EXIT
changed="$work/changed"
{
  git -c core.quotePath=false diff --name-only --no-renames "$base" &&
    git -c core.quotePath=false ls-files --others --exclude-standard
} >"$changed" || everything 'git failed'
[[ -s $changed ]] || everything "no change from $base"

packages=()
while IFS= read -r path; do
  case $path in
  # The linters' configuration, versions and rules, and this script.
  .bazelrc | .bazelversion | rules/preset.bazelrc | .golangci.yml | lint.bzl | files.bzl | rules/go/* | ci/select/lint-packages.sh)
    everything "$path changed"
    ;;
  vendor/*) continue ;;
  go.mod) check_gomod ;;
  MODULE.bazel) check_module_bazel ;;
  *,* | '"'*) everything "can't list the package of $path" ;;
  *) ;;
  esac
  packages+=("$(package_of "$path")")
done <"$changed"

# The bash of macOS calls an empty array unset.
list=$(printf '%s\n' ${packages[@]+"${packages[@]}"} | LC_ALL=C sort -u | paste -sd, -)
echo "lint-packages: checking $list" >&2
echo "only:$list"
