// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Write the term before TermHelp, which shows only the question mark button.
import { TermHelp } from './TermHelp'

export default function QueueAgeTerm() {
  return (
    <p>
      The queue age <TermHelp term="queue age" definition="Time since the oldest waiting run entered the queue." /> is over its limit.
    </p>
  )
}
