import React from 'react'
import { Countdown } from './Countdown'

export default { tags: ['experimental'], title: 'Components/Countdown', component: Countdown }

export function Release() {
  const [remaining, setRemaining] = React.useState(120)
  const [held, setHeld] = React.useState(true)
  const finished = remaining === 0
  React.useEffect(() => {
    if (held || finished) return
    const timer = setInterval(() => setRemaining(seconds => Math.max(0, seconds - 1)), 1000)
    return () => clearInterval(timer)
  }, [held, finished])
  return (
    <Countdown remaining={remaining} held={held} onToggle={() => setHeld(!held)}>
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
    </Countdown>
  )
}
