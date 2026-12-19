import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { useState } from 'react'
import { Screen, Work } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { SbC09PatternsRun as run } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Disabled states',
  parameters: { layout: 'fullscreen' },
}

function Gate({
  approved = false,
  permitted = true,
  focusable = false,
  merged = false,
}) {
  const [review, pass] = useState(approved),
    [authority, allow] = useState(permitted),
    [result, set] = useState(merged ? 'Merged revision 7' : '')
  const reason =
    result ||
    (!review
      ? 'Merge waits for review. Ask Iris to review the replay.'
      : !authority
        ? 'Merge requires the release role. Request access.'
        : 'Merge available.')
  const record = { ...run, state: reason }
  return (
    <Screen counts={{ 'Active alarms': 1 }} title="Merge flight controls">
      <div className="pairing">
        {['Session', 'Factory record'].map((label, i) => (
          <section className="cell" key={label}>
            <h2>{label}</h2>
            <Work panel={!i} record={record} />
          </section>
        ))}
      </div>
      <section className="cell">
        <div className="row">
          <Button
            primary
            autoFocus={focusable}
            aria-disabled={focusable && !review}
            disabled={(!focusable && !review) || !authority || !!result}
            aria-describedby="gate"
            onClick={() => authority && review && set('Merged revision 7')}
          >
            Merge
          </Button>
          <span id="gate" role="status">
            <RecordText>{reason}</RecordText>
          </span>
        </div>
        {!result && (
          <div className="row">
            {!review && (
              <Button onClick={() => pass(true)}>Receive Iris’s review</Button>
            )}
            <Button onClick={() => allow(!authority)}>
              {authority ? 'Revoke release role' : 'Restore release role'}
            </Button>
          </div>
        )}
      </section>
      <section className="cell">
        <h2>Replay monitor</h2>
        <div className="row">
          <Button disabled>Acknowledge</Button>Only the on-call operator can
          confirm seeing this alarm. Evaluation continues.
        </div>
        <p>Spare monitor · Disabled · No evaluation</p>
      </section>
    </Screen>
  )
}

export const ReviewGate = () => <Gate />
export const MissingAuthority = () => <Gate approved permitted={false} />
export const RestoredAvailability = () => <Gate approved />
export const FocusableUnavailable = () => <Gate focusable />
export const Submitted = () => <Gate approved merged />
