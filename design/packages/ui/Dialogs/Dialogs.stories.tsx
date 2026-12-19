import React from 'react'
import { useState, useEffect, useRef } from 'react'
import { Screen, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { Review } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Dialogs',
  parameters: { layout: 'fullscreen' },
}
function Proposal({ failure = '' }) {
  const [open, set] = useState(false),
    [done, finish] = useState(false)
  const receipt = useRef<HTMLParagraphElement>(null)
  useEffect(() => {
    if (done) receipt.current?.focus()
  }, [done])
  return (
    <Screen
      title="Replay workspace"
      counts={{ 'Active alarms · ◆ P2 Medium': 1 }}
    >
      <div className="warn">
        <AlarmBadge
          priority={2}
          cause="Signing lease expiring"
          count="Release"
        />
      </div>
      <Work panel />
      {done ? (
        <p role="status" ref={receipt} tabIndex={-1}>
          Draft deleted · Receipt DR-18
        </p>
      ) : (
        <section className="cell">
          <label>
            Replay draft
            <span className="reticle"><textarea defaultValue="Compare winter checkpoint traces." /></span>
          </label>
          <Button onClick={() => set(true)}>Delete replay draft</Button>
        </section>
      )}
      {open && (
        <Review
          action="Delete replay draft"
          failure={failure}
          close={() => set(false)}
          finish={() => {
            set(false)
            finish(true)
          }}
        />
      )}
    </Screen>
  )
}
export const Confirmation = () => <Proposal />
export const Rejection = () => <Proposal failure="Rejected" />
export const RevisedEvidence = () => <Proposal failure="Changed" />
