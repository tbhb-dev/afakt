#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Prepares a copy of this repository in a workload, so that an agent can commit
# with the hooks and run `af pr check`. It runs in the guest, never on the host,
# and is safe to run twice.
set -euo pipefail

# What the pre-commit and commit-msg hooks call through `mise exec --`, and
# bazel, which AGENTS.md calls too. mise.toml and mise.lock pin them.
tools=(bazel bazelisk prek actionlint editorconfig-checker
  github:owenlamont/ryl ruff rumdl shellcheck shfmt tombi)

folder=$(dirname -- "${BASH_SOURCE[0]}")
cd -- "${folder}/.."
top=$(pwd -P)
echo "setup: preparing ${top}"

for program in git mise; do
  if ! command -v "${program}" >/dev/null; then
    echo "setup: ${program} is missing; run this in the agents' image" >&2
    exit 1
  fi
done
echo "setup: found git and mise"

# A hook installs no tool by itself, so a commit gets none that it doesn't need.
config=${HOME}/.config/mise/config.toml
if [[ -e ${config} ]]; then
  echo "setup: kept ${config}"
else
  mkdir -p -- "${config%/*}"
  printf '[settings]\nexec_auto_install = false\ntrusted_config_paths = ["%s"]\n' \
    "${top}" >"${config}"
  echo "setup: wrote ${config}"
fi

echo "setup: installing the tools"
mise install "${tools[@]}"

echo "setup: installing the hooks"
mise exec -- prek install

# A workload's copy has no remote, and af pr check compares with origin/main.
if git show-ref --verify --quiet refs/remotes/origin/main; then
  echo "setup: kept refs/remotes/origin/main"
else
  git update-ref refs/remotes/origin/main HEAD
  echo "setup: set refs/remotes/origin/main to HEAD"
fi
