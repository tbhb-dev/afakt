#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
cue=$PWD/$1
cd docs/src/records/language
"$cue" vet -c -d '#Call' steps.cue call.json
"$cue" vet -c -d '#Return' steps.cue return.json
for invalid in '{"kind":"return","outcome":"passed","retry":{"maxAttempts":2}}' \
  '{"kind":"call","use":{"operation":"agent.run"},"next":"verify","maxVisits":3}'; do
  if echo "$invalid" | "$cue" vet -c -d '#Step' steps.cue json: -; then
    exit 1
  fi
done
if [[ $# == 2 ]]; then
  : "${RACKET:?Pass --test_env=RACKET=/absolute/path/to/racket}"
  exec "$RACKET" repair.rkt
fi
