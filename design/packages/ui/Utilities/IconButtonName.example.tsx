// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An icon button whose accessible name is the given label. The glyph is
// hidden from speech, so the label is all a screen reader announces.
import { Button } from '../Button/Button'
import { AccessibleIcon } from './Utilities'

export default function IconButtonName({ label }: { label: string }) {
  return (
    <Button>
      <AccessibleIcon label={label}><span>↻</span></AccessibleIcon>
    </Button>
  )
}
