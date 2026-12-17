import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '@afakt/ui'
import { ComponentReleases } from './component-releases'
import type { SbC45ComponentReleasesReleaseState as ReleaseState } from '@afakt/fixtures'
import { Promotion } from '../../shared/promotion'
import type { SbC44PromotionPathInDeployScreensPromotionState as PromotionState } from '@afakt/fixtures'
import React, { useRef, useState } from 'react'
import { ScreenShell, useLocked, useWorkspace } from '@afakt/fixtures'
import { Time } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'
import {
  SbC20ProductsScreensProducts as products,
  SbC20ProductsScreensAlarms as alarms,
  SbC20ProductsScreensEmptyMessages as none,
  SbC20ProductsScreensDigests as digests,
  SbC20ProductsScreensReports as reports,
  SbC20ProductsScreensIntervals as intervals,
  SbC20ProductsScreensTrend as trend,
  SbC20ProductsScreensRegions as regions,
  SbC20ProductsScreensPreviews as previews,
  type SbC20ProductsScreensProduct as Product,
} from '@afakt/fixtures'
import { Button } from '@afakt/ui'
import { AlarmBadge } from '@afakt/ui'
import { Sparkline } from '@afakt/ui'
import { ListRow } from '@afakt/ui'
import { ComponentListRow } from '@afakt/views'
import { EnvironmentListRow } from '@afakt/views'
import { ServiceLevelObjectiveListRow } from '@afakt/views'
import './products.css'

const overview = 'Products overview'
const catalog = 'Catalog'
const home = 'Product home'
const [health, environments, releases, feedback] = previews.map((row) => row[0])
const labels = Object.fromEntries(
  [
    overview,
    catalog,
    home,
    health,
    environments,
    releases,
    feedback,
    'Components',
    'Repositories',
    'Feedback',
    'Live versions',
  ].map((name) => [name, name]),
)
const href = (page: string, p: Product) =>
  '?viewMode=story&id=experiences-products-screens-' +
  page.toLowerCase().replaceAll(' ', '-') +
  '--typical&product=' +
  p.key
const updated = sample.reported
type Scope = { p: Product; busy: boolean; empty: boolean; stale: boolean }

function Count({ label, n }: { label: string; n: number }) {
  return (
    <span className="pd-count">
      {label} <b data-zero={!n}>{n.toLocaleString('en-US')}</b>
    </span>
  )
}

function Filters({
  rows,
  fields,
  clear,
  onChange,
}: {
  rows: Record<string, string>[]
  fields: Record<string, string>
  clear: () => void
  onChange: (f: Record<string, string[]>) => void
}) {
  const [filters, set] = useState<Record<string, string[]>>({})
  function apply(next: typeof filters) {
    set(next)
    onChange(next)
  }
  return (
    <div className="pd-line">
      {Object.entries(fields).map(([key, label]) => (
        <details key={key}>
          <summary>
            {label} · {filters[key]?.join(', ') || 'All'}
          </summary>
          {[...new Set(rows.map((r) => r[key]))].map((value) => {
            const selected = filters[key] || []
            return (
              <label key={value}>
                <input
                  type="checkbox"
                  checked={selected.includes(value)}
                  onChange={(e) =>
                    apply({
                      ...filters,
                      [key]: e.target.checked ? [...selected, value] : selected.filter((v) => v !== value),
                    })
                  }
                />
                <RecordText>{value}</RecordText>
              </label>
            )
          })}
        </details>
      ))}
      <Button
        onClick={() => {
          apply({})
          clear()
        }}
      >
        Clear filters
      </Button>
    </div>
  )
}
function matches(row: Record<string, string>, filters: Record<string, string[]>) {
  return Object.entries(filters).every(([key, values]) => !values.length || values.includes(row[key]))
}
function snapshot(id: string, title: string, state: string, fields: Record<string, string>) {
  return { id, title, state, fields, updated, history: '', relationship: '', evidence: '' }
}
function Catalog({ busy, stale }: Scope) {
  const search = useRef<HTMLInputElement>(null)
  const [q, query] = useState('')
  const [filters, set] = useState<Record<string, string[]>>({})
  const [sort, order] = useState<keyof Product>('name')
  const [asc, direction] = useState(true)
  const rows = products.slice(0, busy ? 6 : 4)
  const found = rows
    .filter(
      (r) =>
        matches(r, filters) &&
        [r.name, r.key, r.owner, r.component, r.repo]
          .join(' ')
          .toLowerCase()
          .includes(q.trim().toLowerCase()),
    )
    .sort((a, b) => (asc ? 1 : -1) * a[sort].localeCompare(b[sort]) || a.key.localeCompare(b.key))
  return (
    <>
      <section className="pd-panel">
        <label>
          Find a product, owner, component or repository
          <input type="search" ref={search} value={q} onChange={(e) => query(e.target.value)} />
        </label>
        <Filters
          rows={rows}
          fields={{ owner: 'Owner', lifecycle: 'Lifecycle', health: 'Health' }}
          clear={() => {
            query('')
            search.current?.focus()
          }}
          onChange={set}
        />
      </section>
      <div className="pd-line">
        <span role="status">{found.length ? <Count label="Products" n={found.length} /> : 'No matches'}</span>
        {(['name', 'owner', 'lifecycle', 'health', 'version', 'running'] as const).map((k) => (
          <Button
            key={k}
            onClick={() => {
              direction(k === sort ? !asc : true)
              order(k)
            }}
          >
            {k === 'version' ? 'Latest release' : k[0].toUpperCase() + k.slice(1)}
            {sort === k ? (asc ? ' ↑ ascending' : ' ↓ descending') : ''}
          </Button>
        ))}
      </div>
      {found.map((p) => (
        <div key={p.key}>
          <ListRow
            kind="Product"
            className="product-list-row"
            href={href(home, p)}
            labels={['Product', 'Purpose', 'Owner', 'Lifecycle', 'Running in production']}
            record={snapshot(p.key, p.name, p.lifecycle, {
              Purpose: p.purpose,
              Owner: p.owner,
              Lifecycle: p.lifecycle,
              'Running in production': stale ? 'Unknown' : p.running,
            })}
          />
          <div className="pd-line pd-foot">
            {p.component} · {p.repo}
            {p.owner !== 'Unassigned' && <a href={'/platform/role/' + p.owner}>{p.owner} contacts</a>}
            <a href={href(health, p)}>
              {p.name} ·{' '}
              <RecordText>{stale
                ? 'Unknown · stale'
                : p.health === 'Unknown'
                  ? 'Unknown · samples expired'
                  : p.health + (p.version ? ' · Full coverage · 1 min ago' : '')}</RecordText>
            </a>
            <a href={href(releases, p)}>
              {p.version ? (
                <>
                  {p.component} <RecordText>{p.version}</RecordText> · Verified <Time iso={sample.start} />
                </>
              ) : (
                'No verified release'
              )}
            </a>
            {p.version && (
              <a href={href(environments, p)}>
                {p.name} · <RecordText>{stale ? 'Last observations' : p.running}</RecordText>
              </a>
            )}
          </div>
        </div>
      ))}
    </>
  )
}
function Home({ p, busy, empty, stale }: Scope) {
  const locked = useLocked()
  const [purpose, save] = useState(p.purpose)
  const [draft, edit] = useState<string | null>(null)
  const [revision, bump] = useState(7)
  const [saving, setSaving] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  function close() {
    edit(null)
    requestAnimationFrame(() => button.current?.focus())
  }
  const proposed = empty || !p.version
  return (
    <>
      <section className="pd-panel">
        <h2>
          {p.name} · {p.key} · {proposed ? 'Proposed' : p.lifecycle}
        </h2>
        <div>{purpose}</div>
        <div className="pd-line">
          {p.owner} <a href={'/platform/role/' + p.key}>Contact support</a>
          <span role="status"><RecordText>{saving ? 'Saving…' : 'Revision ' + revision}</RecordText></span>
          {draft === null ? (
            <Button ref={button} disabled={locked} onClick={() => edit(purpose)}>
              Edit purpose
            </Button>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (saving) return
                setSaving(true)
                requestAnimationFrame(() => {
                  save(draft.trim())
                  bump(revision + 1)
                  setSaving(false)
                  close()
                })
              }}
            >
              <label>
                Purpose
                <input
                  autoFocus
                  required
                  pattern=".*\S.*"
                  value={draft}
                  onChange={(e) => edit(e.target.value)}
                />
              </label>
              <Button primary disabled={saving}>
                Save
              </Button>
              <Button type="button" onClick={close}>
                Cancel
              </Button>
            </form>
          )}
        </div>
      </section>
      {proposed
        ? 'No components yet'
        : [p.component, ...(busy ? ['Import', 'Validation'] : [])].map((name) => {
            const repo = 'freight/' + name.toLowerCase()
            return (
              <div key={name} id={name}>
                <ComponentListRow
                  record={{
                    kind: 'Component',
                    id: name,
                    title: name,
                    state: p.lifecycle === 'Retired' ? 'Withdrawn' : 'Supported',
                    mark: 'Routine',
                    updated,
                    relation: p.name,
                    history: 'Manifest updated',
                    values: {
                      'manifest path': repo + '/service.yaml',
                      version: p.version,
                      'manifest revision': '8a7b21c',
                    },
                  }}
                />
                <details className="pd-foot">
                  <summary>Repositories · Maintained by {p.owner}</summary>
                  <div className="pd-line">
                    {repo} · {p.owner} · Private · main
                    <a href={'#' + name}>{name}</a>
                    <a href={'/platform/flags/' + name}>Flags</a>
                    {['issues', 'pulls', 'commits'].map((k) => (
                      <a key={k} href={'/factory/' + repo + '/' + k}>
                        {k}
                      </a>
                    ))}
                  </div>
                </details>
              </div>
            )
          })}
      <div className="pd-grid">
        {previews.map(([title, description, a, url, b, target], i) => (
          <section className="pd-panel" key={title}>
            <h2>
              <a href={i < 4 ? href(title, p) : i === 4 ? '/planning/roadmap' : '/knowledge'}>{title}</a>
            </h2>
            <Time iso={updated} date />
            {proposed && i < 4 ? (
              ['Target unset', 'No environments', 'No releases', 'No feedback · No observations'][i]
            ) : (
              <>
                <div>
                  <RecordText>{description}</RecordText> ·{' '}
                  <RecordText>{
                    [
                      stale
                        ? 'Unknown'
                        : p.health +
                          ' · ' +
                          (p.health === 'Missed target' ? '99.86%' : '99.92%') +
                          ' against ≥99.9% over 30 days',
                      stale ? 'Unknown' : p.component + ' · East ' + p.running + ' · West ' + p.version,
                      p.version + ' · Registry and mirror verified',
                      <Count label="Active" n={814} />,
                      <a href="/factory/issue/431">Open issue · Export timeout</a>,
                      p.version || 'Draft',
                    ][i]
                  }</RecordText>
                </div>
                <div className="pd-line">
                  <a href={url}>{a}</a>
                  <a href={target}>{b}</a>
                </div>
              </>
            )}
          </section>
        ))}
      </div>
    </>
  )
}
function useRolloutSelection() {
  const [selected, set] = useState<string[]>([])
  const [groups, expand] = useState<Record<string, boolean>>({})
  return { selected, set, groups, expand }
}
const RolloutSelection = React.createContext<ReturnType<typeof useRolloutSelection> | null>(null)

function Environments({ p, busy, stale }: Scope) {
  const { selected, set, groups, expand } = React.useContext(RolloutSelection)!
  return (
    <>
      <div className="pd-line">
        Production · Last hour ending <Time iso={updated} />
        <Button
          disabled={stale || selected.length !== 2}
          onClick={() =>
            location.assign(
              '/insights/drill-down?product=' +
                p.key +
                '&component=' +
                p.component +
                '&regions=' +
                selected.join(',') +
                '&window=1h',
            )
          }
        >
          Compare regions
        </Button>
      </div>
      {regions.slice(0, busy ? 4 : 2).map((region) => {
        const mixed = region === 'East' && p.running === 'Mixed'
        const id = p.key + '-' + region
        return (
          <section key={id} className="pd-panel">
            <div className="pd-line">
              <label>
                <input
                  type="checkbox"
                  checked={selected.includes(region)}
                  onChange={(e) =>
                    set(e.target.checked ? [...selected, region] : selected.filter((r) => r !== region))
                  }
                />
                Production {region}
              </label>
              <a href={'/platform/environment/' + id}>Platform environment</a> · {p.owner} · Dispatchers
            </div>
            <EnvironmentListRow
              record={{
                kind: 'Environment',
                id,
                title: region + ' · ' + p.component,
                state: stale ? 'Unknown' : mixed ? 'Mixed' : 'Matches request',
                mark: stale ? 'Unknown' : mixed ? 'Watch' : 'Routine',
                updated,
                relation: p.name,
                history: 'Deployment requested',
                values: {
                  tier: 'Production',
                  'live version': stale ? 'Unknown' : mixed ? 'Mixed' : p.version,
                  region,
                },
              }}
            />
            <div>
              {region} · {p.component} · Requested <RecordText>{p.version}</RecordText>{' '}
              <a href={href(releases, p)}>
                <code>{digests[0]}</code>
              </a>
            </div>
            {(mixed ? [6, 3] : [10]).map((n, i) => (
              <details
                key={i}
                open={!!groups[id + i]}
                onToggle={(event) => {
                  const open = event.currentTarget.open
                  expand((previous) =>
                    previous[id + i] === open ? previous : { ...previous, [id + i]: open },
                  )
                }}
              >
                <summary>
                  {region} · {p.component} · {stale ? 'Last observed' : 'Observed'} <RecordText>{i ? '2.3' : p.version}</RecordText>{' '}
                  <Count label={stale ? 'Expired reports' : 'Targets'} n={n} /> <Time iso={updated} />
                </summary>
                <a href={href(releases, p)}>
                  <code>{digests[i]}</code>
                </a>
                {Array.from({ length: n }, (_, j) => (
                  <div className="pd-line" key={j}>
                    <a href={'/platform/host/' + id + '-' + (j + 1 + i * 6)}>
                      <RecordText>{id + '-' + (j + 1 + i * 6)}</RecordText>
                    </a>
                    <Time iso={updated} />
                    {stale ? 'Report expired' : i ? 'Waiting for restart' : 'Matches request'}
                  </div>
                ))}
              </details>
            ))}
            <div className="pd-line">
              <RecordText>{stale
                ? 'Unknown · Reports expired 12 minutes ago'
                : mixed
                  ? 'Mixed · One host stopped reporting'
                  : 'Matches request'}</RecordText>
              <Count label="Unknown" n={stale ? 10 : mixed ? 1 : 0} />
              <a href={'/platform/deployments/' + id}>
                {mixed ? 'Rolling out' : 'Completed'} · Stage history
              </a>
              <a href={href(health, p)}>{stale ? 'Unknown' : p.health}</a>
            </div>
          </section>
        )
      })}
    </>
  )
}
function Releases({ p, busy }: Scope) {
  const [major, minor] = p.version.split('.').map(Number)
  const versions = [p.version, major + '.' + (minor - 1), ...(busy ? [major + '.' + (minor + 1)] : [])]
  const [pair, set] = useState([1, 0])
  const [result, show] = useState(false)
  return (
    <>
      <div className="pd-line">
        <RecordText>{p.component + ' · Latest verified ' + p.version}</RecordText> <Time iso={sample.start} />
        <a href={href(environments, p)}>Check running versions</a>
      </div>
      {versions.map((v, i) => {
        const path = '/factory/release/' + p.key + '-' + v
        const partial = i === 2
        return (
          <div key={v}>
            <ListRow
              kind="Release"
              className="release-list-row"
              href={path}
              labels={['Component', 'Tag time', 'Publisher', 'Artifact digest', 'Destination results']}
              record={snapshot(p.key + '-' + v, p.component + ' ' + v, partial ? 'Publishing' : 'Verified', {
                'Tag time': [sample.priorStart, sample.created, sample.midpoint][i],
                Publisher: p.owner,
                'Artifact digest': digests[i],
                'Destination results': partial ? 'Mirror failed' : 'Registry and mirror verified',
              })}
            />
            <details className="pd-foot">
              <summary><RecordText>{v}</RecordText> · Destination evidence</summary>
              {['Public registry', 'Partner mirror'].map((name, j) => (
                <div key={name} className="pd-line">
                  <RecordText>{name + ' · ' + (j ? 'Partners' : 'All subscribers') + ' · Available ' + (partial && j ? p.version : v)}</RecordText>
                  <Time iso={partial ? sample.end : i ? sample.priorStart : sample.start} />
                  <a href={path + '#destination-' + j}>
                    {partial && j ? 'Timeout · Publisher retry in Factory' : 'Verified'}
                  </a>
                </div>
              ))}
              <a href={'/insights/metric/adoption?version=' + v}>Measured adoption</a>
            </details>
          </div>
        )
      })}
      <section className="pd-panel">
        {['Baseline', 'Comparison'].map((label, index) => (
          <fieldset key={label}>
            <legend>{label}</legend>
            {versions.map((v, i) => (
              <label key={v}>
                <input
                  type="radio"
                  name={label}
                  checked={pair[index] === i}
                  onChange={() => {
                    set(pair.map((n, k) => (k === index ? i : n)))
                    show(false)
                  }}
                />
                <RecordText>{v}</RecordText> · <code>{digests[i]}</code>
              </label>
            ))}
          </fieldset>
        ))}
        <div>
          <Button
            primary
            disabled={pair[0] === pair[1]}
            onClick={() => {
              show(true)
              requestAnimationFrame(() => document.getElementById('difference')?.focus())
            }}
          >
            Compare
          </Button>
        </div>
        {result && (
          <div role="status">
            <h2 tabIndex={-1} id="difference">
              <RecordText>{versions[pair[0]]}</RecordText> → <RecordText>{versions[pair[1]]}</RecordText> ·{' '}
              {pair.includes(2) ? 'Unknown scope' : 'Stream large exports'}
            </h2>
            <div className="pd-line">
              <a href="/factory/pr/842">Pull request</a>
              <a href="/factory/run/atlas-24">Run</a>
              <a href="/factory/checks/842">Checks</a>
              <a href="/factory/issue/431">Export timeout</a>
              <a href="/planning/milestones/freight">Milestone</a>
              <a href="/knowledge/releases/exports">Release notes</a>
              <a href={href(feedback, p)}><RecordText>Reports · First 7 days</RecordText></a>
            </div>
          </div>
        )}
      </section>
    </>
  )
}
function Health({ p, busy, stale }: Scope) {
  const missed = busy || p.health === 'Missed target'
  const values = trend.map((v, i) => (stale && i === 3 ? null : missed && i === 3 ? 99.86 : v))

  return (
    <>
      <div className="pd-line">
        <RecordText>{'Complete an export · Production · ' + (stale ? 'Last good sample 12 minutes ago' : 'Sample age 1 min')}</RecordText>
        <Count label="Factory alarms" n={busy ? 3 : 1} />
      </div>
      <ServiceLevelObjectiveListRow
        href="/platform/health/exports"
        record={{
          ...snapshot(p.key, p.component, stale ? 'Unknown' : missed ? 'Missed target' : 'Meeting targets', {
            Indicator: 'Successful exports',
            Target: 'At least 99.9%',
            Window: '30 days',
            'Evaluation time': updated,
          }),
          stale,
          watch: missed,
        }}
      />
      <section className="pd-panel">
        <div className="pd-line">
          {p.owner} · {stale ? 'Coverage unknown' : 'Full coverage'}
          <a href="/insights/metric/exports"><RecordText>{stale ? 'Unknown' : values[3] + '%'}</RecordText> · Actual</a>
          {!stale && (
            <>
              <Count label="Attempts" n={100000} />
              <Count label="Failures left" n={missed ? 0 : 20} />
              <RecordText>{'Burn rate · ' + (missed ? '3.4' : '0.8') + '× over 1 hour'}</RecordText>
            </>
          )}
        </div>
        <Sparkline values={values} label="Export success" target={99.9} unit="%" reported={exampleTimes.reported} />
        <a href="#samples">Read samples and deployments</a>
        <h2 id="samples" tabIndex={-1}>
          Hourly observations
        </h2>
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Success</th>
              <th>Deployment</th>
            </tr>
          </thead>
          <tbody>
            {values.map((v, i) => (
              <tr key={i}>
                <th scope="row">
                  <Time iso={intervals[i]} />
                </th>
                <td><RecordText>{v ? v + '%' : 'Gap · Reports expired'}</RecordText></td>
                <td>{i === 2 ? <a href={href(environments, p)}>East · <RecordText>{p.version}</RecordText></a> : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section className="pd-panel">
        <Count label="Incidents" n={busy ? 3 : 1} />
        {alarms.slice(busy ? 0 : 1, busy ? 3 : 2).map((cause, i) => (
          <div key={cause}>
            <AlarmBadge priority={busy ? ((i + 1) as 1 | 2 | 3) : 2} cause={cause} count="Unacknowledged" />
            <div className="pd-line">
              Onset <Time iso={sample.incident} />
              <RecordText>{'· ' + ['Downloads blocked', 'Partner updates delayed', 'Jobs may queue'][busy ? i : 1] + ' · ' + (i + 2) + ' min left'}</RecordText>
              <Count label="Affected products" n={1} />
            </div>
            <details>
              <summary>
                Inspect <Count label="Symptoms" n={1} />
              </summary>
              <a
                href={
                  ['/platform/deployments/atlas#east', '/factory/release/ATL-2.4', '/platform/hosts/east'][
                    busy ? i : 1
                  ]
                }
              >
                {cause} · Open source history
              </a>
            </details>
          </div>
        ))}
        <Count label="Out of service" n={0} />
      </section>
    </>
  )
}
function Feedback({ p, busy }: Scope) {
  const locked = useLocked()
  const rows = reports.slice(0, busy ? 5 : 2).map((r) => ({ ...r, component: p.component }))
  const [filters, set] = useState<Record<string, string[]>>({})
  const found = rows.filter((r) => matches(r, filters))
  const [step, change] = useState('link')
  function move(next: string) {
    change(next)
    requestAnimationFrame(() => document.getElementById(next)?.focus())
  }
  return (
    <>
      <section className="pd-panel">
        <h2>Dispatchers · <RecordText>{p.version}</RecordText> <RecordText>· Last 7 days</RecordText></h2>
        Each account with a completed export counts once.
        <div className="pd-line">
          <Count label="Active users" n={814} />
          <Count label="Eligible" n={960} />
          Full coverage
          <a href="/insights/metric/exports">Usage measure</a>
        </div>
      </section>
      <Filters
        rows={rows}
        fields={{
          audience: 'Audience',
          component: 'Component',
          version: 'Version',
          channel: 'Channel',
          owner: 'Triage owner',
          state: 'State',
        }}
        clear={() => {}}
        onChange={set}
      />
      <div role="status" className="pd-line">
        {!found.length ? (
          'No matches'
        ) : (
          <>
            <Count label="Reports" n={found.length} />
            <Count label="Reporters" n={new Set(found.map((r) => r.person)).size} />
          </>
        )}
      </div>
      {found.map((r) => {
        const id = 'report-' + reports.findIndex((item) => item.summary === r.summary)
        return (
          <div key={id}>
            <ListRow
              kind="Feedback"
              className="feedback-list-row"
              href={'#' + id}
              labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']}
              record={snapshot(id, r.summary, r.state, {
                'Reported effect': r.effect,
                'Triage owner': r.owner,
                Channel: r.channel,
                'Received time': sample.created,
              })}
            />
            <section className="pd-panel">
              <h2 tabIndex={-1} id={id}>
                {r.summary}
              </h2>
              <div>
                {r.audience} · Reported <RecordText>{r.version}</RecordText> ·{' '}
                <a href={href(environments, p)}>Production · <RecordText>{p.running}</RecordText></a>
              </div>
              <div>“{r.effect}” · Redacted</div>
              {r.state === 'Assessing' && (
                <div className="pd-line" role="status">
                  <a href="/intent/reliable-exports">Intent · Reliable exports</a>
                  {step === 'link' ? (
                    <Button id="link" disabled={locked} onClick={() => move('picker')}>
                      Link issue
                    </Button>
                  ) : step === 'picker' ? (
                    <label>
                      Issue
                      <select id="picker" defaultValue="" onChange={() => move('confirm')}>
                        <option value="" disabled>
                          Choose issue
                        </option>
                        <option>Export timeout</option>
                      </select>
                    </label>
                  ) : step === 'confirm' ? (
                    <>
                      <h3 id="confirm" tabIndex={-1}>
                        Link {p.name} · Export timeout?
                      </h3>
                      <Button onClick={() => move('saved')}>Save</Button>
                    </>
                  ) : (
                    <a id="saved" href="/factory/issue/431">
                      Linked · Export timeout
                    </a>
                  )}
                  {['confirm', 'picker'].includes(step) && (
                    <Button onClick={() => move('link')}>Cancel</Button>
                  )}
                </div>
              )}
              {r.state === 'Dismissed' && (
                <a href="/knowledge/decisions/dates">Keep the standard date order for imports</a>
              )}
              {r.state === 'Addressed' && (
                <div className="pd-line">
                  Restored headers · <a href="/factory/issue/432">Issue</a>
                  <a href="/factory/pr/845">Change</a>
                  <a href={href(releases, p)}>Available in <RecordText>{p.version}</RecordText></a>
                </div>
              )}
            </section>
          </div>
        )
      })}
      <section className="pd-panel">
        <h2>Dispatchers · Successful exports per attempt</h2>
        <div><RecordText>Before adoption · Prior 7 days · 98.7%</RecordText></div>
        <div><RecordText>After adoption · First 7 days · 99.92%</RecordText></div>
        <a href={href(health, p)}>Service levels</a>
      </section>
    </>
  )
}
const pages = {
  [home]: Home,
  [catalog]: Catalog,
  [environments]: Environments,
  [health]: Health,
  [releases]: Releases,
  [feedback]: Feedback,
}
export function Products({
  promotionState = 'Typical',
  releaseState = 'Typical',
  initial,
  busy = false,
  empty = false,
  stale = false,
}: {
  initial: string
  promotionState?: PromotionState
  releaseState?: ReleaseState
  busy?: boolean
  empty?: boolean
  stale?: boolean
}) {
  const selection = useRolloutSelection()
  const { page, navigate } = useWorkspace(initial, labels)
  const title =
    (
      { Components: home, Repositories: home, Feedback: feedback, 'Live versions': environments } as Record<
        string,
        string
      >
    )[page] || page
  const key = new URLSearchParams(location.search).get('product')
  const p = empty && title === home ? products[2] : products.find((r) => r.key === key) || products[0]
  return (
    <div className="pd-shell" onClickCapture={navigate}>
      <RolloutSelection.Provider value={selection}>
        <ScreenShell
          defaultCurrent={page}
          showHeading={false}
          counts={
            title === health && !empty
              ? {
                  'Active alarms': busy ? 3 : 1,
                  Shelved: 0,
                  'Suppressed by design': 0,
                  'Out of service': 0,
                  Disabled: 0,
                }
              : undefined
          }
        >
          {title === releases && !key && !busy
            ? <ComponentReleases state={empty ? 'Empty' : releaseState} />
            : title === environments && !key && !busy && !stale
            ? <Promotion product state={empty ? 'Empty' : promotionState} />
            : <Content title={title} p={p} busy={busy} empty={empty} stale={stale} />}
        </ScreenShell>
      </RolloutSelection.Provider>
    </div>
  )
}
function Content({ title, p, busy, empty, stale: expired }: Scope & { title: string }) {
  const stale = useLocked() && expired
  const View = pages[title]
  return (
    <div className="pd-screen">
      <header>
        <div className="eyebrow">
          Products / {[overview, catalog].includes(title) ? 'Portfolio' : p.name + ' · ' + p.key}
        </div>
        <h1>{title}</h1>
      </header>
      {(empty || (!p.version && title !== catalog && title !== overview)) && none[title] ? (
        <section role="status" className="pd-panel">
          {none[title]}
          <Time iso={updated} date />
        </section>
      ) : View ? (
        <View p={p} busy={busy} empty={empty} stale={stale} />
      ) : (
        <>
          <section className="pd-panel">
            <h2>Verify a production rollout</h2>
            Follow the release digest to production. Confirm the rollout only when every target reports the
            requested build.
            <div className="pd-line">
              <a href={href(home, p)}>
                {p.name} · {p.component}
              </a>
              <a href={href(releases, p)}>Verified <RecordText>{p.version}</RecordText></a>
              <a href={href(environments, p)}><RecordText>{stale ? 'Unknown' : p.running}</RecordText> · Inspect targets</a>
            </div>
          </section>
          <div className="pd-grid">
            {[catalog, home, environments, releases, health, feedback].map((name, i) => (
              <section className="pd-panel" key={name}>
                <h2>
                  <a href={href(name, p)}>{name}</a>
                </h2>
                {
                  [
                    'Find the accountable team and lifecycle.',
                    p.purpose,
                    'Check requested and observed builds.',
                    'Inspect distribution by audience.',
                    'Trace a missed target to its source.',
                    'Compare reports with usage after delivery.',
                  ][i]
                }
              </section>
            ))}
          </div>
          {busy && <Catalog p={p} busy empty={false} stale={stale} />}
        </>
      )}
    </div>
  )
}
