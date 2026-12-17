import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBRevisedWindows as revisedWindows } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Screen, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { SbC10PatternsRecords as records, SbC10PatternsWindows as windows } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  title: 'Patterns/Roadmaps and milestones',
  parameters: { layout: 'fullscreen' },
}
function Roadmap({
  byOwner = false,
  initialRevised = false,
  initialUndated = false,
  initialList = false,
  initialIndex = -1,
}) {
  const [rows, save] = useState(initialUndated ? [] : initialRevised ? revisedWindows : windows),
    [index, select] = useState(initialIndex),
    [list, toggle] = useState(initialList),
    [message, say] = useState('')
  const current = rows[index]
  return (
    <Screen title="December 2026 · Continuous navigation" scope="Issues">
      <div className="row">
        <span className="signal">
          {byOwner ? 'Grouped by owner' : 'Outcome · Restore the last route within two seconds'}
        </span>
        <Button aria-pressed={list} onClick={() => toggle(!list)}>
          {list ? 'Show timeline' : 'Show list'}
        </Button>
      </div>
      {!list && rows.length > 0 && (
        <section className="cell">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <span><RecordText>1 Dec</RecordText></span>
            <span><RecordText>15 Dec</RecordText></span>
            <span><RecordText>31 Dec</RecordText></span>
          </div>
          {[
            'Initiative · Continuous navigation',
            'Epic · Receiver recovery',
            'Epic · Pilot rollout',
          ].map((x, i) => (
            <div key={x}>
              {byOwner && (i < 2 ? 'Mina · ' : 'Theo · ')}{x}
              <div
                style={{
                  marginInlineStart: [0, 0, '50%'][i],
                  width: ['92%', '52%', '42%'][i],
                  borderBottom:
                    'var(--tbhbdev-space-4) solid var(--tbhbdev-edge)',
                }}
              />
            </div>
          ))}
        </section>
      )}
      <div role="status">{message}</div>
      {rows.map(
        ([title, owner, target, forecast, state, proof, reason, actual], i) => (
          <section className="cell" key={title}>
            <div className="row">
              <Button onClick={() => select(i)} aria-describedby={'dates' + i}>
                {title}
              </Button>
              <StatusChip
                state={
                  state === 'Reached'
                    ? 'Ended'
                    : state === 'Upcoming'
                      ? 'Routine'
                      : 'Watch'
                }
              >
                {state === 'Late' ? 'Watch · Late' : state}
              </StatusChip>
              {owner}
            </div>
            <p id={'dates' + i}>
              <RecordText>Target {target} · Forecast {forecast} · Variance{' '}
              {(Date.parse(forecast) - Date.parse(target)) / 86400000} days ·
              Actual {actual || (i === 0 ? '2026-12-04' : 'Pending')}</RecordText>
            </p>
            <p>
              <RecordText>{state === 'Reached' ? 'Observed' : 'Required'} · {proof}</RecordText>
            </p>
            {reason && <p><RecordText>Forecast change · {reason}</RecordText></p>}
            {i > 0 && (
              <p>
                {rows[i - 1][4] === 'Reached' ? 'Dependency met' : 'Waiting on'}{' '}
                <Button onClick={() => select(i - 1)}>{rows[i - 1][0]}</Button>{' '}
                · A delay moves {title.toLowerCase()} testing.
              </p>
            )}
          </section>
        ),
      )}
      <h2>Undated · Southern pool expansion</h2>
      {current && (
        <Sheet title={current[0]} close={() => select(-1)}>
          <p><RecordText>{current[4]} · {current[1]} · Target {current[2]} · Forecast {current[3]}</RecordText></p>
          <Work record={records[4]} />
          <p>
            <RecordText>{current[4] === 'Reached' ? 'Deployment proof' : 'Acceptance'} ·{' '}
            {current[5]}</RecordText>
          </p>
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault()
              const data = new FormData(e.currentTarget)
              const next = [...current]
              next[3] = String(data.get('date'))
              next[6] = [current[6], String(data.get('reason'))]
                .filter(Boolean)
                .join(' · ')
              if (next[4] !== 'Reached' && next[2] >= '2026-12-14')
                next[4] = next[3] > next[2] ? 'At risk' : 'Upcoming'
              if (data.get('proof') && next[4] !== 'Reached') {
                next[4] = 'Reached'
                next[5] = String(data.get('proof'))
                next[7] = '2026-12-14'
              }
              save(rows.map((r, i) => (i === index ? next : r)))
              say(next[0] + ' · ' + next[4] + ' · Forecast ' + next[3])
              select(-1)
            }}
          >
            <label>
              Forecast
              <span className="reticle">
                <input
                  name="date"
                  type="date"
                  required
                  defaultValue={current[3]}
                />
              </span>
            </label>
            <label>
              Reason or revised scope
              <span className="reticle">
                <input required name="reason" pattern=".*\S.*" />
              </span>
            </label>
            {current[4] !== 'Reached' && (
              <label>
                Observed deployment proof to mark reached
                <span className="reticle">
                  <input name="proof" pattern=".*\S.*" />
                </span>
              </label>
            )}
            <Button primary>Save milestone</Button>
          </form>
        </Sheet>
      )}
    </Screen>
  )
}

export const DecemberAgenda = () => <Roadmap />
export const DatedList = () => <Roadmap initialList />
export const Reached = () => <Roadmap initialIndex={0} />
export const Late = () => <Roadmap initialIndex={1} />
export const AtRisk = () => <Roadmap initialIndex={2} />
export const Upcoming = () => <Roadmap initialIndex={3} />
export const RevisedForecast = () => <Roadmap initialRevised />
export const UndatedOnly = () => <Roadmap initialUndated initialList />

export const OwnerTimeline = () => <Roadmap byOwner />
