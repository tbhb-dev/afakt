import React from 'react'
import { Pair } from './pair'
import { AppShell } from '@afakt/ui'
import { Time, useTimeZone } from '@afakt/ui'
import { SbC30ContentExamplesCoverageEnd as coverageEnd, SbC30ContentExamplesRepeatedHour as repeatedHour } from '@afakt/fixtures'

function DatedTime({ iso }: { iso: string }) {
  const { zone } = useTimeZone()
  const offset = new Intl.DateTimeFormat('en', { timeZoneName: 'longOffset' })
    .formatToParts(new Date(iso)).find(part => part.type === 'timeZoneName')
  return <span><Time date iso={iso} />{zone === 'local' && offset && ' · ' + offset.value.replace('GMT', 'UTC')}</span>
}

export const LocalAndUTC = () => (
  <AppShell defaultCollapsed showHeading={false}>
    <Pair rule="Switch between Local and UTC to inspect the repeated hour in New York"
      good={repeatedHour.map(iso => <div key={iso}><DatedTime iso={iso} />
        <details><summary>Exact UTC</summary><code>{iso}</code></details></div>)}
      bad={repeatedHour.map(iso => <Time key={iso} iso={iso} />)} />
  </AppShell>
)

function Count({ value, label }: { value: number, label: string }) {
  return <div><span className="muted">{label}</span>{' '}
    <span className="figure" data-zero={value === 0}>{value.toLocaleString()}</span></div>
}

export const Counts = () => (
  <Pair rule="Match the noun to the count"
    good={<><Count value={1} label="approval request" /><Count value={0} label="approval requests" /><Count value={12000} label="builds" /></>}
    bad={<><Count value={1} label="approval requests" /><Count value={0} label="approval request" /></>} />
)

export const DurationsAndRanges = () => (
  <Pair rule="Give durations a unit and rates a time range"
    good={<><span>Timeout 5 s</span><span><span className="figure">9</span> of <span className="figure">10</span> <span className="muted">builds passed</span> in the past hour ending <DatedTime iso={coverageEnd} /> · 90%</span></>}
    bad={<><span>Timeout 5</span><span>90%</span></>} />
)

export default {
  tags: ['draft'],
  title: 'Content/Numbers, dates, and times',
  parameters: { layout: 'fullscreen' },
}
