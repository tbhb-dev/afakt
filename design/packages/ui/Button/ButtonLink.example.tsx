// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A link that looks like a button: render the anchor through asChild.
import { Button } from './Button'

export default function ButtonLink() {
  return (
    <Button asChild className="issue-title">
      <a href="https://afakt.example/issues/SG-184">Restore session history</a>
    </Button>
  )
}
