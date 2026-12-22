#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
# Build targets and print the file each one produced, one path per line in
# argument order. The paths come from the build's own event stream. A later
# `cquery` also reads the `test` options, so it can name another configuration.
# Arguments that start with `-` are build flags. Targets are absolute labels.
set -euo pipefail

events=$(mktemp)
trap 'rm -f "$events"' EXIT
bazelisk build --build_event_json_file="$events" "$@" >&2

for label in "$@"; do
  [[ $label == -* ]] && continue
  jq -ers --arg label "$label" '
    (map(select(.id.namedSet) | {(.id.namedSet.id): .namedSetOfFiles.files}) | add) as $sets
    | [.[] | select(.id.targetCompleted.label == $label) | .completed.outputGroup[]
        | select(.name == "default") | .fileSets[].id | $sets[.][].uri]
    | if length == 1 and (.[0] | startswith("file://")) then .[0][7:]
      else error("expected one local output of \($label), got \(.)") end
  ' "$events"
done
