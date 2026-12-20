// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Hold pauses the release countdown and Resume restarts it from the same time.
import React from 'react'
import { Countdown } from './Countdown'

export default function ReleaseCountdown() {
  const [held, setHeld] = React.useState(false)
  const [remaining, setRemaining] = React.useState(754)
  React.useEffect(() => {
    if (held || remaining === 0) return
    const tick = setTimeout(() => setRemaining(remaining - 1), 1000)
    return () => clearTimeout(tick)
  }, [held, remaining])
  return (
    <div className="designed">
      <Countdown remaining={remaining} held={held} onToggle={() => setHeld(!held)}>
        <p>Release r42 to production</p>
      </Countdown>
    </div>
  )
}
