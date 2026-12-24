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

export function AlarmState({ active, acknowledged, quiet = false }: {
  active: boolean
  acknowledged: boolean
  quiet?: boolean
}) {
  return (
    <span>
      {active ? 'Active' : 'Returned to normal'} ·{' '}
      {!acknowledged && !quiet && <span aria-hidden className="alarm-cue">! </span>}
      {acknowledged ? 'Acknowledged' : 'Unacknowledged'}
    </span>
  )
}

export function AlarmBadge({
  priority,
  cause,
  count,
  active = true,
  acknowledged = false,
  handling,
  mode,
  ruleDetails,
  shelved,
}: {
  /** The priority, from 1 for high to 3 for low. */
  priority: 1 | 2 | 3
  /** What the alarm is about. */
  cause: string
  /** How many things the alarm covers, as a number and then a noun, such as `3 runners`. */
  count: string
  /** Whether the condition still holds. Otherwise the badge says that it returned to normal. */
  active?: boolean
  /** Whether somebody has acknowledged the alarm. */
  acknowledged?: boolean
  /** Why the alarm is withheld. It makes the badge quiet and adds the rule details. */
  handling?: 'Shelved' | 'Suppressed by design' | 'Out of service' | 'Disabled'
  /** More about the handling, such as when it ends. It makes the badge quiet too. */
  mode?: React.ReactNode
  /** The rule that withholds the alarm, for the part that a reader can open. */
  ruleDetails?: React.ReactNode
  /** Treats the alarm as shelved without `handling`, so that its button says Unshelve. */
  shelved?: boolean
}) {
  const [restored, set] = React.useState(false)
  const quantity = count.match(/^(\d+) (.+)$/)
  const quiet = Boolean(handling || mode) && !restored
  const paused = handling === 'Shelved' || Boolean(shelved)
  return (
    <div data-priority={priority} className={quiet || !active ? 'alarm quiet' : 'alarm'}>
      <AlarmPriority priority={priority} />{' '}
      · {quantity ? (
        <>
          <span className="muted">{quantity[2]}</span>{' '}
          <span className="figure" data-zero={quantity[1] === '0'}>{quantity[1]}</span>
        </>
      ) : <RecordText>{count}</RecordText>} · <RecordText>{cause}</RecordText>
      {' · '}<AlarmState active={active} acknowledged={acknowledged || (restored && paused)} quiet={quiet} />
      {quiet && (
        <>
          {' '}
          · {handling} {mode}
          <details>
            <summary>Rule details</summary>{ruleDetails}{' '}
            <span className="reticle"><button onClick={() => set(true)}>{paused ? 'Unshelve' : 'Restore notifications'}</button></span>
          </details>
        </>
      )}
    </div>
  )
}
