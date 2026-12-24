# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Runs a `gitleaks_history` target against a throwaway repository."""

load("@bazel_skylib//lib:shell.bzl", "shell")
load("//shell:defs.bzl", "SHELL_ATTRS", "SHELL_TOOLCHAINS", "path_dir", "shell_executable")

_DRIVER = """#!/usr/bin/env bash
set -euo pipefail
export PATH="$PWD/{git_dir}:$PATH" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TEMPLATE_DIR=
repo="$TEST_TMPDIR/repo"
mkdir -p "$repo"
git -C "$repo" init -q
git -C "$repo" config user.email test@example.invalid
git -C "$repo" config user.name test
commit() {{
  git -C "$repo" add -A
  git -C "$repo" commit -q --allow-empty -m "$1"
}}
add_key() {{
  # Assembled here, so no key sits in this repository's history.
  printf 'aws_access_key_id = %s%s\\n' AKIA Z7Q3XK2M5TNB4VWR >"$repo/creds.txt"
}}
remove_key() {{
  rm "$repo/creds.txt"
  commit removed
}}
set_range() {{
  export GITLEAKS_HISTORY_RANGE="$1..$(git -C "$repo" rev-parse HEAD)"
}}
case {scenario} in
  clean)
    echo hello >"$repo/a.txt"
    commit clean
    ;;
  secret)
    add_key
    commit secret
    ;;
  other_branch)
    # The checked-out branch is clean; another branch holds the key, as an
    # open pull request's ref does in a full-depth CI checkout.
    echo hello >"$repo/a.txt"
    commit clean
    git -C "$repo" checkout -q -b other
    add_key
    commit secret
    git -C "$repo" checkout -q -
    ;;
  range_base_secret|range_added|range_binary|range_corrupt|range_rename_added)
    echo hello >"$repo/a.txt"
    commit base
    if [[ {scenario} == range_base_secret ]]; then
      add_key
      commit secret
      remove_key
    fi
    git -C "$repo" branch -m base
    git -C "$repo" checkout -q -b pr
    case {scenario} in
      range_base_secret)
        echo change >>"$repo/a.txt"
        commit change
        ;;
      range_added|range_corrupt)
        echo change >>"$repo/a.txt"
        commit change
        ;;
      range_binary)
        printf '\\0binary content\\n' >"$repo/binary.dat"
        commit binary
        set_range "$(git -C "$repo" rev-parse base)"
        ;;
      range_rename_added)
        git -C "$repo" mv a.txt renamed.txt
        echo change >>"$repo/renamed.txt"
        commit changed
        ;;
    esac
    git -C "$repo" checkout -q base
    git -C "$repo" merge -q --no-ff pr -m merge
    if [[ {scenario} == range_corrupt ]]; then
      blob=$(git -C "$repo" rev-parse HEAD:a.txt)
      rm -f "$repo/.git/objects/${{blob:0:2}}/${{blob:2}}"
    fi
    ;;
  test_clean|test_secret|test_old_secret|test_unset)
    # gitleaks_history_test: the range is the second commit of the repository.
    if [[ {scenario} == test_old_secret ]]; then
      add_key
      commit old_secret
      remove_key
    fi
    echo hello >"$repo/a.txt"
    commit base
    if [[ {scenario} == test_secret ]]; then
      add_key
    else
      echo change >>"$repo/a.txt"
    fi
    commit change
    if [[ {scenario} != test_unset ]]; then
      set_range "$(git -C "$repo" rev-parse HEAD~1)"
    fi
    ;;
  test_removed_secret)
    # As on a pull request: the branch adds and removes the key, and the base
    # is the first parent of the merge.
    echo hello >"$repo/a.txt"
    commit base
    git -C "$repo" checkout -q -b pr
    add_key
    commit secret
    remove_key
    git -C "$repo" checkout -q -
    git -C "$repo" merge -q --no-ff pr -m merge
    set_range "$(git -C "$repo" rev-parse HEAD)^1"
    ;;
  test_merge_secret)
    # Neither parent of the merge holds the key.
    echo hello >"$repo/a.txt"
    commit base
    base=$(git -C "$repo" rev-parse HEAD)
    git -C "$repo" checkout -q -b pr
    echo change >>"$repo/a.txt"
    commit change
    git -C "$repo" checkout -q -
    git -C "$repo" merge -q --no-ff --no-commit pr
    add_key
    commit merge
    remove_key
    set_range "$base"
    ;;
  test_hidden_secret)
    # The change to a.txt gives gitleaks a commit to count, so the check for
    # zero commits can't be what fails.
    echo hello >"$repo/a.txt"
    echo 'creds.txt -diff' >"$repo/.gitattributes"
    commit base
    base=$(git -C "$repo" rev-parse HEAD)
    echo change >>"$repo/a.txt"
    add_key
    commit secret
    remove_key
    set_range "$base"
    ;;
  test_missing_base)
    # As on a push that creates a branch.
    add_key
    commit secret
    remove_key
    set_range 0000000000000000000000000000000000000000
    ;;
  test_shallow)
    echo hello >"$repo/a.txt"
    commit base
    base=$(git -C "$repo" rev-parse HEAD)
    echo change >>"$repo/a.txt"
    commit change
    # --no-local makes --depth work on a path. A file:// URL breaks on Windows.
    git clone -q --depth=1 --no-local "$repo" "$TEST_TMPDIR/shallow"
    repo="$TEST_TMPDIR/shallow"
    set_range "$base"
    ;;
  staged_clean | staged_secret)
    echo hello >"$repo/a.txt"
    commit base
    if [[ {scenario} == staged_secret ]]; then
      add_key
    else
      echo change >"$repo/creds.txt"
    fi
    git -C "$repo" add creds.txt
    ;;
  no_commits) ;;
  no_content) commit empty ;;
  corrupt)
    echo hello >"$repo/a.txt"
    commit corrupt
    blob=$(git -C "$repo" rev-parse HEAD:a.txt)
    rm -f "$repo/.git/objects/${{blob:0:2}}/${{blob:2}}"
    ;;
esac
status=0
BUILD_WORKSPACE_DIRECTORY="$repo" "$PWD/{subject}" {args} >"$TEST_TMPDIR/output" 2>&1 || status=$?
cat "$TEST_TMPDIR/output"
exit "$status"
"""

def _gitleaks_history_scenario_test_impl(ctx):
    driver = ctx.actions.declare_file(ctx.label.name + ".sh")
    ctx.actions.write(
        output = driver,
        content = _DRIVER.format(
            args = " ".join([shell.quote(arg) for arg in ctx.attr.subject_args]),
            git_dir = path_dir(ctx.attr.git),
            scenario = ctx.attr.scenario,
            subject = ctx.executable.subject.short_path,
        ),
        is_executable = True,
    )
    runfiles = ctx.runfiles(files = [ctx.executable.subject, ctx.executable.git])
    runfiles = runfiles.merge(ctx.attr.subject[DefaultInfo].default_runfiles)
    runfiles = runfiles.merge(ctx.attr.git[DefaultInfo].default_runfiles)
    executable, runfiles = shell_executable(ctx, driver, runfiles)
    return [DefaultInfo(executable = executable, runfiles = runfiles)]

gitleaks_history_scenario_test = rule(
    implementation = _gitleaks_history_scenario_test_impl,
    test = True,
    toolchains = SHELL_TOOLCHAINS,
    attrs = SHELL_ATTRS | {
        "git": attr.label(default = "@afakt_rules_git//:git", executable = True, cfg = "target", allow_files = True),
        "scenario": attr.string(mandatory = True, values = ["clean", "corrupt", "no_commits", "no_content", "other_branch", "range_added", "range_base_secret", "range_binary", "range_corrupt", "range_rename_added", "secret", "staged_clean", "staged_secret", "test_clean", "test_hidden_secret", "test_merge_secret", "test_missing_base", "test_old_secret", "test_removed_secret", "test_secret", "test_shallow", "test_unset"]),
        "subject": attr.label(mandatory = True, executable = True, cfg = "target"),
        "subject_args": attr.string_list(doc = "Arguments passed to the subject."),
    },
)
