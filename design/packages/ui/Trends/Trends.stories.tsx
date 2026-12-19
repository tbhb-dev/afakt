import React from 'react'
import { QueueTrend } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Data visualization/Trends' }
export const Default = () => <QueueTrend mode="trend" />

import { Surface } from '@afakt/fixtures'
import { History } from '@afakt/fixtures'
import { SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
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
    <div className="mode-panel" data-mode="dark">
      <History title="Oldest review wait" limit={60} data={s.queue} />
    </div>
  </Surface>
)
export const Light = () => (
  <Surface>
    <div className="mode-panel" data-mode="light">
      <History title="Oldest review wait" limit={60} data={s.queue} />
    </div>
  </Surface>
)
export const ScreenReaderTable = () => (
  <Surface>
    <History title="Oldest review wait" limit={60} data={s.gap} open />
  </Surface>
)
