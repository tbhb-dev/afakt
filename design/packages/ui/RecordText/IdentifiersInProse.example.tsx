// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Identifiers, counts and durations inside prose take the record face.
import { RecordText } from './RecordText'

export default function IdentifiersInProse() {
  return (
    <p>
      <RecordText>Run 42 of SG-179 failed on 3f9c2a1 after 12 min and used 2 slots.</RecordText>
    </p>
  )
}
