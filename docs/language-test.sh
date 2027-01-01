#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
cue=$PWD/$1
cd docs/src/records/language
"$cue" fmt --diff steps.cue phases.cue
"$cue" vet -c -d '#Phases' phases.cue phases.json
for file in examples/*.json; do
  "$cue" vet -c -d '#Step' steps.cue "$file"
done
for invalid in '{"kind":"call","use":{"operation":"agent.run"},"next":"verify","onLimit":"stop"}' \
  '{"kind":"call","use":{"operation":"agent.run"},"next":"verify","maxVisits":0,"onLimit":"stop"}' \
  '{"kind":"call","use":{"operation":"agent.run"},"next":"verify","retry":{"maxAttempts":0}}' \
  '{"kind":"return","outcome":"passed","retry":{"maxAttempts":2}}' \
  '{"kind":"call","use":{"operation":"agent.run"},"next":"verify","maxVisits":3}'; do
  if echo "$invalid" | "$cue" vet -c -d '#Step' steps.cue json: -; then
    exit 1
  fi
done
if [[ $# == 2 ]]; then
  : "${RACKET:?Pass --test_env=RACKET=/absolute/path/to/racket}"
  "$RACKET" lifecycle.rkt
  exec "$RACKET" repair.rkt
fi
