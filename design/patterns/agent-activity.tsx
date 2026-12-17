import { RecordText } from '../_lib/record-text'
import React, { useState } from 'react'
import { steps } from '../_lib/fixtures/sb-c08-patterns'
import { Button } from '../components/button'
import { StatusChip } from '../components/status-chip'
import { Count, Stamp, Work } from './interaction-patterns'

export function Activity({
  attempt,
  locked = false,
  collapsed = false,
  expanded = -1,
  recovered = false,
  known = true,
  focus = false,
}: {
  locked?: boolean
  collapsed?: boolean
  expanded?: number
  recovered?: boolean
  known?: boolean
  focus?: boolean
  attempt?: [boolean, (retry: boolean) => void]
}) {
  const local = useState(recovered)
  const [retry, set] = attempt ?? local
  return (
    <section className="cell">
      <div className="row">
        {known && (
          <>
            <Count label="Step" n={retry ? 3 : 2} />
            <Count label="Plan" n={3} />
          </>
        )}
        {retry ? 'Compare traces' : 'Test reconnect'}
      </div>
      <details open={!collapsed}>
        <summary>
          Trace reconnect · Failed attempt{' '}
          {retry ? '· Recovered' : '· Waiting for traces'}
        </summary>
        {steps.map(([verb, target, status, result], i) => (
          <details open={expanded === i} className="cell" key={verb}>
            <summary
              ref={(node) => {
                if (focus && expanded === i) node?.focus()
              }}
            >
              {verb} <code>{target}</code> · <Stamp m={i - 5} /> ·{' '}
              <StatusChip state={status === 'Complete' ? 'Ended' : 'Watch'}>
                {status}
                {retry && i > 0 ? ' → Complete' : ''}
              </StatusChip>
            </summary>
            <p><RecordText>{`Input · ${target} · fixture winter-7`}</RecordText> · token [redacted]</p>
            <p>
              <RecordText>{`Attempt 1 · ${result}`}</RecordText> <code>bf02c1a</code> ·{' '}
              <Stamp m={i - 5} date />
            </p>
            {i === 1 && (
              <Button
                disabled={locked}
                aria-disabled={locked || retry}
                onClick={(e) => {
                  if (!retry) {
                    set(true)
                    e.currentTarget
                      .closest('details')
                      ?.querySelector('summary')
                      ?.focus()
                  }
                }}
              >
                Retry reconnect test
              </Button>
            )}
            {retry && i > 0 && (
              <p>
                <RecordText>{`${i === 1 ? 'Attempt 2 · ' : ''}Checkpoint 42 matches · bf02c1a`}</RecordText> ·{' '}
                <Stamp date />
              </p>
            )}
          </details>
        ))}
      </details>
      <div role="status">
        {retry
          ? 'Trace comparison complete'
          : 'Watch · Local test only. No live traffic affected.'}
      </div>
      <Work panel />
    </section>
  )
}
