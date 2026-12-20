// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One key per Kbd, joined by the word the reader would say.
import { Kbd } from './Kbd'

export default function SearchShortcut() {
  return <p>Press <Kbd>/</Kbd> to search the log, then <Kbd>Enter</Kbd> for the next match.</p>
}
