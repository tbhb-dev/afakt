import React from 'react'
import { WithheldAlarms } from './WithheldAlarms'

export default { tags: ['experimental'], title: 'Components/Withheld alarms', component: WithheldAlarms }

export function ByHandling() {
  const [start] = React.useState(Date.now)
  const since = new Date(start).toISOString()
  const [expired, setExpired] = React.useState('')
  return (
    <>
      <WithheldAlarms onExpire={setExpired} alarms={[
        { tag: 'RX-7', priority: 2, handling: 'Shelved', actor: 'Mira', reason: 'Testing standby', since, until: new Date(start + 900000).toISOString() },
        { tag: 'Q-4', priority: 3, handling: 'Suppressed by design', actor: 'Drain rule', reason: 'Queue draining', since },
        { tag: 'RP-1', priority: 1, handling: 'Out of service', actor: 'Sam', reason: 'Replacing probe', since },
      ]} />
      {expired && <p role="status">Shelf expired for {expired}</p>}
    </>
  )
}
