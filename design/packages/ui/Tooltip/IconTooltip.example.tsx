// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The tooltip repeats the button's name for sighted pointer and keyboard users.
import { Button } from '../Button/Button'
import { Tooltip } from './Tooltip'

export default function IconTooltip() {
  return (
    <Tooltip text="Retry run 42">
      <Button aria-label="Retry run 42">↻</Button>
    </Tooltip>
  )
}
