import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { Promotion } from '../../shared/promotion'
import type { SbC44PromotionPathInDeployScreensPromotionState as PromotionState } from '@afakt/fixtures'
import { RecordText } from '@afakt/ui'
import React, { useState } from 'react'
import { ScreenShell, useLocked, useWorkspace } from '@afakt/fixtures'
import { EnvironmentCitation } from '@afakt/views'
import { StatusChip } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { RangeIndicator } from '@afakt/ui'
import { Time } from '@afakt/ui'
import { SbC12PlatformScreensDisplays as displays, SbC12PlatformScreensEnvironment as environment, SbC12PlatformScreensSampled as sampled, SbC12PlatformScreensTitles as titles, SbC12PlatformScreensDestinations as destinations, type SbC12PlatformScreensPage as Page } from '@afakt/fixtures'
import './platform.css'

type Scenario = PromotionState | 'Busy'

function Count({ value }: { value: number }) {
  return <b className="pl-count" data-zero={value === 0}>{value}</b>
}

function Workspace({ page, scenario, open }: { page: Page; scenario: Scenario; open: (next: Page) => void }) {
  const locked = useLocked()
  const [query, search] = useState('')
  const [index, select] = useState(0)
  const detail = React.useRef<HTMLElement>(null)
  const [preview, review] = useState(false)
  const display = displays(scenario === 'Busy')[page]
  const rows = scenario === 'Empty' ? [] : display.rows
  const visible = rows.filter(row =>
    [row.name, row.owner, row.reading].join(' ').toLowerCase().includes(query.trim().toLowerCase()))
  const item = visible[index]
  const overview = page === 'overview'
  function reset() {
    select(0)
    review(false)
  }
  return <div className="pl-screen">
    <div className="pl-line">
      <span className="tbhbdev-text-label-medium">Platform / Sky Route</span>
      <span className="muted">Sampled <Time iso={sampled} /></span>
    </div>
    <h1 className="tbhbdev-text-heading-medium">{titles[page]}</h1>
    <div className="pl-line">
      <EnvironmentCitation record={environment} />
      {!overview && <Button onClick={() => open('overview')}>All services</Button>}
    </div>
    <div className="pl-grid">
      <section>
        <div className="pl-line">
          <h2 className="tbhbdev-text-label-medium">{display.group}</h2>
          <span role="status" className="muted">Matches <Count value={visible.length} /></span>
        </div>
        {rows.length > 0 && <input type="search" aria-label={'Search ' + display.group}
          placeholder="Search by name, owner or value" value={query}
          onChange={event => { search(event.target.value); reset() }} />}
        {!item && <p>{rows.length ? 'No matches. Clear the search to show all results.' : display.empty}</p>}
        {visible.map((row, i) => <span key={row.name} className="reticle pl-choice">
          <button className="pl-row"
            aria-pressed={index === i} onClick={() => { select(i); review(false); detail.current?.focus() }}>
            <span className="pl-line">
              <strong>{index === i && '✓ Selected · '}<RecordText>{row.name}</RecordText></strong>
              <StatusChip state={row.attention ? 'Watch' : 'Routine'}>{row.state}</StatusChip>
            </span>
            <span className="pl-line">
              <span className="muted">{row.owner}</span>
              <span className={overview ? '' : 'mono'}>{row.reading}</span>
              {row.resources !== undefined && <span className="muted">Resources <Count value={row.resources} /></span>}
            </span>
          </button>
        </span>)}
      </section>
      {item && <section ref={detail} tabIndex={-1} aria-label="Selected resource">
        <div className="pl-line">
          <h2 className="tbhbdev-text-heading-small"><RecordText>{item.name}</RecordText></h2>
          <StatusChip state={item.attention ? 'Watch' : 'Routine'}>{item.state}</StatusChip>
        </div>
        {item.wait !== undefined && <RangeIndicator name="Oldest wait" value={item.wait} target={[0, 15]} lastGood={exampleTimes.lastGood} />}
        <dl>
          {Object.entries(item.facts).map(([label, value]) =>
            <div key={label}>
              <dt><RecordText>{label}</RecordText></dt>
              <dd>{typeof value === 'number' ? <Count value={value} /> :
                /^\d{4}-\d\d-\d\dT/.test(value) ? <Time iso={value} date /> : value}</dd>
            </div>)}
        </dl>
        {overview ? <Button primary onClick={() => open(destinations[rows.indexOf(item)])}>
          Open {titles[destinations[rows.indexOf(item)]]}
        </Button> : locked ? null : <>
          <h3 className="tbhbdev-text-label-medium">{display.action}</h3>
          {preview && <div role="status">
            <p>{display.effect}</p>
            <p>{page === 'deployments' ? item.attention ? 'Blocked by the rollout gate.' : 'No pending promotion for this target.' :
              'Read-only access. Ask the ' + item.owner + ' team to apply this change.'}</p>
          </div>}
          <div className="pl-line">
            <Button primary={!preview} onClick={() => review(!preview)}>{preview ? 'Close preview' : 'Dry run'}</Button>
            {preview && <Button disabled>Apply</Button>}
          </div>
        </>}
      </section>}
    </div>
  </div>
}

function Platform({ initial, scenario }: { initial: Page; scenario: Scenario }) {
  const { page, open, navigate } = useWorkspace(initial, titles)
  return <div onClick={navigate}>
    <ScreenShell key={page} defaultCurrent={titles[page]} showHeading={false} counts={{ 'Active alarms': 0 }}>
      {page === 'deployments' && scenario !== 'Busy'
        ? <Promotion state={scenario} />
        : <Workspace page={page} scenario={scenario} open={open} />}
    </ScreenShell>
  </div>
}

export function screen(initial: Page, scenario: Scenario) {
  return { render: () => <Platform initial={initial} scenario={scenario} /> }
}
