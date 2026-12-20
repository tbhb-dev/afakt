// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The link names its destination, so it makes sense read on its own.
import { Link } from './Link'

export default function LinkToAttempt() {
  return (
    <p>
      The release feed timed out on <Link href="https://example.com/runs/SG-179/attempts/3">attempt 3 of SG-179</Link>.
    </p>
  )
}
