// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each state pairs its word with a mark, so it reads without color.
import { StateChip } from './StateChip'

export default function WorkStates() {
  return (
    <div className="row">
      <StateChip state="Routine" />
      <StateChip state="Watch" />
      <StateChip state="Decision" />
      <StateChip state="Unknown" />
      <StateChip state="Ended" />
    </div>
  )
}
