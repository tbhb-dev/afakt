// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The glyph is hidden from speech, and the label names the action.
import { Button } from '../Button/Button'
import { AccessibleIcon } from './Utilities'

export default function RetryIconButton() {
  return (
    <Button>
      <AccessibleIcon label="Retry run 42"><span>↻</span></AccessibleIcon>
    </Button>
  )
}
