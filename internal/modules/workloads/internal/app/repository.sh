#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -eu
cd "$1"
git init -q --template= --object-format="$2" .
cat >.git/copy.bundle
git bundle unbundle .git/copy.bundle >/dev/null
rm .git/copy.bundle
git config user.name 'afakt workload'
git config user.email workload@afakt.internal
git read-tree --reset -u "$3"
git update-ref --no-deref HEAD "$3"
