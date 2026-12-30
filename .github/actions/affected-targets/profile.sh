#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# TEMPORARY, to measure tbhb-dev/afakt#2618. Runs COMMAND with a `bazel` that
# writes a profile for each call, samples the machine, and prints a report.
set -euo pipefail
dir=$(mktemp -d "${RUNNER_TEMP:?}/select-profile.XXXXXX")
mkdir "$dir/bin"
real=$(command -v bazel)
{
  printf '#!/usr/bin/env bash\ndir=%q\nreal=%q\n' "$dir" "$real"
  cat <<'SHIM'
id=$(date +%s%N)
args=() placed=
for arg; do
  # Trial: the first query fetches, beside its loading, two repositories that
  # the first cquery otherwise waits for.
  if [[ $arg == "attr(tags,"*"test_suite rule"* ]]; then
    arg="$arg + filter('^\$', @@hermetic_cc_toolchain++toolchains+zig_config//:* + @@gazelle++non_module_deps+bazel_gazelle_go_repository_tools//:*)"
  fi
  args+=("$arg")
  # A startup option's value can stand alone, so look for the command itself.
  if [[ -z $placed && $arg =~ ^(build|config|cquery|info|mod|query|shutdown|version)$ ]]; then
    placed=1
    args+=("--profile=$dir/$id.profile.gz" --noslim_profile
      --experimental_collect_pressure_stall_indicators
      --experimental_collect_skyframe_counts_in_profiler)
  fi
done
rc=$(grep -ohE -- '--(disk|remote)_cache=' "$HOME/.bazelrc" 2>/dev/null | sed 's/=//' | tr '\n' ' ')
start=$(date +%s.%N)
status=0
# Bazel gets the job's own PATH.
PATH=${PATH#"$dir/bin:"} "$real" "${args[@]}" 2>"$dir/$id.err" || status=$?
cat "$dir/$id.err" >&2
printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$id" "$start" "$(date +%s.%N)" "$status" "${rc:-none}" \
  "$(printf '%s ' "$@" | tr '\n\t' '  ' | cut -c1-160)" >>"$dir/calls.tsv"
exit "$status"
SHIM
} >"$dir/bin/bazel"
chmod +x "$dir/bin/bazel"

sample() {
  while :; do
    date +%s.%N | tr -d '\n'
    for kind in cpu io memory; do
      awk '$1 == "some" { sub("total=", "", $5); printf "\t%s", $5 }' "/proc/pressure/$kind"
    done
    # Busy and iowait ticks of all processors.
    awk '$1 == "cpu" { printf "\t%d\t%d", $2 + $3 + $4 + $7 + $8, $6 }' /proc/stat
    unpacking=$(cat /proc/[0-9]*/comm 2>/dev/null | grep -cxE 'tar|zstd|unzstd' || true)
    printf '\t%s\n' "$unpacking"
    sleep 2
  done
}
sample >"$dir/samples.tsv" &
sampler=$!
trap 'kill "$sampler" 2>/dev/null || true' EXIT

start=$(date +%s.%N)
status=0
PATH="$dir/bin:$PATH" "$@" || status=$?
end=$(date +%s.%N)
kill "$sampler" 2>/dev/null || true

token=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
echo "::stop-commands::$token"
cpus=$(nproc)
hertz=$(getconf CLK_TCK)
echo "processors: $cpus; ticks per second: $hertz"
free -g
python3 -I "$GITHUB_WORKSPACE/ci/select/profile.py" "$dir" "$start" "$end" "$hertz" || true
echo "--- target-determinator's own log lines"
grep -hE '^[0-9]{4}/[0-9]{2}/[0-9]{2} ' "$RUNNER_TEMP"/affected-targets.*/target-determinator.log 2>/dev/null |
  cut -c1-200 | head -80 || true
echo "::$token::"
exit "$status"
