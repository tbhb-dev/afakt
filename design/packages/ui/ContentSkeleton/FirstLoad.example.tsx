// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The caller owns the heading, the busy region and the words.
import React, { useId, useState } from 'react'
import { Button } from '../Button/Button'
import { ContentSkeleton } from './ContentSkeleton'

export default function FirstLoad() {
  const id = useId()
  const [answered, answer] = useState(false)
  return (
    <div className="stack">
      <section className="stack" aria-labelledby={id} aria-busy={!answered}>
        <h2 id={id}>Server checks</h2>
        {answered ? <p>4 of 4 checks passed</p> : <ContentSkeleton />}
      </section>
      <p role="status">{answered ? 'The server answered' : 'Asking the server'}</p>
      <Button onClick={() => answer(!answered)}>{answered ? 'Load again' : 'Receive the answer'}</Button>
    </div>
  )
}
