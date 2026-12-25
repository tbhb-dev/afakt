#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# stop.sh RUN: requests cancellation while preserving the first reason.
set -eu
cd "$1"
(set -C && echo cancelled >stop) 2>/dev/null || [ -e stop ]
