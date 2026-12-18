import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import '../Designed/Designed.css'

export function AlarmPriority({ priority }: { priority: 1 | 2 | 3 }) {
  return (
    <strong>
      <span aria-hidden>{['▲', '◆', '●'][priority - 1]}</span> <RecordText>{'P' + priority}</RecordText>{' '}
      {['High', 'Medium', 'Low'][priority - 1]}
    </strong>
  )
}

export function AlarmBadge({
  priority,
  cause,
  count,
  mode,
}: {
  priority: 1 | 2 | 3
  cause: string
  count: string
  mode?: React.ReactNode
}) {
  const [restored, set] = React.useState(false)
  const quantity = count.match(/^(\d+) (.+)$/)
  const quiet = mode && !restored
  return (
    <div data-priority={priority} className={quiet ? 'alarm quiet' : 'alarm'}>
      <AlarmPriority priority={priority} />{' '}
      · {quantity ? (
        <>
          <span className="muted">{quantity[2]}</span>{' '}
          <span className="figure" data-zero={quantity[1] === '0'}>{quantity[1]}</span>
        </>
      ) : <RecordText>{count}</RecordText>} · <RecordText>{cause}</RecordText>
      {quiet && (
        <>
          {' '}
          · {mode}
          <details>
            <summary>Rule details</summary>Ada Chen · Scheduled host maintenance{' '}
            <span className="reticle"><button onClick={() => set(true)}>Restore notifications</button></span>
          </details>
        </>
      )}
    </div>
  )
}
