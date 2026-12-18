import React from 'react'
import { Button } from '../Button/Button'
import '../Instruments/LinkedRecords.css'

export function Countdown({ remaining, held, onToggle, children }: React.PropsWithChildren<{
  remaining: number
  held: boolean
  onToggle?: () => void
}>) {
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
