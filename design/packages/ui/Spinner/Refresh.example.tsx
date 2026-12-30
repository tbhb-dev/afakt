// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The old content stays, and the spinner sits beside the button that asked.
import React, { useId, useState } from 'react'
import { Button } from '../Button/Button'
import { Spinner } from './Spinner'

export default function Refresh() {
  const id = useId()
  const [state, set] = useState<'idle' | 'refreshing' | 'answered'>('idle')
  const busy = state === 'refreshing'
  return (
    <div className="stack">
      <section className="stack" aria-labelledby={id} aria-busy={busy}>
        <h2 id={id}>Server checks</h2>
        <p>4 of 4 checks passed</p>
      </section>
      <div className="row">
        <Button onClick={() => set('refreshing')}>Refresh</Button>
        {busy && <Spinner label="Refreshing" />}
        {busy && <Button onClick={() => set('answered')}>Receive the answer</Button>}
      </div>
      <p role="status">{state === 'answered' && 'Checks refreshed'}</p>
    </div>
  )
}
