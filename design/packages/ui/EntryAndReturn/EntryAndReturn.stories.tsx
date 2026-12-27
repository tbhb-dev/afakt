import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBDraftComment as draftComment } from '@afakt/fixtures'
import React, { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Count, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { RangeIndicator } from '../RangeIndicator/RangeIndicator'
import { Sparkline } from '../Sparkline/Sparkline'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { AlarmCounts } from '../AlarmCounts/AlarmCounts'
import { AppShell } from '../AppShell/AppShell'
import { Time } from '../Time/Time'
import { SbC10PatternsRecords as records, SbC10PatternsObserved as observed, SbC10PatternsAt as at, SbC10PatternsHomes as homes } from '@afakt/fixtures'
import '../Disabled/Disabled.css'
import { createPortal } from 'react-dom'
import { TermHelp } from '../TermHelp/TermHelp'
import './EntryAndReturn.css'
export default {
  tags: ['draft'],
  title: 'Patterns/Entry and return',
  parameters: { layout: 'fullscreen' },
}
function EntryExample({
  initialDraft = '',
  initialPeriod = 'December',
  initialLayer = 3,
  initialMode = 'Active',
  initialView = 'Overview',
  initialPanel = '',
}) {
  const [layer, go] = useState(initialLayer),
    [mode, set] = useState(initialMode),
    [view, choose] = useState(initialView),
    [panel, open] = useState(initialPanel),
    [draft, type] = useState(initialDraft),
    [filter, change] = useState('All'),
    [query, find] = useState('route'),
    [period, periodChange] = useState(initialPeriod),
    [strip, mount] = useState<Element | null>(null)
  const [name, title, description, id] = homes[layer],
    factory = layer === 3,
    active = mode === 'Active',
    missing = ['Loading', 'Unknown'].includes(mode),
    counts = missing ? undefined : { now: Number(active), today: 0 }
  const root = React.useRef<HTMLDivElement>(null)
  React.useLayoutEffect(
    () => mount(root.current?.querySelector('.strip') ?? null),
    [layer],
  )
  const record = records[id]
  const action = [
    'Component and roadmap',
    'Preview delegation',
    'Selected card',
    '',
    'Preview change',
    'Source observations',
    'Outline and citations',
  ][layer]
  return (
    <div ref={root} className="arrival">
      <a className="skip" href="#workspace">
        Skip to content
      </a>
      <AppShell
        defaultCollapsed
        showHeading={false}
        key={layer}
        defaultCurrent={['Catalog', 'Conversation', 'Issues', 'Pull requests', 'Hosts', 'Overview', 'Reading a document'][layer]}
        counts={counts}
      >
        {factory && strip &&
          createPortal(
            <div
              className="row"
              role="region"
              aria-label="Factory summary"
              aria-busy={mode === 'Loading'}
            >
              <Button
                onClick={() => {
                  go(3)
                  choose('Overview')
                }}
              >
                Factory
              </Button>
              <Button onClick={() => open('Alarms')}>Alarms</Button>
              <Button onClick={() => open('Queue')}>
                Oldest queue · {missing ? mode : '18 min'} / 20 min
              </Button>
              <Button onClick={() => open('Merges')}>
                Merges/h · {missing ? mode : 5} / 4–6
              </Button>
              <span>
                Production · {missing ? 'Last good ' : ''}
                <Time iso={missing ? at(-10) : observed} />
              </span>
              <TermHelp term="UTC" definition="Coordinated Universal Time" />
            </div>,
            strip,
          )}
        <div className="flow-demo">
          <span className="signal">{name} / Sky Route</span>
          <h1 aria-live="polite">
            <RecordText>{layer === 5 && period === 'November' ? title.replace('December', period) : title}</RecordText>
          </h1>
          {factory && (
            <>
              <div role="alert">
                {active && (
                  <div className="row">
                    <AlarmBadge level="now" state="open" /> <RecordText>Polar
                    flights lost tracking · 2 min left · Switch receiver</RecordText>
                  </div>
                )}
              </div>
              <div role="status">
                {missing
                  ? 'Production coverage · ' + mode
                  : !active && (
                      <>
                        <Count label="Running" n={3} /> · Next check{' '}
                        <Time iso={at(5)} />
                      </>
                    )}
              </div>
              <div className="row">
                {['Overview', 'Loop', 'Item', 'Proof'].map((x) => (
                  <Button
                    key={x}
                    aria-pressed={x === view}
                    onClick={() => choose(x)}
                  >
                    {x}
                  </Button>
                ))}
                <label>
                  Coverage{' '}
                  <span className="reticle">
                    <select value={mode} onChange={(e) => set(e.target.value)}>
                      {['Active', 'Quiet', 'Loading', 'Unknown'].map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </span>
                </label>
              </div>
              <div
                className={
                  'pairing ' + (view === 'Overview' ? 'overview' : 'inspection')
                }
              >
                <section className="cell">
                  <h2>
                    <RecordText>{view === 'Overview'
                      ? 'Flow · Production'
                      : view + ' · Polar replay'}</RecordText>
                  </h2>
                  {view === 'Overview' ? (
                    missing ? (
                      'Waiting for observations'
                    ) : (
                      <>
                        <RangeIndicator
                          name="Oldest queue"
                          value={18}
                          target={20} lastGood={exampleTimes.lastGood}
                        />
                        <Sparkline
                          label="Merge rate"
                          values={[3, 4, 4, 6, 5]}
                          unit="merges/h"
                          target={5} reported={exampleTimes.reported}
                        />
                        <Count label="Review slots available" n={2} />
                      </>
                    )
                  ) : view === 'Loop' ? (
                    <>
                      <label>
                        Stage{' '}
                        <span className="reticle">
                          <select
                            onChange={(e) => change(e.target.value)}
                            value={filter}
                          >
                            <option>All</option>
                            <option>Replay</option>
                            <option>Merge</option>
                          </select>
                        </span>
                      </label>
                      {filter !== 'Merge' && (
                        <p>
                          <RecordText>Replay · Waiting 18 min for receiver · Mina · Due{' '}</RecordText>
                          <Time iso={at(2)} />
                        </p>
                      )}
                      {filter !== 'Replay' && (
                        <p>Merge · One slot open · Replay must pass first</p>
                      )}
                      <Button onClick={() => choose('Item')}>
                        Inspect request
                      </Button>
                    </>
                  ) : (
                    <>
                      <p>
                        Restore tracking before <Time iso={at(2)} />. Gate ·
                        Signed replay
                      </p>
                      <Work record={records[1]} />
                    </>
                  )}
                </section>
                <section className="cell">
                  <h2>
                    <RecordText>{view === 'Proof' ? 'Attempt 4' : 'Decision · Mina Patel'}</RecordText>
                  </h2>
                  {view !== 'Proof' && (
                    <p>
                      <RecordText>{active
                        ? 'Switch to standby to restore tracking · Due'
                        : 'Repeat the trace · No deadline · safe to wait'}{' '}</RecordText>
                      {active && <Time iso={at(2)} />}
                    </p>
                  )}
                  <p><RecordText>Expected ≤ 2 s · Observed 3 s · Retry after failover</RecordText></p>
                  <Button
                    primary
                    onClick={() =>
                      open(view === 'Proof' ? 'Raw trace' : 'Inbox')
                    }
                  >
                    {view === 'Proof' ? 'Raw trace' : 'Review request'}
                  </Button>
                  <details>
                    <summary>History · Related work</summary>
                    <Time iso={observed} date /> · Receiver timed out
                    <Work record={records[0]} />
                  </details>
                </section>
              </div>
              <div className="row">
                <Button onClick={() => go(1)}>New intent</Button>
                <Button onClick={() => open('Sessions')}>Sessions</Button>
              </div>
            </>
          )}
          {!factory && (
            <section className="cell">
              <p>
                <RecordText>{layer === 5 && period === 'November'
                  ? 'November · 1.8 s observed · Target 2 s · Coverage 99%'
                  : description}</RecordText>
              </p>
              {layer === 5 && (
                <>
                  <label>
                    Period{' '}
                    <span className="reticle">
                      <select
                        value={period}
                        onChange={(e) => periodChange(e.target.value)}
                      >
                        <option>December</option>
                        <option>November</option>
                      </select>
                    </span>
                  </label>
                  <Sparkline
                    label="Recovery latency"
                    values={
                      period === 'December' ? [1, 2, 2, 3] : [2, 2, 1.9, 1.8]
                    }
                    unit="s"
                    target={2} reported={exampleTimes.reported}
                  />
                </>
              )}
              {layer === 2 && (
                <div className="row">
                  <Count label="Work" n={1} />
                  <Count label="Closure" n={0} />
                </div>
              )}
              <Work
                record={
                  layer === 5 && period === 'November'
                    ? {
                        ...record,
                        result: 'November · 1.8 s against 2 s',
                        state: 'Within target',
                        mark: 'Routine',
                      }
                    : record
                }
              />
              {layer === 1 && (
                <label>
                  Delegate to Mina · Draft
                  <span className="reticle">
                    <textarea
                      value={draft}
                      onChange={(e) => type(e.target.value)}
                    />
                  </span>
                </label>
              )}
              <Button onClick={() => open(action)}>{action}</Button>
            </section>
          )}
          <div className="row">
            <label>
              Home{' '}
              <span className="reticle">
                <select
                  value={layer}
                  onChange={(e) => go(Number(e.target.value))}
                >
                  {homes.map(([n], i) => (
                    <option key={n} value={i}>
                      {n}
                    </option>
                  ))}
                </select>
              </span>
            </label>
            {[
              'Inbox',
              'Search',
              'Commands',
              'Notifications',
              'Activity',
              'Access denied',
            ].map((x) => (
              <Button key={x} onClick={() => open(x)}>
                {x}
              </Button>
            ))}
          </div>
          {panel && (
            <Sheet title={panel} close={() => open('')}>
              {panel === 'Access denied' ? (
                'Access unavailable · Return to ' + name + ' home'
              ) : panel === 'Commands' ? (
                <>
                  <span className="reticle">
                    <input
                      aria-label="Command"
                      ref={(e) => {
                        if (e) requestAnimationFrame(() => e.focus())
                      }}
                    />
                  </span>
                  <Button
                    onClick={() => {
                      go(1)
                      open('')
                    }}
                  >
                    Open intent
                  </Button>
                </>
              ) : panel === 'Sessions' ? (
                <Button
                  onClick={() => {
                    go(1)
                    open('')
                  }}
                >
                  Polar replay · Resume draft
                </Button>
              ) : panel === 'Preview change' ? (
                <>
                  <p>
                    Move replay to standby · Staging only · Requires
                    administrator access
                  </p>
                  <Work record={records[6]} />
                  <Button disabled>Apply change</Button>
                </>
              ) : panel === 'Source observations' ? (
                <>
                  <p>{period} · North receiver sample</p>
                  <Work record={records[3]} />
                </>
              ) : panel === 'Outline and citations' ? (
                <>
                  <p>Storage / Recovery / Verification</p>
                  <Work record={records[3]} />
                  <Button onClick={() => open('')}>Return to Recovery</Button>
                </>
              ) : panel === 'Component and roadmap' ? (
                <>
                  <p><RecordText>Navigation · Pilot release due 28 December</RecordText></p>
                  <Work record={records[7]} />
                </>
              ) : panel === 'Preview delegation' ? (
                <>
                  <p>Mina Patel · {draft || 'Draft is empty'}</p>
                  <Work record={record} />
                  <Button
                    disabled={!draft.trim()}
                    onClick={() => {
                      type('')
                      open('')
                    }}
                  >
                    Send to Mina
                  </Button>
                </>
              ) : panel === 'Search' ? (
                <>
                  <label>
                    All layers
                    <span className="reticle">
                      <input
                        value={query}
                        onChange={(e) => find(e.target.value)}
                      />
                    </span>
                  </label>
                  {records
                    .filter((r) =>
                      r.title.toLowerCase().includes(query.toLowerCase()),
                    )
                    .map((r) => (
                      <Work key={r.id} record={r} />
                    ))}
                </>
              ) : panel === 'Inbox' ? (
                <>
                  <p>
                    Switch receiver? Mina · Due <Time iso={at(2)} />
                  </p>
                  <Work record={records[6]} />
                  <Button
                    onClick={() => {
                      set('Quiet')
                      open('')
                    }}
                  >
                    Switch to standby
                  </Button>
                </>
              ) : panel === 'Alarms' && !active ? (
                <AlarmCounts counts={counts} />
              ) : panel === 'Queue' ? (
                <RangeIndicator
                  name="Queue"
                  value={missing ? null : 18}
                  target={20} lastGood={exampleTimes.lastGood}
                />
              ) : panel === 'Merges' ? (
                <p><RecordText>{missing ? mode : '5 merges/h · Target 4–6'}</RecordText></p>
              ) : (
                <>
                  <p>
                    <RecordText>{name} · Revision 4 · Mina linked the replay ·{' '}</RecordText>
                    <Time iso={observed} date />
                  </p>
                  {layer === 1 && draft}
                  <Work
                    record={
                      records[
                        panel === 'Raw trace'
                          ? 3
                          : panel === 'Alarms'
                            ? 5
                            : id
                      ]
                    }
                  />
                </>
              )}
            </Sheet>
          )}
        </div>
      </AppShell>
    </div>
  )
}

export const EntryAndReturn = () => <EntryExample />
EntryAndReturn.play = async ({ canvasElement }: { canvasElement: HTMLElement }) => {
  const canvas = within(canvasElement)
  const strip = canvas.getByRole('region', { name: 'Alarm counts' }).querySelector('[role=status]')!
  for (const [mode, expected] of [
    ['Active', 'Now 1'], ['Unknown', 'Alarms unknown'], ['Quiet', 'Nobody has to act'], ['Loading', 'Alarms unknown'], ['Active', 'Now 1'],
  ]) {
    await userEvent.selectOptions(canvas.getByLabelText('Coverage'), mode)
    expect(strip.textContent).toContain(expected)
    if (expected === 'Alarms unknown') expect(strip.textContent).not.toMatch(/\d|Nobody/)
    await userEvent.click(canvas.getByRole('button', { name: 'Alarms' }))
    const dialog = within(document.body).getByRole('dialog', { name: 'Alarms' })
    expect(dialog.textContent).toContain(mode === 'Active' ? 'Route updates stopped' : expected)
    await userEvent.click(within(dialog).getAllByText('Back')[0])
  }
}
export const Products = () => <EntryExample initialLayer={0} />
export const Intent = () => <EntryExample initialLayer={1} />
export const Planning = () => <EntryExample initialLayer={2} />
export const Platform = () => <EntryExample initialLayer={4} />
export const Insights = () => <EntryExample initialLayer={5} />
export const Knowledge = () => <EntryExample initialLayer={6} />
export const Loading = () => <EntryExample initialMode="Loading" />
export const Unknown = () => <EntryExample initialMode="Unknown" />
export const Quiet = () => <EntryExample initialMode="Quiet" />
export const Loop = () => <EntryExample initialView="Loop" />
export const Item = () => <EntryExample initialView="Item" />
export const Proof = () => <EntryExample initialView="Proof" />
export const Inbox = () => <EntryExample initialPanel="Inbox" />
export const Search = () => <EntryExample initialPanel="Search" />
export const Commands = () => <EntryExample initialPanel="Commands" />
export const Notifications = () => <EntryExample initialPanel="Notifications" />
export const Activity = () => <EntryExample initialPanel="Activity" />
export const AccessDenied = () => <EntryExample initialPanel="Access denied" />
export const Alarms = () => <EntryExample initialPanel="Alarms" />
export const Queue = () => <EntryExample initialPanel="Queue" />
export const Merges = () => <EntryExample initialPanel="Merges" />

export const Sessions = () => <EntryExample initialPanel="Sessions" />
export const RequestedRecord = () => (
  <EntryExample initialLayer={2} initialPanel="Selected card" />
)
export const ReturnToDraft = () => (
  <EntryExample initialLayer={1} initialDraft={draftComment} />
)
export const PreviousPeriod = () => (
  <EntryExample initialLayer={5} initialPeriod="November" />
)
export const DeploymentProof = () => (
  <EntryExample initialView="Proof" initialPanel="Raw trace" />
)
