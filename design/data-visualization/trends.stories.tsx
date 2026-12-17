import React from 'react'
import { QueueTrend } from './charts'
export default { title: 'Data visualization/Trends' }
export const Default = () => <QueueTrend mode="trend" />

import { Surface } from './evidence'
import { History } from './evidence'
import { series as s } from '../_lib/fixtures/sb-c33-dataviz-states'
export const EqualWindows = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.queue} other={s.prior} />
  </Surface>
)
export const MatchedPartialHour = () => (
  <Surface>
    <History
      title="Oldest review wait"
      limit={60}
      data={s.partial}
      other={s.matched}
      comparison="Previous 30 min"
    />
  </Surface>
)
export const UnequalCoverage = () => (
  <Surface>
    <History
      title="Oldest review wait"
      limit={60}
      data={s.gap}
      other={s.prior}
      note="Direction withheld · Two readings missing."
    />
  </Surface>
)
export const PeakBuckets = () => (
  <Surface>
    <History
      title="Oldest review wait"
      limit={60}
      data={s.queue}
      note="Half-hour peaks · 29 and 67 min. The second peak crossed the limit."
    />
  </Surface>
)
export const EstimateAndObservations = () => (
  <Surface>
    <History
      title="Oldest review wait"
      limit={60}
      data={s.queue}
      other={s.forecast}
      comparison="Estimate · Capacity model"
      open
    />
  </Surface>
)
export const ExtremeDelay = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.spike} />
  </Surface>
)
export const SinglePoint = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.first} />
  </Surface>
)
export const EmptyWindow = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.empty} />
  </Surface>
)
export const Narrow = () => (
  <Surface>
    <div className="narrow">
      <History title="Oldest review wait" limit={60} data={s.queue} />
    </div>
  </Surface>
)
export const Dark = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.queue} />
  </Surface>
)
export const Light = () => (
  <Surface>
    <div className="paper">
      <History title="Oldest review wait" limit={60} data={s.queue} />
    </div>
  </Surface>
)
export const ScreenReaderTable = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.gap} open />
  </Surface>
)
