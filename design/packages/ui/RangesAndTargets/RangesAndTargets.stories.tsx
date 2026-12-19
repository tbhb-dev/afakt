import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { SbC01VizLibsAges as ages } from '@afakt/fixtures'
import * as P from '@observablehq/plot'
import React from 'react'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { Chart, Plot, ink, referenceInk } from '../Charts/Charts'

export default { tags: ['draft'], title: 'Data visualization/Ranges and targets' }
export const Default = () => (
  <Chart
    title="Queue age · Factory"
    finding={<>! Watch · Review exceeds the 45 min limit by 7 min. All queues reported at <Time iso={sample.reported} />.</>}
  >
    <Plot options={() => ({
      height: 200, marginLeft: 74, marginRight: 52,
      y: { domain: ages.map(d => d[0]), label: null },
      x: { label: null, ticks: 4, domain: [0, 60] },
      marks: [
        P.barX(ages, { y: d => d[0], x: d => d[1], fill: ink, insetTop: 5, insetBottom: 5 }),
        P.text(ages, { y: d => d[0], x: d => d[1], text: d => d[1], dx: 12 }),
        P.ruleX([45], { stroke: referenceInk, strokeDasharray: 'var(--afakt-chart-reference-setpoint-dash)', strokeWidth: 3 }),
      ],
    })} />
  </Chart>
)

import { Surface } from '@afakt/fixtures'
import { History, at } from '@afakt/fixtures'
import { neutral, Values } from '../Charts/Charts'
import { RangeIndicator } from '../RangeIndicator/RangeIndicator'
import { SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
export const NormalAndHistorical = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Review · ! Watch · 7 min above normal" value={52} target={[15, 45]} lastGood={exampleTimes.lastGood} />
      <p>Observed last week · 8–57 min. Current reading at {at(60)}.</p>
    </div>
  </Surface>
)
export const InclusiveLimit = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Build · ! Watch · At limit" value={45} target={45} lastGood={exampleTimes.lastGood} />
    </div>
  </Surface>
)
export const UnsetAndMissing = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Author" value={22} lastGood={exampleTimes.lastGood} />
      <RangeIndicator name="Review" value={null} target={45} lastGood={exampleTimes.lastGood} />
    </div>
  </Surface>
)
export const ChangedPolicy = () => (
  <Surface>
    <History
      title="Review wait"
      data={s.queue}
      other={s.policy}
      form="policy"
      comparison="Limit"
      note={<>Limit raised from 45 to 60 min at {at(30)}. ! Watch at 67 min.</>}
      open
    />
  </Surface>
)
export const FleetShares = () => (
  <Surface>
    <Chart title="Queue age · Share of limit" finding={<>Both queues reached 50% at {at(60)}.</>}>
      <Plot
        options={() => ({
          height: 150,
          marginLeft: 80,
          marginRight: 34,
          x: { domain: [0, 100], ticks: 3, label: null },
          y: { label: null },
          marks: [
            P.barX(['Build', 'Review'], { y: (d) => d, x: 50, fill: ink }),
            P.ruleX([100], { stroke: neutral }),
          ],
        })}
      />
      <Values
        caption="Latest readings"
        headers={['Queue', 'Age', 'Limit', 'Share']}
        rows={[
          ['Build', '30 min', '60 min', '50%'],
          ['Review', '45 min', '90 min', '50%'],
        ]}
      />
    </Chart>
  </Surface>
)
export const ZeroTarget = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Idle time · 8 min above zero" value={8} target={0} lastGood={exampleTimes.lastGood} />
    </div>
  </Surface>
)
export const AboveScale = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Review · ! Watch · 1,180 min over limit" value={1240} target={60} lastGood={exampleTimes.lastGood} />
    </div>
  </Surface>
)
