import React from 'react'
import { Button } from '../Button/Button'
import '../Instruments/LinkedRecords.css'

export function Countdown({ remaining, held, onToggle, children }: {
  /** The seconds left. At 0 the countdown is complete. */
  remaining: number
  /** Whether the countdown is on hold. The caller stops the time. */
  held: boolean
  /** Runs when a reader selects Hold or Resume. Without it there is no button. */
  onToggle?: () => void
  /** Content to show between the status and the button. */
  children?: React.ReactNode
}) {
  const finished = remaining === 0
  return (
    <section className="ground">
      <h2>Countdown</h2>
      <code role="timer">T−{Math.floor(remaining / 60)} min {remaining % 60} s</code>
      <div role="status">{held ? 'On hold' : finished ? 'Countdown complete' : 'Countdown running'}</div>
      {children}
      {onToggle && <Button disabled={finished} onClick={onToggle}>
        {held ? 'Resume' : 'Hold'}
      </Button>}
    </section>
  )
}
