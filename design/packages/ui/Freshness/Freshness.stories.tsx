import React from 'react'
import { QueueTrend } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Patterns/Data quality and freshness' }
export const Default = () => <QueueTrend mode="freshness" />

import { Surface } from '@afakt/fixtures'
import { History, at } from '@afakt/fixtures'
import { CountBadge } from '../CountBadge'
import { SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
function Recovery() {
  const [back, set] = React.useState(false)
  return (
    <>
      <button disabled={back} onClick={() => set(true)}>
        Read source again
      </button>
      <p role="status">
        {back
          ? 'Reporting resumed · Two gaps remain'
          : 'Review queue unknown · Refresh the monitor before dispatch'}
      </p>
      <History title="Review age" data={back ? s.gap : s.empty} open />
    </>
  )
}
export const MeasuredZero = () => (
  <Surface>
    <History title="Merge wait" data={s.zero} note="Current · No wait." />
  </Surface>
)
export const PartialCoverage = () => (
  <Surface>
    <History title="Review wait" data={s.gap} open />
  </Surface>
)
export const StaleDecision = () => (
  <Surface>
    <div className="unknown">
      Unknown now · 15 min freshness limit exceeded. Refresh the runner feed before dispatch.
    </div>
    <History title="Historical wait" data={s.stale} />
    <button disabled>Dispatch build</button>
  </Surface>
)
export const NoObservation = () => (
  <Surface>
    <div className="unknown">
      <History title="Linux runners" data={s.empty} note="Unknown · Target unset." />
    </div>
  </Surface>
)
function Paused() {
  const [age, set] = React.useState(20)
  React.useEffect(() => {
    const timer = setInterval(() => set((v) => v + 1), 60000)
    return () => clearInterval(timer)
  }, [])
  return (
    <>
      <p className="unknown">Unknown · Last source {age} min old · 15 min freshness limit</p>
      <History title="Paused · Queue age" data={s.stale} note={<>Snapshot {at(50)}.</>} />
    </>
  )
}
export const PausedSnapshot = () => (
  <Surface>
    <Paused />
  </Surface>
)
export const VerifiedRecovery = () => (
  <Surface>
    <Recovery />
  </Surface>
)
export const NoEligibleResults = () => (
  <Surface>
    <div className="unknown">
      Merge success · Passed <CountBadge value={0} /> · Eligible <CountBadge value={0} /> · Unknown
      share at {at(60)}
    </div>
  </Surface>
)
