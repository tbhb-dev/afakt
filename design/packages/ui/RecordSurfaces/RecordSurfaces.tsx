import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Time } from '../Time/Time'
import { StatusChip } from '../StatusChip/StatusChip'
import { Button } from '../Button/Button'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import '../Disabled/Disabled.css'
import './RecordSurfaces.css'
export type Value = string | number | Record<string, number> | null
export type RecordData = {
  id: string
  title: string
  revision?: string
  updated: string
  fields: Value[]
  state: string
  mark: string
  relation: string
  evidence: string
  check?: string
  next?: string
  result?: string
  alarm?: string
  selected?: boolean
  forbidden?: boolean
  allowed: boolean
  href: string
  onOpen?: ViewProps['onOpen']
  onRetry?: () => void
}

type OrderedSurface = Pick<SurfaceProps, 'labels' | 'className' | 'action' | 'role'> & {
  type: string
  record: RecordData
}

function normalize(props: SurfaceProps | OrderedSurface): SurfaceProps {
  if ('kind' in props) return props
  const { record, type, ...surface } = props
  const fields = Object.fromEntries(surface.labels.map((label, index) => {
    const value = index === 0 ? record.title : record.fields[index - 1]
    if (value == null) return [label, undefined]
    return [label, typeof value === 'object'
      ? Object.entries(value).map(([key, count]) => key + ' ' + count).join(' · ')
      : String(value)]
  }))
  return {
    ...surface, kind: type, href: record.href, selected: record.selected, onOpen: record.onOpen,
    record: {
      ...record, fields, relationship: record.relation, history: record.check ?? record.result,
      stale: record.mark === 'Unknown', watch: record.mark === 'Watch', denied: !record.allowed,
    },
  }
}


export type Snapshot = {
  id: string
  title: string
  state: string
  revision?: string
  updated: string
  fields: Record<string, string | undefined>
  relationship: string
  links?: { label: string; text: string }[]
  history: string
  evidence: string
  next?: string
  result?: string
  stale?: boolean
  watch?: boolean
  alarm?: string
  denied?: boolean
}
export type ViewProps = {
  record: Snapshot
  href: string
  selected?: boolean
  onOpen?: React.MouseEventHandler<HTMLAnchorElement>
  onAction?: () => void
}
type SurfaceProps = ViewProps & {
  kind: string
  labels: string[]
  className: string
  action?: string
  role?: string
}

export function Value({ value }: { value?: string }) {
  if (!value) return <span className="muted">Not recorded</span>
  if (/^\d{4}-\d\d-\d\dT/.test(value)) return <Time iso={value} date />
  return <RecordText>{value}</RecordText>
}

function Fields({ record, labels }: Pick<SurfaceProps, 'record' | 'labels'>) {
  return <dl>{labels.map(label => (
    <div key={label}>
      <dt className="tbhbdev-label">{label}</dt>
      <dd><Value value={label === 'Updated' || label === 'Last reliable update' ? record.updated : record.fields[label]} /></dd>
    </div>
  ))}</dl>
}

function Identity({ props, detail, cited }: { props: SurfaceProps; detail?: boolean; cited?: boolean }) {
  const { record: r, kind, href, selected, onOpen } = props
  const state = r.stale ? 'Unknown' : r.state
  const name = [kind, r.title, r.watch ? 'Watch '+state : cited ? 'Recorded '+state : state].join(', ')
  const title = detail ? <h1><RecordText>{r.title}</RecordText></h1> : (
    <a href={href} onClick={onOpen} aria-current={selected || undefined}
      aria-label={cited ? r.title+' · '+r.id+' / '+r.revision+', '+kind+', Recorded '+state : name}>
      <RecordText>{r.title}</RecordText>{cited && <code> · {r.id} / {r.revision}</code>}
    </a>
  )
  return <>
    <div className="rs-type tbhbdev-label">{kind}{!cited && <code> / {r.id}</code>}</div>
    <div className="rs-head">
      {detail || cited ? title : <h2>{title}</h2>}
      <StatusChip state={r.stale ? 'Unknown' : r.watch ? 'Watch' : r.result ? 'Ended' : 'Routine'}>
        {cited && 'Recorded · '}{r.watch && 'Watch · '}{state}
      </StatusChip>
    </div>
    {r.result && <div><RecordText>{r.result}</RecordText></div>}
    {r.next && (!cited || r.watch) && <div>Next check · <Value value={r.next} /></div>}
    {r.alarm && <AlarmBadge priority={2} count="Active" cause={r.alarm} />}
  </>
}

function Updated({ record }: ViewProps) {
  return <div className="rs-update">{record.stale ? 'Last reliable update' : 'Updated'} <Time iso={record.updated} date /></div>
}

export function Card(input: SurfaceProps | OrderedSurface) {
  const props = normalize(input)
  return <article className={'rs '+props.className}>
    <Identity props={props} />
    <Fields {...props} />
    <Updated {...props} />
  </article>
}

export function Citation(input: SurfaceProps | OrderedSurface) {
  const props = normalize(input)
  return <div className={'rs '+props.className}>
    {props.record.revision ? <>
      <Identity props={props} cited />
      <Fields {...props} />
    </> : 'Unavailable'}
  </div>
}

export function SessionPanelEntry(input: SurfaceProps | OrderedSurface) {
  const props = normalize(input)
  const { record, labels, className } = props
  return <aside className={'rs '+className} aria-label={"Session context " + record.id + " " + record.state}>
    <Identity props={props} />
    <Fields record={record} labels={labels.slice(0, 1)} />
    <Fields record={record} labels={[labels[1], record.stale ? 'Last reliable update' : 'Updated']} />
  </aside>
}

export function ListRow(input: SurfaceProps | OrderedSurface) {
  const props = normalize(input)
  const { labels, record, selected, className } = props
  return <div className={'rs '+className} data-selected={selected}>
    <table>
      <thead><tr>{labels.map(label => <th key={label} scope="col" className="tbhbdev-label">{label}</th>)}</tr></thead>
      <tbody><tr>
        <th scope="row">
          <Identity props={props} />
          <Updated {...props} />
          {selected && <strong>✓ Selected</strong>}
        </th>
        {labels.slice(1).map(label => <td key={label}>
          <span className="tbhbdev-label" aria-hidden="true">{label}</span>
          <Value value={record.fields[label]} />
        </td>)}
      </tr></tbody>
    </table>
  </div>
}

export function Detail(input: SurfaceProps | OrderedSurface) {
  const props = normalize(input)
  const { record: r, labels, className, role, action, onAction } = props
  const anchor = React.useId()
  const blocked = r.denied || r.stale || !onAction
  return <article className={'rs '+className}>
    <Identity props={props} detail />
    <Fields record={r} labels={labels.slice(0, 2)} />
    <Fields record={r} labels={labels.slice(2)} />
    <div><RecordText>{r.evidence}</RecordText></div>
    <section>
      <h2>Relationships</h2>
      {r.links ? <>
        <div className="row">
          {r.links.map(({ label }, i) => <a key={label} href={'#'+anchor+i}><RecordText>{label}</RecordText></a>)}
        </div>
        {r.links.map(({ label, text }, i) => (
          <div key={label} id={anchor+i} tabIndex={-1}><RecordText>{text}</RecordText></div>
        ))}
      </> : <RecordText>{r.relationship}</RecordText>}
    </section>
    <section>
      <h2>History</h2>
      <code>{r.revision}</code> · <RecordText>{r.history}</RecordText>
      <Updated {...props} />
    </section>
    <div className="row">
      <Button primary disabled={blocked} onClick={onAction}>{action}</Button>
      {blocked && <span className="muted">{r.denied ? 'Required role · '+role : r.stale ? 'Refresh evidence first.' : 'Read only'}</span>}
    </div>
  </article>
}
