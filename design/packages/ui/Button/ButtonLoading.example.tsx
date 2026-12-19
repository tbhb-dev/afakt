// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// While saving, the button stays disabled and says what it is doing.
import { Button } from './Button'

export default function ButtonLoading() {
  return (
    <Button aria-busy disabled>
      Submitting <code>SG-184</code>…
    </Button>
  )
}
