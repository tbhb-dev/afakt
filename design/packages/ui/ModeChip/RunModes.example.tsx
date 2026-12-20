// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The chip says who moves the run forward next.
import { ModeChip } from './ModeChip'

export default function RunModes() {
  return (
    <div className="row">
      <ModeChip mode="Automatic" />
      <ModeChip mode="Held" />
      <ModeChip mode="Manual" />
    </div>
  )
}
