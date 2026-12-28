import { sample as exampleTimes } from './times'
import { RecordText } from '@afakt/ui'
import React from 'react'
import { useState, useRef, useEffect } from 'react'
import { Work, Sheet } from './InteractionPatterns'
import { Button } from '@afakt/ui'
import { AlarmBadge, AlarmCounts, type AlarmLevel } from '@afakt/ui'
import { Time } from '@afakt/ui'
import { sample } from './times'
import { run } from './sb-c09-patterns'
import { areas } from './sb-c09-patterns'
import { SiblingTabs } from '@afakt/ui'
import { DemoShell } from './DemoShell'
import { RangeIndicator } from '@afakt/ui'

import { createPortal } from 'react-dom'
import { Tooltip } from '@afakt/ui'
import './InteractionPatterns.css'
import './NavigationAndAudiences.css'

const preference = 'sky-route.ada.navigation'
type Alarm = 'open' | 'acknowledged'
type WorkspaceStart = {
  home: string
  detail?: boolean
  areaClosed?: boolean
  initialAlarm?: Alarm
  initialDetail?: boolean
  initialQuery?: string
  initialRole?: string
  areasClosed?: boolean
  initialPanel?: string
  collapsed?: boolean
  unavailable?: boolean
  focusSkip?: boolean
}
export function Workspace({
  initialAlarm,
  unavailable = false,
  collapsed,
  focusSkip,
  ...start
}: WorkspaceStart) {
  const [alarm, signal] = useState(initialAlarm)
  // The strip, the navigation, and the alarm panel all lose the alarms with the coverage.
  const [lost, fail] = useState(unavailable)
  const counts = lost ? undefined : { now: Number(!!alarm), today: 0 }
  return (
    <div
      ref={focusSkip ? (node) => node?.querySelector<HTMLElement>('.shell-skip')?.focus() : undefined}
      className="audience-frame"
      onClick={(e) => {
        if ((e.target as Element).closest('.width'))
          localStorage.setItem(
            preference,
            String(
              e.currentTarget
                .querySelector('.demo-nav')
                ?.getAttribute('data-compact') !== 'true',
            ),
          )
      }}
    >
      <DemoShell
        defaultCollapsed={
          collapsed ?? localStorage.getItem(preference) === 'true'
        }
        showHeading={false}
        counts={counts}
      >
        <Destination {...start} {...{ alarm, signal, lost, fail, counts }} />
      </DemoShell>
    </div>
  )
}
function Destination({
  home,
  initialDetail = false,
  initialQuery = '',
  initialRole = 'Operator',
  areasClosed = false,
  initialPanel = '',
  detail = false,
  areaClosed = false,
  alarm,
  signal,
  lost,
  fail,
  counts,
}: WorkspaceStart & {
  alarm?: Alarm
  signal: (alarm?: Alarm) => void
  lost: boolean
  fail: (lost: boolean) => void
  counts?: Record<AlarmLevel, number>
}) {
  const [route, go] = useState(home),
    [panel, show] = useState(initialPanel),
    [query, search] = useState(initialQuery),
    [role, choose] = useState(initialRole),
    [closed, toggle] = useState<string[]>(
      areaClosed ? [home.split(' / ')[0]] : [],
    ),
    [draft, write] = useState('Check the coastal replay before release.'),
    [full, expand] = useState(detail),
    [south, selectSouth] = useState(false),
    [board, selectCard] = useState('Coastal replay'),
    [access, selectRole] = useState('Reader'),
    [source, remember] = useState(''),
    [period, change] = useState('Week'),
    [signed, sign] = useState(true)
  const ref = useRef<HTMLDivElement>(null)
  const [shell, mount] = useState<Element | null>(null)
  useEffect(() => mount(ref.current!.closest('.shell')), [])
  const [menu, setMenu] = useState<Element | null>(null)
  useEffect(() => {
    if (!shell) return
    const sync = () => setMenu(shell.querySelector('nav'))
    sync()
    const observer = new MutationObserver(sync)
    // A narrow screen adds the navigation to the page only while its drawer is open.
    observer.observe(shell, { childList: true, subtree: true })
    return () => observer.disconnect()
  }, [shell])
  const [layer, name] = route.split(' / ')
  const factory = layer === 'Factory',
    active = !lost && !!alarm
  function visit(path: string) {
    // The portalled links aren't in the drawer's React tree, so close the drawer here.
    shell?.querySelector<HTMLButtonElement>('[aria-label="Close navigation"]')?.click()
    remember('')
    go(path)
    show('')
    expand(false)
    requestAnimationFrame(() => ref.current?.querySelector('h1')?.focus())
  }
  const permitted = Object.entries(areas).filter(
    ([area]) => role === 'Operator' || area !== 'Platform',
  )
  const links = permitted.flatMap(([area, items]) =>
    items.map((item) => area + ' / ' + item),
  )
  const record = (
    <Work
      record={{
        ...run,
        state: lost ? 'Unknown' : active ? 'Runner offline' : 'Replay passed',
        mark: lost ? 'Unknown' : active ? 'Watch' : 'Routine',
      }}
    />
  )
  const other = (
    <Work
      record={{
        ...run,
        id: 'flight-285',
        values: { Host: 'south' },
        title: 'Crosswind check',
      }}
    />
  )
  const alert = (
    <div className="stack">
      {active ? (
        <>
          <div className="row"><AlarmBadge level="now" state={alarm!} /> 1 runner · Runner offline</div>Restore
          north before the queue stalls.
          <Button
            disabled={alarm === 'acknowledged'}
            onClick={() => signal('acknowledged')}
          >
            {alarm === 'acknowledged'
              ? 'Acknowledged'
              : 'Acknowledge · Confirm seen'}
          </Button>
          <Button onClick={() => signal()}>Confirm recovery</Button>
        </>
      ) : (
        <AlarmCounts counts={counts} />
      )}
    </div>
  )
  const actions = [
    'Inbox',
    'Search',
    'Command palette',
    'Notifications',
    'Activity',
    'Account',
  ]
  return (
    <div ref={ref} className="flow-demo">
      {shell && signed && (
        <>
          {createPortal(
            <>
              <Button
                onClick={() =>
                  visit(layer + ' / ' + areas[layer as keyof typeof areas][0])
                }
              >
                {layer}
              </Button>
              {actions.map((a) => (
                <Button
                  key={a}
                  onClick={() => {
                    search('')
                    show(a)
                  }}
                >
                  {a}
                </Button>
              ))}
            </>,
            shell.querySelector('.demo-bar')!,
          )}
          {createPortal(
            <>
              {factory && (
                <Button onClick={() => show('Alarms')}>
                  Alarms ↗
                </Button>
              )}
              <span>
                {name} · {lost ? 'Unknown · Last good' : 'Observed'}{' '}
                <Time iso={lost ? sample.lastGood : sample.snapshot} />
              </span>
              {factory && !lost && (
                <>
                  <span><RecordText>Oldest wait · 18 / 20 min limit</RecordText></span>
                  <span><RecordText>Merges · 5 / 6 per hour</RecordText></span>
                </>
              )}
            </>,
            shell.querySelector('.strip')!,
          )}
          {menu &&
            createPortal(
              <div className="layer-menu">
                {permitted.map(([area, items], i) => {
                  const open = !closed.includes(area),
                    mark = area !== 'Factory' ? '' : lost ? <span role="img" aria-label="Alarms unknown">?</span> : active ? 'Now' : ''
                  return (
                    <React.Fragment key={area}>
                      {(area === 'Platform' || !i) && (
                        <div className="eyebrow">{i ? 'System' : 'Task'}</div>
                      )}
                      <span className="reticle">
                        <Tooltip text={area}>
                          <button
                            aria-expanded={open}
                            data-here={layer === area && !open}
                            onClick={() =>
                              toggle(
                                open
                                  ? [...closed, area]
                                  : closed.filter((a) => a !== area),
                              )
                            }
                          >
                            {['◇', '✧', '▤', '⚙', '△', '▥', '◎'][i]}
                            <span>{area}</span>
                            <RecordText>{mark}</RecordText>
                          </button>
                        </Tooltip>
                      </span>
                      {open &&
                        items.map((item, j) => {
                          const path = area + ' / ' + item
                          const code = area[0] + area[1] + (j + 1)
                          return (
                            <span className="reticle" key={path}>
                              <Tooltip text={item}>
                                <a
                                  href="#workspace"
                                  aria-label={`${code} ${item}`}
                                  aria-current={
                                    path === route ? 'page' : undefined
                                  }
                                  onClick={(e) => {
                                    e.preventDefault()
                                    visit(path)
                                  }}
                                >
                                  <b aria-hidden>
                                    <RecordText>{code}</RecordText>
                                  </b>{' '}
                                  <span>{item}</span>
                                </a>
                              </Tooltip>
                            </span>
                          )
                        })}
                    </React.Fragment>
                  )
                })}
              </div>,
              menu,
            )}
        </>
      )}
      {!signed ? (
        <Button onClick={() => sign(true)}>Sign in as Ada</Button>
      ) : (
        <>
          <div className="signal">Sky Route / {layer}</div>
          <h1 tabIndex={-1}>
            {name}
            {full ? (south ? ' / Crosswind check' : ' / Coastal replay') : ''}
          </h1>
          {full && (
            <>
              <Button onClick={() => visit(source || route)}>
                Back to {source.split(' / ')[1] || name}
              </Button>
              <div className="route-detail">
                <section className="cell">
                  <h2>Run previews</h2>
                  <Button
                    aria-pressed={!south}
                    onClick={() => selectSouth(false)}
                  >
                    flight-284 ·{' '}
                    {lost ? 'Unknown' : active ? 'Offline' : 'Passed'} · 18 / 20
                    min
                  </Button>
                  <Button
                    aria-pressed={south}
                    onClick={() => selectSouth(true)}
                  >
                    flight-285 · Review · 12 / 20 min
                  </Button>
                </section>
                <section className="cell">
                  <h2>Selected run</h2>
                  <RecordText>{south ? other : record}</RecordText>
                  <Button onClick={() => show('Evidence')}>
                    Inspect evidence
                  </Button>
                </section>
                <section className="cell">
                  <h2>History</h2>
                  <p>
                    <Time date iso={south ? sample.opened : sample.lastGood} /><RecordText>{' '}
                    ·{' '}
                    {south
                      ? 'Crosswind review requested'
                      : 'Coastal replay recorded'}{' '}
                    · Revision 7</RecordText>
                  </p>
                </section>
              </div>
            </>
          )}
          <div hidden={full}>
            <div className="stack">
              <div className="row">
                <label>
                  Audience{' '}
                  <span className="reticle">
                    <select
                      value={role}
                      onChange={(e) => {
                        choose(e.target.value)
                        if (layer === 'Platform') visit('Products / Catalog')
                      }}
                    >
                      {['Operator', 'Business', 'Visitor'].map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </span>
                </label>
                <Button onClick={() => fail(!lost)}>
                  {lost ? 'Retry coverage' : 'Lose coverage'}
                </Button>
                <Button
                  disabled={lost}
                  onClick={() => active ? show('Alarms') : signal('open')}
                >
                  {active ? 'Inspect alarm' : 'Receive alarm'}
                </Button>
              </div>
              {(name === 'Alarms' || (active && factory)) && alert}
              {role === 'Visitor' && (
                <p>
                  {
                    (
                      {
                        Factory:
                          'Follow work from build through verification. Proof compares expected and observed results.',
                        Products: 'Browse what teams ship.',
                        Intent: 'Describe the outcome you want.',
                        Planning: 'Organize upcoming work.',
                        Knowledge: 'Read shared guidance.',
                        Insights: 'Compare results with goals.',
                      } as Record<string, string>
                    )[layer]
                  }
                </p>
              )}
              {(role === 'Business' || layer === 'Insights') && (
                <label>
                  Reporting period{' '}
                  <span className="reticle">
                    <select
                      value={period}
                      onChange={(e) => change(e.target.value)}
                    >
                      <option>Week</option>
                      <option>Month</option>
                    </select>
                  </span>
                </label>
              )}
              <section className="cell">
                <h2>
                  <RecordText>{name} ·{' '}
                  {layer === 'Knowledge'
                    ? 'Coastal route guide · Revision 7'
                    : 'Coastal routes'}</RecordText>
                </h2>
                {lost ? (
                  <p>
                    Unknown · Last good <Time iso={sample.lastGood} />
                  </p>
                ) : factory ? (
                  <>
                    <p>
                      <RecordText>Build 8 / 8 · Verify 6 / 8 · Merge 5 / 6 per hour · Rising</RecordText>
                    </p>
                    <RangeIndicator name="Oldest wait" value={18} target={20} lastGood={exampleTimes.lastGood} />
                  </>
                ) : (
                  <p>
                    <RecordText>{layer === 'Knowledge'
                      ? 'Recovery · Restore the runner before retrying.'
                      : period === 'Week'
                        ? 'Weekly goal · 5 of 6 routes verified · Rising'
                        : 'Monthly goal · 18 of 24 routes verified · Steady'}</RecordText>
                  </p>
                )}
                {name === 'Boards' && (
                  <label>
                    Selected card{' '}
                    <span className="reticle">
                      <select
                        value={board}
                        onChange={(e) => selectCard(e.target.value)}
                      >
                        <option>Coastal replay</option>
                        <option>Crosswind check</option>
                      </select>
                    </span>
                  </label>
                )}
                {name === 'Access' && (
                  <label>
                    Flight controls · Role{' '}
                    <span className="reticle">
                      <select
                        value={access}
                        onChange={(e) => selectRole(e.target.value)}
                      >
                        <option>Reader</option>
                        <option>Reviewer</option>
                      </select>
                    </span>
                  </label>
                )}
                {name === 'Deployments' && (
                  <div className="row">
                    <Button disabled>Deploy</Button>Release freeze · Try again
                    after <Time iso={sample.due} />
                  </div>
                )}
                <SiblingTabs
                  label="Replay hosts"
                  items={{
                    North: (
                      <div className="stack">
                        <RecordText>{record}</RecordText>
                        <Button
                          onClick={() => {
                            selectSouth(false)
                            expand(true)
                          }}
                        >
                          Open full page
                        </Button>
                      </div>
                    ),
                    South: (
                      <div className="stack">
                        <RecordText>{other}</RecordText>
                        <Button
                          onClick={() => {
                            selectSouth(true)
                            expand(true)
                          }}
                        >
                          Open full page
                        </Button>
                      </div>
                    ),
                  }}
                />
              </section>
              {route === 'Factory / Decisions' && (
                <section className="cell">
                  <h2>Publish route atlas · Iris</h2>
                  <p>
                    <RecordText>Revision 7 · A second operator must review the staging
                    release.</RecordText>
                  </p>
                  <details>
                    <summary>Review evidence</summary>All routes matched. Verify
                    the signed digest after publication.
                  </details>
                </section>
              )}
              <section className="cell">
                <h2>Session · Flight controls</h2>
                <label>
                  Draft
                  <span className="reticle">
                    <textarea
                      value={draft}
                      onChange={(e) => write(e.target.value)}
                    />
                  </span>
                </label>
              </section>
            </div>
          </div>
        </>
      )}
      {panel && (
        <Sheet title={panel} close={() => show('')}>
          {panel === 'Evidence' ? (
            <p>
              <RecordText>{south
                ? 'Crosswind check · Awaiting reviewer signature.'
                : 'Coastal replay · Turn radius met the expected limit.'}</RecordText>
            </p>
          ) : panel === 'Alarms' ? (
            alert
          ) : panel === 'Account' ? (
            <>
              <RecordText>Ada · Build 7.4</RecordText>
              <Button
                onClick={() => {
                  sign(false)
                  show('')
                }}
              >
                Sign out
              </Button>
            </>
          ) : panel === 'Inbox' ? (
            <>
              Publish route atlas · Iris · Review required
              <Button onClick={() => visit('Factory / Decisions')}>
                Review release decision
              </Button>
            </>
          ) : panel === 'Activity' || panel === 'Notifications' ? (
            <>
              <Time date iso={sample.lastGood} />
              <Button
                onClick={() => {
                  show('')
                  selectSouth(false)
                  remember(route)
                  go('Factory / Proof')
                  expand(true)
                }}
              >
                Factory · Run · Coastal replay · Revision 7
              </Button>
            </>
          ) : (
            <>
              <label>
                Find a destination
                <span className="reticle">
                  <input
                    value={query}
                    onChange={(e) => search(e.target.value)}
                  />
                </span>
              </label>
              {['Factory / Run · Coastal replay', ...links]
                .filter((x) => x.toLowerCase().includes(query.toLowerCase()))
                .map((x) => (
                  <Button
                    key={x}
                    onClick={() => {
                      if (x.includes('Run ·')) {
                        visit('Factory / Proof')
                        selectSouth(false)
                        remember(route)
                        expand(true)
                      } else visit(x)
                    }}
                  >
                    {x}
                  </Button>
                ))}
              {panel === 'Command palette' && (
                <Button onClick={() => show('Account')}>Sign out…</Button>
              )}
            </>
          )}
        </Sheet>
      )}
    </div>
  )
}
