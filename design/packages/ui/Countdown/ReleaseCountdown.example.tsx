// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Hold pauses the release countdown and Resume restarts it from the same time.
import React from 'react'
import { Countdown } from './Countdown'

export default function ReleaseCountdown() {
  const [held, setHeld] = React.useState(false)
  return (
    <div className="designed">
      <Countdown remaining={754} held={held} onToggle={() => setHeld(!held)}>
        <p>Release r42 to production</p>
      </Countdown>
    </div>
  )
}
