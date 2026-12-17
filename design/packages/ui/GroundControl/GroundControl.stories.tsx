import { RecordText } from '../RecordText/RecordText'
import { Button } from '../Button/Button'
import React from 'react'
import '../Instruments/Instruments.css'

export default { title: 'Patterns/Ground control' }

export const StatusWallTile = () => (
  <div>
    {[
      ['Telemetry', 'Go', '82 ms'],
      ['Queue', 'Caution', '940 ms'],
      ['Navigation', 'Unknown', 'Evidence expired'],
    ].map(([station, status, value]) => (
      <section className="ground" key={station}>
        <h2 className="tbhbdev-text-label-small">{station}</h2>
        <div className="instrument" data-status={status}>
          <i aria-hidden="true" /><strong>{status}</strong>
          <span className={status === 'Unknown' ? 'muted' : 'tbhbdev-text-data-large'}>{value}</span>
        </div>
      </section>
    ))}
  </div>
)

export const CautionAndWarningList = () => (
  <section className="ground">
    <h2>Cautions and warnings</h2>
    <ol role="list">
      <li className="instrument" data-status="Warning">
        <i aria-hidden="true" /><span><RecordText>P1</RecordText> High · Receiver offline · Switch to standby · <code>4 min</code> · Unacknowledged</span><strong>Warning</strong>
      </li>
      <li className="instrument" data-status="Caution">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Queue rising · Check capacity · <code>8 min</code> · Acknowledged</span><strong>Caution</strong>
      </li>
      <li className="instrument" data-status="Caution">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Slow replay · Check receiver · <code>2 min</code> · Unacknowledged</span><strong>Caution</strong>
      </li>
    </ol>
  </section>
)

export function Countdown() {
  const [remaining, setRemaining] = React.useState(120)
  const [held, setHeld] = React.useState(true)
  const finished = remaining === 0
  React.useEffect(() => {
    if (held || finished) return
    const timer = setInterval(() => setRemaining(seconds => Math.max(0, seconds - 1)), 1000)
    return () => clearInterval(timer)
  }, [held, finished])
  return (
    <section className="ground">
      <h2>Release countdown</h2>
      <code role="timer">T−{Math.floor(remaining / 60)} min {remaining % 60} s</code>
      <div role="status">{held ? 'Hold · Wait for poll' : finished ? 'Countdown complete' : 'Poll verified · Countdown resumed'}</div>
      <ol role="list">
        <li className="instrument" data-status="Go">
          <i aria-hidden="true" /><span><code>T−10 min</code> · Check evidence</span><strong>Go</strong>
        </li>
        <li className="instrument" data-status={held ? 'Caution' : 'Go'} aria-current={held ? 'step' : undefined}>
          <i aria-hidden="true" /><span><code>T−2 min</code> · Verify poll</span><strong>{held ? 'Hold' : 'Go'}</strong>
        </li>
        <li className="instrument" aria-current={held ? undefined : 'step'}>
          <i aria-hidden="true" /><span><code>T−0 min</code> · Release</span><strong>{finished ? 'Await authorization' : 'Pending'}</strong>
        </li>
      </ol>
      <Button disabled={finished} onClick={() => setHeld(!held)}>
        {held ? 'Poll verified · Resume' : 'Hold'}
      </Button>
    </section>
  )
}

export const GoNoGoPoll = () => (
  <section className="ground">
    <h2>Release poll</h2>
    <strong>Hold · Resolve the no-go and collect all responses.</strong>
    <ul role="list">
      <li className="instrument" data-status="Go">
        <i aria-hidden="true" /><span>Telemetry</span><strong>Go</strong>
      </li>
      <li className="instrument" data-status="No-go">
        <i aria-hidden="true" /><span>Navigation · Replay incomplete</span><strong>No-go</strong>
      </li>
      <li className="instrument" data-status="Unknown">
        <i aria-hidden="true" /><span>Tracking</span><strong>No response</strong>
      </li>
    </ul>
  </section>
)
