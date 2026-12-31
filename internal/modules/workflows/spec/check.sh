#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail

cue=$1
spec=internal/modules/workflows/spec
"$cue" vet -c -d '#Cases' "$spec/wait.cue" "$spec/cases.json"

if [[ $# == 2 ]]; then
  : "${RACKET:?Pass --test_env=RACKET=/absolute/path/to/racket}"
  exec "$RACKET" "$2" "$spec/cases.json"
fi
