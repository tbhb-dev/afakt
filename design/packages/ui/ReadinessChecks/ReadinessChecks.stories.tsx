import { RecordText } from '../RecordText/RecordText'
import { Button } from '../Button/Button'
import React from 'react'
import '../Instruments/LinkedRecords.css'

export default { title: 'Patterns/Readiness checks' }

export const StatusWallTile = () => (
  <div>
    {[
      ['Telemetry', 'Go', '82 ms'],
      ['Queue', 'Watch', '940 ms'],
      ['Navigation', 'Unknown', 'Evidence expired'],
    ].map(([check, status, value]) => (
      <section className="ground" key={check}>
        <h2 className="afakt-text-label-small">{check}</h2>
        <div className="linked-record" data-status={status}>
          <i aria-hidden="true" /><strong>{status}</strong>
          <span className={status === 'Unknown' ? 'muted' : 'afakt-text-data-large'}>{value}</span>
        </div>
      </section>
    ))}
  </div>
)

export const AlarmList = () => (
  <section className="ground">
    <h2>Alarms by priority</h2>
    <ol role="list">
      <li className="linked-record" data-status="P1 High">
        <i aria-hidden="true" /><span><RecordText>P1</RecordText> High · Receiver offline · Switch to standby · <code>4 min</code></span><strong>Unacknowledged</strong>
      </li>
      <li className="linked-record" data-status="P2 Medium">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Queue rising · Check capacity · <code>8 min</code></span><strong>Acknowledged</strong>
      </li>
      <li className="linked-record" data-status="P2 Medium">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Slow replay · Check receiver · <code>2 min</code></span><strong>Unacknowledged</strong>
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
        <li className="linked-record" data-status="Go">
          <i aria-hidden="true" /><span><code>T−10 min</code> · Check evidence</span><strong>Go</strong>
        </li>
        <li className="linked-record" data-status={held ? 'Watch' : 'Go'} aria-current={held ? 'step' : undefined}>
          <i aria-hidden="true" /><span><code>T−2 min</code> · Verify poll</span><strong>{held ? 'Hold' : 'Go'}</strong>
        </li>
        <li className="linked-record" aria-current={held ? undefined : 'step'}>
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
      <li className="linked-record" data-status="Go">
        <i aria-hidden="true" /><span>Telemetry</span><strong>Go</strong>
      </li>
      <li className="linked-record" data-status="No-go">
        <i aria-hidden="true" /><span>Navigation · Replay incomplete</span><strong>No-go</strong>
      </li>
      <li className="linked-record" data-status="Unknown">
        <i aria-hidden="true" /><span>Tracking</span><strong>No response</strong>
      </li>
    </ul>
  </section>
)
