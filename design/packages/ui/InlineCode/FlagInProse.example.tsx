// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Inline code marks a literal the reader types or reads in a file.
import { InlineCode } from './InlineCode'

export default function FlagInProse() {
  return <p>Raise <InlineCode>feed.timeout</InlineCode> to <InlineCode>5s</InlineCode> and rerun the check.</p>
}
