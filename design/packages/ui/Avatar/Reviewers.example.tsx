// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Without an image, the avatar shows initials and keeps the full name for speech.
import { Avatar } from './Avatar'

export default function Reviewers() {
  return (
    <div className="row">
      <Avatar name="Ada Chen" />
      <Avatar name="Grace Okafor" />
    </div>
  )
}
