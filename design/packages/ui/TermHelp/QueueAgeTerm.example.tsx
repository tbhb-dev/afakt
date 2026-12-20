// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Term help defines a word in place, by hover, focus or tap.
import { TermHelp } from './TermHelp'

export default function QueueAgeTerm() {
  return (
    <p>
      The <TermHelp term="queue age" definition="Time since the oldest waiting run entered the queue." /> is over its limit.
    </p>
  )
}
