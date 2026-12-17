import { RecordText } from '@afakt/ui'
import React, { useRef, useState } from 'react'
import * as P from '@observablehq/plot'
import { Plot, ink, neutral } from '@afakt/ui'
import { tokens } from '@afakt/tokens'
import { Button } from '@afakt/ui'
import { ScreenShell, useWorkspace } from '@afakt/fixtures'
import { Time } from '@afakt/ui'
import {
  SbC13InsightsScreensAccepted as accepted,
  SbC13InsightsScreensAccount as account,
  SbC13InsightsScreensAllowance as allowance,
  SbC13InsightsScreensModel as model,
  SbC13InsightsScreensReviewCharges as reviewCharges,
  SbC13InsightsScreensCharges as charges,
  SbC13InsightsScreensCutoff as cutoff,
  SbC13InsightsScreensNeeds as needs,
  SbC13InsightsScreensQueue as queue,
  SbC13InsightsScreensSaved as saved,
  SbC13InsightsScreensWeeks as weeks,
} from '@afakt/fixtures'
import './insights.css'

const pages = {
  overview: 'Weekly review',
  'explore-and-query': 'Explore and query',
  'metric-detail': 'Metric detail',
  'drill-down': 'Inspect contributors',
  'flow-measures': 'Flow measures',
  'usage-and-costs': 'Model usage and costs',
  'objectives-and-key-results': 'Objectives and key results',
  'reports-and-saved-views': 'Reports and saved views',
}
type Page = keyof typeof pages
type State = 'typical' | 'missing' | 'sparse'

function Count({ label, n }: { label: string; n: number }) {
  return (
    <span className="ins-count">
      <RecordText>{label}</RecordText> <b data-zero={!n}>{n}</b>
    </span>
  )
}
function Stat({
  label,
  value,
  note,
}: {
  label: string
  value: React.ReactNode
  note: React.ReactNode
}) {
  return (
    <section>
      <div className="tbhbdev-text-label-medium"><RecordText>{label}</RecordText></div>
      <strong>{typeof value === 'string' ? <RecordText>{value}</RecordText> : value}</strong>
      <div className="muted">{typeof note === 'string' ? <RecordText>{note}</RecordText> : note}</div>
    </section>
  )
}
function Evidence({ week, sparse }: { week: number; sparse: boolean }) {
  const [filter, setFilter] = useState('')
  const [reverse, flip] = useState(false)
  const records = needs.slice(0, sparse ? 1 : needs.length)
  const rows = records
    .map((name, i) => ({
      name,
      pass: sparse || i < accepted[week],
      day: new Date(Date.UTC(2026, 10, 2 + week * 7 + (i % 7), 18)).toISOString(),
    }))
    .filter((r) => r.name.toLowerCase().includes(filter.toLowerCase()))
    .sort((a, b) => a.name.localeCompare(b.name) * (reverse ? -1 : 1))
  return (
    <section>
      <h2>Unattended acceptance · <RecordText>{weeks[week]}</RecordText> UTC</h2>
      <p>
        <RecordText>Sky Route · All routes · v3 ·</RecordText> <RecordText>{sparse ? 100 : accepted[week] * 10}</RecordText><RecordText>% accepted · Target ≥90%</RecordText>
      </p>
      <div className="row">
        <label>
          Search needs{' '}
          <input type="search" value={filter} onChange={(e) => setFilter(e.target.value)} />
        </label>
        <Button onClick={() => flip(!reverse)}>Need {reverse ? 'Z–A' : 'A–Z'}</Button>
      </div>
      <div className="row" role="status">
        <Count label="Due" n={records.length} />
        <Count label="Matches" n={rows.length} />
        <Count label="Shown" n={rows.length} />
      </div>
      {!rows.length && <Button onClick={() => setFilter('')}>Clear search</Button>}
      {rows.map((r) => (
        <details key={r.name}>
          <summary>
            {r.name} · {r.pass ? 'Passed' : 'Late'}
          </summary>
          Due <Time date iso={r.day} /> ·{' '}
          {r.pass ? 'All checks passed by deadline' : 'Replay check passed after deadline'} · No
          intervention
        </details>
      ))}
    </section>
  )
}

const navigation = { ...pages, overview: 'Overview' }

export function Insights({ page: initial, state }: { page: Page; state: State }) {
  const { page, open, navigate } = useWorkspace(initial, navigation)
  return (
    <div className="ins-shell" onClick={navigate}>
      <ScreenShell key={page} defaultCurrent={navigation[page]} showHeading={false}>
        <Review page={page} state={state} open={open} />
      </ScreenShell>
    </div>
  )
}
function Review({ page, state, open }: { page: Page; state: State; open: (page: Page) => void }) {
  const [week, select] = useState<number | null>(null)
  const [prior, compare] = useState(4)
  const [draft, edit] = useState(4)
  const [view, setView] = useState(0)
  const [role, setRole] = useState('Build')
  const [quality, setQuality] = useState(false)
  const dialog = useRef<HTMLDialogElement>(null)
  const missing = state === 'missing',
    sparse = state === 'sparse'
  const cost = page === 'usage-and-costs',
    flow = page === 'flow-measures',
    explore = page === 'explore-and-query',
    goals = page === 'objectives-and-key-results',
    reports = page === 'reports-and-saved-views',
    metric = page === 'metric-detail'
  const total = sparse ? 1 : 10
  const passed = sparse ? 1 : accepted[5]
  const rate = (passed * 100) / total
  const change = rate - accepted[explore && prior >= 0 ? prior : 4] * 10
  const history = weeks
    .map((label, i) => ({ label, i, value: sparse ? 100 : accepted[i] * 10 }))
    .filter((d) => (sparse ? d.i === 5 : !missing || d.i < 5))
  const items = queue.slice(0, sparse ? 1 : 3)
  const ledger = role === 'Review' ? reviewCharges : charges.slice(0, sparse ? 1 : 4)
  const units = ledger.reduce((sum, c) => sum + c.units, 0)
  const origins = sparse || role === 'Review' ? 0 : 2
  const inspect = (i: number) => {
    select(i)
    dialog.current?.showModal()
  }
  const evidence = (i: number) => (
    <Button aria-label={'Inspect contributors · ' + weeks[i]} onClick={() => inspect(i)}>
      Inspect contributors
    </Button>
  )
  const link = (p: Page, label = pages[p]) => (
    <button className="ins-link" onClick={() => open(p)}>
      <RecordText>{label}</RecordText>
    </button>
  )
  const gap = (
    <section role="status">
      <h2>
        Unknown ·{' '}
        {cost
          ? 'Billing incomplete'
          : flow
            ? 'Queue history unavailable'
            : 'Check history incomplete'}
      </h2>
      <p>
        <RecordText>{cost
          ? 'The account ledger stops on Dec 10. Spend, comparisons and unit costs are withheld.'
          : flow
            ? 'The launch log has a gap after Dec 10. Waits and route exits cannot be verified.'
            : 'Checks from Dec 11–13 are missing. The current score and change are withheld.'}</RecordText>
      </p>
      {!cost && !flow && (
        <>
          Last verified · <RecordText>{weeks[4]}</RecordText> <RecordText>UTC · 70%</RecordText> {evidence(4)}
        </>
      )}
    </section>
  )
  const definition = (
    <p>
      Unattended acceptance · <RecordText>v3 · Count each need due once.</RecordText> Divide needs that passed every check by
      the deadline without help by all needs due. Exclude withdrawals before the due date.
    </p>
  )
  const summary = (
    <div className="ins-grid" role="status">
      <Stat
        label="Unattended acceptance"
        value={missing ? 'Unknown' : rate + '%'}
        note={
          missing
            ? 'Checks incomplete'
            : sparse
              ? 'One observation'
              : explore && prior < 0
                ? 'No comparison'
                : change === 0
                  ? 'Unchanged'
                  : 'Up ' + change + ' percentage points'
        }
      />
      <Stat
        label="Due volume"
        value={
          missing ? (
            'Unknown'
          ) : (
            <>
              <Count label="Passed" n={passed} /> <Count label="Due" n={total} />
            </>
          )
        }
        note={missing ? 'Reconciliation pending' : <Count label="Late" n={total - passed} />}
      />
      <Stat
        label="Weekly target"
        value="≥90%"
        note={
          missing
            ? 'Score withheld'
            : rate >= 90
              ? 'Target met'
              : '10 percentage points below target'
        }
      />
    </div>
  )
  const space = tokens.tbhbdev.space
  const rootSize = parseFloat(getComputedStyle(document.documentElement).fontSize)
  const trend = (
    <section>
      <h2>Weekly acceptance</h2>
      <p className="muted"><RecordText>Share of needs due · dashed line marks the 90% target</RecordText></p>
      <Plot
        options={(width) => ({
          marginLeft: space[48].$value.value * rootSize,
          height: Math.round(width / 6 + 2 * space[64].$value.value * rootSize),
          x: {
            domain: [0, 5],
            ticks: [0, 1, 2, 3, 4, 5],
            tickFormat: (i) => ['2', '9', '16', '23', '30', '7'][i],
            label: null,
          },
          y: {
            domain: [0, 100],
            ticks: [0, 50, 100],
            tickFormat: (d) => d + '%',
            grid: true,
            label: null,
          },
          marks: [
            P.ruleY([90], { stroke: neutral, strokeDasharray: '4,4' }),
            P.lineY(history, { x: 'i', y: 'value', stroke: ink }),
            P.dot(history, { x: 'i', y: 'value', fill: ink }),
          ],
        })}
      />
      <p className="muted"><RecordText>Week starting · Nov 2 to Dec 7 UTC · Select a week for evidence</RecordText></p>
      <div className="row">
        {history.map((d) => (
          <Button key={d.i} onClick={() => inspect(d.i)}>
            <RecordText>{d.label + ' · ' + d.value + '%'}</RecordText>
          </Button>
        ))}
      </div>
    </section>
  )
  return (
    <div className="ins-review">
      <div>
        <div className="tbhbdev-text-label-medium">Insights / Sky Route</div>
        <h1>
          {pages[page]}
        </h1>
        {cost && (
          <div className="row">
            <b>{account} <RecordText>· Dec 7–13 UTC</RecordText></b> <RecordText>{model}</RecordText>{' '}
            <label>
              Role{' '}
              <select value={role} onChange={(e) => setRole(e.target.value)}>
                <option>Build</option>
                <option>Review</option>
              </select>
            </label>
          </div>
        )}
        {explore && (
          <section>
            <h2>Did acceptance improve?</h2>
            {definition}
            <div className="row">
              <label>
                <RecordText>Compare Dec 7–13 with</RecordText>{' '}
                <select className="record-id" value={draft} onChange={(e) => edit(Number(e.target.value))}>
                  <option value={-1}>No comparison</option>
                  {weeks.slice(0, 5).map((w, i) => (
                    <option value={i} key={w}>
                      {w}
                    </option>
                  ))}
                </select>
              </label>
              <Button primary disabled={draft === prior} onClick={() => compare(draft)}>
                Apply
              </Button>
              {draft !== prior && 'Pending changes'}
            </div>
          </section>
        )}
        <div className="muted">
          {cost ? 'Allowance resets' : <RecordText>All routes · Dec 7–13, 2026 UTC · Cutoff</RecordText>}{' '}
          <Time date iso={cutoff} /> ·{' '}
          {missing ? 'Incomplete coverage' : sparse ? 'Limited sample' : 'Verified'}
        </div>
      </div>
      {reports && (
        <section>
          <div className="row">
            <Count label="Library" n={sparse ? 1 : 2} />
            {saved.slice(0, sparse ? 1 : 2).map((name, i) => (
              <Button aria-pressed={i === view} key={name} onClick={() => setView(i)}>
                <RecordText>{name}</RecordText>
              </Button>
            ))}
          </div>
          <h2>{view ? 'Saved view · Last complete week' : 'Report · Did acceptance improve?'}</h2>
          <p>
            Maya Chen · Updated <Time date iso={cutoff} /> · Read only
          </p>
          <p>
            <RecordText>{view
              ? 'Rolling seven days against the previous week, grouped by due week.'
              : missing
                ? 'Defer the release decision until checks reconcile.'
                : sparse
                  ? 'Wait for a larger sample before changing release criteria.'
                  : 'Keep the replay gate. Acceptance rose from 70% to 80%, but late checks still delayed delivery.'}</RecordText>
          </p>
          {link('explore-and-query', 'Open in Explore')}
        </section>
      )}
      {goals && (
        <section>
          <h2>Ship flight updates without manual checks</h2>
          <p><RecordText>Maya Chen · Active · Oct–Dec 2026</RecordText></p>
          {link('metric-detail', 'Unattended acceptance · v3')}
          <p>
            <RecordText>Baseline · Nov 30–Dec 6 UTC ·</RecordText> {sparse ? 'Unavailable' : <><RecordText>70%</RecordText> {evidence(4)}</>} <RecordText>· Raise
            to 90% by Dec 31</RecordText>
          </p>
        </section>
      )}
      {flow && (
        <div className="row">
          <Button aria-pressed={!quality} onClick={() => setQuality(false)}>
            Queue
          </Button>
          <Button aria-pressed={quality} onClick={() => setQuality(true)}>
            Route quality
          </Button>
        </div>
      )}
      {!flow && !cost && page !== 'drill-down' && summary}
      {missing && gap}
      {page === 'drill-down' && !missing && <Evidence sparse={sparse} week={5} />}
      {metric && (
        <>
          <div className="row">
            {['Scope', 'Definition', 'Target', 'History', 'Evidence'].map((s) => (
              <a key={s} href={'#ins-' + s}>
                {s}
              </a>
            ))}
          </div>
          <section>
            <h2 id="ins-Scope">Scope</h2>
            <p>Maya Chen · Active · Weekly pooled rate · All routes · UTC due dates</p>
            <h2 id="ins-Definition">Definition</h2>
            {definition}
            <h2 id="ins-Target">Target</h2><RecordText>Maya Chen · At least 90% each week from Oct 1 through Dec
            31 ·</RecordText> {link('objectives-and-key-results', 'Key result')}
          </section>
        </>
      )}
      {(metric || page === 'overview') && <div id="ins-History">{trend}</div>}
      {goals && (
        <section>
          <h2>Owner confidence</h2>
          {sparse ? (
            'Not assessed'
          ) : (
            <>
              <RecordText>Maya Chen · Dec 14 ·</RecordText>{' '}
              {missing
                ? 'Low. Missing checks prevent a reliable forecast.'
                : 'Moderate. Replay checks still finish late on shared routes.'}
            </>
          )}
        </section>
      )}
      {(page === 'overview' || metric || goals || reports || explore) && (
        <section id="ins-Evidence">
          <h2>Acceptance evidence</h2>
          {!metric && !explore && definition}
          {!missing && (
            <div className="row">
              <RecordText>{'Dec 7–13 UTC · ' + rate + '%'}</RecordText> {evidence(5)} {!metric && link('metric-detail')}
            </div>
          )}
          {(explore || reports) && (!explore || prior >= 0) && (
            <div className="row">
              <RecordText>{weeks[explore ? prior : 4] + ' UTC · Target ≥90% · ' +
                (sparse ? 'No earlier samples' : accepted[explore ? prior : 4] * 10 + '%')}</RecordText>{' '}
              {!sparse && evidence(explore ? prior : 4)}
            </div>
          )}
        </section>
      )}
      {page === 'overview' && (
        <div className="ins-grid">
          <Stat
            label="Queue"
            value={missing ? 'Unknown' : '195 min'}
            note={link('flow-measures', 'Review longest wait')}
          />
          <Stat
            label="Allowance used"
            value={missing ? 'Unknown' : (units * 100) / allowance + '%'}
            note={link('usage-and-costs', 'Review charges')}
          />
        </div>
      )}
      {flow &&
        !missing &&
        (quality ? (
          <>
            <div className="ins-grid">
              <Stat
                label="First-pass yield"
                value={sparse ? 'Pending' : '80%'}
                note={
                  sparse ? (
                    <Count label="Pending exits" n={1} />
                  ) : (
                    <>
                      <Count label="First pass" n={8} /> <Count label="Entrants" n={10} />
                    </>
                  )
                }
              />
              <Stat
                label="Rework"
                value={<Count label="Repairs" n={sparse ? 0 : 2} />}
                note="Corrective attempts · v2"
              />
            </div>
            <section>
              <h2><RecordText>Standard route · v2 · Target unset</RecordText></h2>Yield counts entrants that pass every step
              on the first attempt. Wait for all exits before scoring.
            </section>
          </>
        ) : (
          <>
            <div className="ins-grid">
              <Stat
                label="Ready"
                value={<Count label="Issues" n={items.length} />}
                note={sparse ? 'No prior sample' : 'Up by one since last week'}
              />
              <Stat label="Longest wait" value="195 min" note="45 min to advisory limit" />
              <Stat
                label="Launch capacity"
                value={<Count label="Free slots" n={2} />}
                note={<Count label="Eligible issues" n={0} />}
              />
            </div>
            <section>
              <h2>Ready at cutoff</h2>
              <p>
                <RecordText>Queue age · v2 · Includes blocked time since entry. Target under 4 h. All launches
                await prerequisites.</RecordText>
              </p>
              {items.map((item) => (
                <details key={item.name}>
                  <summary>
                    {item.name} · <RecordText>{item.wait}</RecordText> min
                  </summary>
                  {item.reason} · Eligible wait <RecordText>{item.eligible}</RecordText> min
                </details>
              ))}
            </section>
          </>
        ))}
      {cost && (
        <>
          <div className="ins-grid">
            <Stat
              label="Metered units"
              value={missing ? 'Unknown' : units.toLocaleString()}
              note={missing ? 'Ledger incomplete' : <Count label="Runs" n={ledger.length} />}
            />
            <Stat
              label="Allowance"
              value={allowance.toLocaleString() + ' units'}
              note={missing ? 'Share unknown' : (units * 100) / allowance + '% used'}
            />
            <Stat
              label="Cost per clean merge"
              value={missing || !origins ? 'Unknown' : (units * 100) / allowance / origins + ' pp'}
              note={
                missing ? 'Unverified origins' : <Count label="Qualifying origins" n={origins} />
              }
            />
          </div>
          <section>
            <h2><RecordText>Metered usage · v1 · Target unset</RecordText></h2>
            <p>
              Sum of {role.toLowerCase()} charges during the allowance window, divided by the
              account allowance for the share used.
            </p>
            <h2><RecordText>Lifecycle spend · v2 · Target unset</RecordText></h2>
            <p>
              <RecordText>Charges for Nov 16–22 launches as percentage points (pp) of this account’s allowance
              per clean origin. Includes failures and retries. Merges need 14 days without a
              follow-up fix.</RecordText>
            </p>
            {!missing && (
              <details>
                <summary>Inspect contributors · {role}</summary>
                {ledger.map((c) => (
                  <p key={c.run}>
                    <code>{c.run}</code> · {c.origin} · <RecordText>{c.units}</RecordText> units
                  </p>
                ))}
              </details>
            )}
          </section>
        </>
      )}
      <dialog
        ref={dialog}
        aria-label="Inspect contributors"
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            event.preventDefault()
            event.currentTarget.close()
          }
        }}
      >
        <Button onClick={() => dialog.current?.close()}>Close</Button>
        {week !== null && <Evidence key={week} week={week} sparse={sparse} />}
      </dialog>
    </div>
  )
}
