#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# IMAGE [TAG]: print "COUNT COMMIT" of the build that has TAG (latest by default),
# or nothing if no build has it. Exit with 3 if the package doesn't exist yet.
image=${1:?supply the image}
channel=${2:-latest}
case $channel in
latest) prefix="" ;;
next) prefix="next-" ;;
*)
  echo "unknown tag: $channel" >&2
  exit 2
  ;;
esac
# versions_page PAGE: print GitHub's answer. When GitHub itself fails (500 to 599), ask
# again, for 30 seconds of pauses. Any other error is final.
versions_page() {
  local pause answer error status
  error=$(mktemp)
  for pause in 2 4 8 16 last; do
    status=0
    answer=$(gh api "/orgs/tbhb-dev/packages/container/afakt-$image/versions?per_page=100&page=$1" 2>"$error") || status=$?
    cat "$error" >&2
    if ((status == 0)) || [[ $pause == last ]] || ! grep -q '(HTTP 5[0-9][0-9])' "$error"; then
      break
    fi
    sleep "$pause"
  done
  rm -f "$error"
  printf '%s\n' "$answer"
  return "$status"
}
# GitHub lists the newest versions first, so one request is nearly always enough,
# however many versions there are. The result doesn't depend on that order.
for ((page = 1; ; page++)); do
  if ! versions=$(versions_page "$page"); then
    # New packages have no versions endpoint yet.
    if ((page == 1)) && jq -e '.status == "404" or .message == "Not Found"' <<<"$versions" >/dev/null; then
      exit 3
    fi
    exit 1
  fi
  # A digest can carry several development tags when rebuilding produced identical
  # bytes. With -e, an empty answer is an error, and not the end of the list.
  build=$(jq -er --arg channel "$channel" --arg prefix "$prefix" '
    if . == [] then "none" else
      [.[].metadata.container.tags | select(index($channel))]
      | if . == [] then "next" else
          [.[][] | capture("^\($prefix)v[0-9]+[.][0-9]+[.]0-dev[.](?<count>[0-9]+)_(?<sha>[0-9a-f]{7,40})$")]
          | max_by(.count | tonumber) | if . then "\(.count) \(.sha)" else "none" end
        end
    end' <<<"$versions")
  case $build in
  next) ;;
  none) exit 0 ;;
  *)
    echo "$build"
    exit 0
    ;;
  esac
done
