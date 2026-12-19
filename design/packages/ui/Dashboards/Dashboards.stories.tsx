import React from 'react'
import { QueueTrend } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Patterns/Dashboards' }
export const Default = () => <QueueTrend mode="dashboard" />

import { Surface } from '@afakt/fixtures'
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink, neutral } from '../Charts/Charts'
import { History, at } from '@afakt/fixtures'
import { SbC33DatavizStatesComparisons as comparisons, SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
import { CountBadge } from '../CountBadge'
function Compare({ area }: { area: string }) {
  const [title, labels, a, b, record, detail] = comparisons[area]
  const names = labels.split(' / ')
  const id = React.useId()
  return (
    <Chart
      title={area + ' · ' + title}
      finding={
        <>
          {area === 'Factory' ? '8 min until the review limit. ' : ''}
          {detail} · Both readings at {at(60)}
        </>
      }
    >
      <div className="key">
        {names.map((n, i) => (
          <span key={n}>
            {n} <CountBadge value={i ? b : a} />
          </span>
        ))}
      </div>
      <Plot
        options={() => ({
          height: 150,
          marginLeft: 116,
          marginRight: 24,
          x: { zero: true, ticks: 3, label: null },
          y: { domain: names, label: null },
          marks: [
            P.barX([a, b], {
              x: (d) => d,
              y: (_, i) => names[i],
              fill: (_, i) => (i ? ink : neutral),
            }),
          ],
        })}
      />
      <a href={'#' + id}>Open {record}</a>
      <details id={id} open>
        <summary>{record}</summary>
        {detail} · {at(60)}
      </details>
    </Chart>
  )
}
export const ProductsComparison = () => (
  <Surface page="Products overview">
    <Compare area="Products" />
  </Surface>
)
export const IntentComparison = () => (
  <Surface page="Agent questions">
    <Compare area="Intent" />
  </Surface>
)
export const PlanningComparison = () => (
  <Surface page="Plan board">
    <Compare area="Planning" />
  </Surface>
)
export const FactoryComparison = () => (
  <Surface>
    <Compare area="Factory" />
  </Surface>
)
export const PlatformComparison = () => (
  <Surface page="Health and capacity">
    <Compare area="Platform" />
  </Surface>
)
export const InsightsComparison = () => (
  <Surface page="Overview">
    <Compare area="Insights" />
  </Surface>
)
export const KnowledgeComparison = () => (
  <Surface page="Knowledge overview">
    <Compare area="Knowledge" />
  </Surface>
)
export const AlignedWindows = () => (
  <Surface>
    <div className="pair">
      <History
        title="Final merges"
        unit="merges per hour"
        interval={60}
        source="Merge log"
        data={s.merges}
      />
      <History
        title="Build spend"
        unit="USD per hour"
        interval={60}
        source="Runner billing"
        data={s.cost}
      />
    </div>
  </Surface>
)
export const Coverage = () => (
  <Surface>
    <Chart
      title="Release coverage"
      finding={
        <>Last hour to {at(60)} · One replay excluded. Failed checks remain in the denominator.</>
      }
    >
      <Values
        caption="Release ledger"
        headers={['Stage', 'Passed', 'Eligible', 'Share', 'Evidence']}
        rows={[
          ['Final merge', 12, 14, '86%', 'Two failed'],
          ['Deployment', 10, 12, '83%', 'Two failed'],
          ['Acceptance', 0, 0, 'Unknown', 'Six pending · Four missing links'],
        ]}
      />
    </Chart>
  </Surface>
)

import { SbC33DatavizStatesReviewAreas as reviewAreas } from '@afakt/fixtures'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'

function Overview() {
  const [pool, select] = React.useState(0)
  const [record, open] = React.useState(false)
  const [extended, extend] = React.useState(false)
  const item = reviewAreas[pool]
  const id = React.useId()
  return (
    <Chart
      title="Release review"
      finding={
        <>
          Factory · Oldest wait 52 of 60 min · Active alarms <CountBadge value={2} />
        </>
      }
    >
      <div className="key">
        {reviewAreas.map(({ name }, i) => (
          <button
            key={name}
            aria-pressed={pool === i}
            onClick={() => {
              select(i)
              open(false)
            }}
          >
            {name}
          </button>
        ))}
      </div>
      <AlarmBadge
        priority={pool === 0 ? 1 : 2}
        cause={item.title + ' · ' + (item.deadline - 60) + ' min left'}
        count="1 release"
      />
      <div className="pair">
        <div>
          <button onClick={() => extend(!extended)}>
            {extended ? 'Last 30 min' : 'Last hour'}
          </button>
          <History
            title={item.name + ' review age'}
            data={extended ? item.samples : item.samples.slice(-4)}
            limit={60}
          />
          <a href={'#' + id}>
            Other active alarms <CountBadge value={1} />
          </a>
        </div>
        <div>
          {record ? (
            <>
              <button onClick={() => open(false)}>Back to queue</button>
              <h3>{item.title}</h3>
              <p>
                {item.owner} · Due {at(item.deadline)}
              </p>
              <p>{item.advice}</p>
              <Values
                caption="Review log"
                headers={['Time', 'Age']}
                rows={item.samples.map((v, i) => [at(i * 10), v + ' min'])}
              />
            </>
          ) : (
            <>
              <h3>{item.name} queue</h3>
              <button onClick={() => open(true)}>Release feed · {item.age} min · Inspect</button>
            </>
          )}
        </div>
      </div>
      <div id={id}>
        <button
          onClick={() => {
            select(1 - pool)
            open(true)
          }}
        >
          {reviewAreas[1 - pool].title} · Open affected queue
        </button>
      </div>
    </Chart>
  )
}
export const ScopedOverview = () => (
  <Surface>
    <Overview />
  </Surface>
)
