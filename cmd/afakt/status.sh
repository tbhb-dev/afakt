#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu
revision=$(git rev-parse HEAD)
echo "STABLE_GIT_COMMIT $revision"
echo "STABLE_VERSION ${AFAKT_VERSION:-$revision}"
