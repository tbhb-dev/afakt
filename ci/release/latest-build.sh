#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

# IMAGE: print "COUNT COMMIT" of the build that has the tag latest, or nothing if
# no build has it. Exit with 3 if the package doesn't exist yet.
image=${1:?supply the image}
# GitHub lists the newest versions first, so one request is nearly always enough,
# however many versions there are. The result doesn't depend on that order.
for ((page = 1; ; page++)); do
  if ! versions=$(gh api "/orgs/tbhb-dev/packages/container/afakt-$image/versions?per_page=100&page=$page"); then
    # New packages have no versions endpoint yet.
    if ((page == 1)) && jq -e '.status == "404" or .message == "Not Found"' <<<"$versions" >/dev/null; then
      exit 3
    fi
    exit 1
  fi
  # A digest can carry several development tags when rebuilding produced identical
  # bytes. With -e, an empty answer is an error, and not the end of the list.
  build=$(jq -er '
    if . == [] then "none" else
      [.[].metadata.container.tags | select(index("latest"))]
      | if . == [] then "next" else
          [.[][] | capture("^v[0-9]+[.][0-9]+[.]0-dev[.](?<count>[0-9]+)_(?<sha>[0-9a-f]{7,40})$")]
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
