import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { useState } from 'react'
import { Screen, Work, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run, SbC09PatternsTasks as tasks } from '@afakt/fixtures'
import { Progress } from '../Progress/Progress'
export default {
  title: 'Patterns/Estimates and progress',
  parameters: { layout: 'fullscreen' },
}

function ProgressScope({
  parent = false,
  applied = false,
  archive = false,
  breakdown = false,
  focus = false,
}) {
  const [accepted, accept] = useState(applied),
    [zero, limit] = useState(archive)
  const points = parent ? 8 : zero ? 0 : accepted ? 14 : 10
  return (
    <Screen
      counts={{ 'Active alarms': 0 }}
      title="Coastal routes · Progress"
      scope="Issues"
    >
      <section className="cell">
        <div className="row">
          <StatusChip state="Watch" />
          Review overdue scope · <Time iso={sample.snapshot} />
        </div>
        {!parent && (
          <label>
            <span className="reticle">
              <input
                type="checkbox"
                checked={zero}
                onChange={() => limit(!zero)}
              />
            </span>{' '}
            Archive only
          </label>
        )}
        <div className="row" role="status">
          {zero ? (
            'Unknown · No estimated points'
          ) : (
            <strong>
              <RecordText>{parent ? 0 : 6} of {points} points ·{' '}
              {parent ? 0 : Math.round(600 / points)}%</RecordText>
            </strong>
          )}
          <Count
            label="Issues without estimates"
            n={zero || parent ? 0 : accepted ? 1 : 2}
          />
        </div>
        <Progress
          value={zero ? null : parent ? 0 : 6}
          max={points || 1}
          aria-label="Completed points"
          style={{ width: '100%' }}
        />
        <div className="row">
          <Count label="Completed issues" n={parent ? 0 : zero ? 1 : 2} />
          <Count label="Original points" n={zero ? 0 : 8} />
          <Count label="Current points" n={points} />
        </div>
        {!zero && !parent && (
          <p><RecordText>Down from 75% as scope grew. Completed points stayed constant.</RecordText></p>
        )}
        <details open={breakdown}>
          <summary
            ref={(node) => {
              if (focus) node?.focus()
            }}
          >
            <RecordText>Scope breakdown · {parent ? 'Parent issue' : 'Child issues'}</RecordText>
          </summary>
          {parent ? (
            <p>
              Coastal route verification · In progress · Child estimates
              excluded
            </p>
          ) : (
            tasks.map(([name, , stage, n], i) =>
              zero && i !== 2 ? null : (
                <div key={name} className="row">
                  {name} · {stage}
                  {n !== null || (accepted && i === 3) ? (
                    <Count label="Points" n={n ?? 4} />
                  ) : (
                    'No estimate'
                  )}
                </div>
              ),
            )
          )}
        </details>
      </section>
      {!zero && !parent && (
        <section className="cell">
          <h2>Session proposal · Replay night route</h2>
          {accepted ? (
            'Accepted · Plan updated'
          ) : (
            <Button onClick={() => accept(true)}>Accept 4 points</Button>
          )}
          <p><RecordText>Factory evidence · Runtime 18 min · Separate from effort</RecordText></p>
          <Work record={run} />
        </section>
      )}
    </Screen>
  )
}

export const CycleScope = () => <ProgressScope />
export const ZeroAndUnset = () => <ProgressScope breakdown />
export const UnknownDenominator = () => <ProgressScope archive breakdown />
export const AcceptedEstimate = () => <ProgressScope applied breakdown />
export const BreakdownFocus = () => <ProgressScope focus />

export const ParentEstimate = () => <ProgressScope parent breakdown />
