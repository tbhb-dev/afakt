import { RecordText } from '../../../_lib/record-text'
import React, { useRef, useState } from 'react'
import { Button } from '../../../components/button'
import { StatusChip } from '../../../components/status-chip'
import { Time } from '../../../_lib/time'
import '../../../_lib/disabled.css'
import './object-view.css'

type Value = string | number | undefined
export type Evidence = {
  kind: string
  id: string
  revision?: number
  title: string
  state: string
  mark: React.ComponentProps<typeof StatusChip>['state']
  values: Record<string, Value>
  relation: string
  history: string
  updated: string
  nextCheck?: string
  result?: string
  parts?: string[]
  consequence?: string
}
export type ViewProps = {
  record: Evidence
  selected?: boolean
  authorized?: boolean
}
export type Layout = 'card' | 'citation' | 'detail' | 'list-row' | 'session-panel-entry'

function value(v: Value) {
  if (v == null) return <span className="muted">Not recorded</span>
  if (typeof v === 'number') return <span className="ov-count" data-zero={v === 0}>{v}</span>
  if (/^\d{4}-\d\d-\d\dT/.test(v)) return <Time iso={v} date />
  return <RecordText>{v}</RecordText>
}

function facts(r: Evidence, fields: string[]) {
  return <dl className="ov-facts">{fields.map(field =>
    <div key={field}>
      <dt className="tbhbdev-label">{field}</dt>
      <dd data-field={field}>{value(r.values[field])}</dd>
    </div>
  )}</dl>
}

function Review({ record: r, action, role, authorized, onAcknowledge }: ViewProps & {
  action: string
  role: string
  onAcknowledge: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [choice, choose] = useState('')
  const [result, setResult] = useState('')
  const inspect = action.startsWith('Inspect')
  const actions = action === 'Approve or reject' ? ['Approve', 'Reject'] : [action]
  const locked = !inspect && (r.mark === 'Ended' || !!result || r.state.endsWith(', acknowledged') || r.state === 'cleared and recognized')
  return <>
    <div className="ov-line">
      {actions.map(name => <Button key={name} disabled={!authorized}
        aria-disabled={locked || undefined} onClick={() => {
          if (locked) return
          if (name === 'Acknowledge') return onAcknowledge()
          choose(name)
          dialog.current?.showModal()
        }}>{name}</Button>)}
      {!authorized && <span className="muted">Requires the {role} role.</span>}
    </div>
    <div role="status">{result}</div>
    <dialog className="ov-dialog" ref={dialog} aria-label={choice}>
      <h2>{choice}</h2>
      <p>{r.title} · {r.id} · Revision {r.revision ?? 'unavailable'}</p>
      {facts(r, Object.keys(r.values))}
      <p><RecordText>{r.relation}</RecordText></p>
      {r.parts?.map(part => <p key={part}><RecordText>{part}</RecordText></p>)}
      {action === 'Inspect receipt' && <p><RecordText>{r.history}</RecordText> · <Time iso={r.updated}/></p>}
      <div className="ov-line">
        <Button onClick={() => dialog.current?.close()}>{inspect ? 'Close' : 'Cancel'}</Button>
        {!inspect && <Button primary onClick={() => {
          setResult(choice + ' confirmed in this preview.')
          dialog.current?.close()
        }}>Confirm</Button>}
      </div>
    </dialog>
  </>
}

type Props = ViewProps & {
  layout: Layout
  label: string
  fields: string[]
  className: string
  action?: string
  role?: string
}

export function ObjectView(props: Props) {
  const view = <RecordView key={props.record.id} {...props}/>
  return props.layout === 'citation' ? view : <div className="ov-container">{view}</div>
}

function RecordView({ record: r, layout, label, fields, className, selected, action, role, authorized }: Props) {
  const preview = useRef<HTMLDialogElement>(null)
  const sheet = useRef<HTMLDialogElement>(null)
  const [ack, setAck] = useState('')
  const citation = layout === 'citation'
  const detail = layout === 'detail'
  const session = layout === 'session-panel-entry'
  const active = r.mark === 'Alarm'
  const state = ack ? active ? 'active, acknowledged' : 'cleared and recognized' : r.state
  const name = [r.kind, r.title, state].join(', ')
  const priority = String(r.values.priority)
  const status = active
    ? <strong className="ov-alarm" data-priority={priority}>
        <span aria-hidden>{priority.startsWith('P1') ? '▲' : priority.startsWith('P2') ? '◆' : '●'}</span> {state}
      </strong>
    : <StatusChip state={ack ? 'Ended' : r.mark}>{state}</StatusChip>
  const link = <a className="ov-name" href={'#' + r.id + (citation ? '-r' + r.revision : '')}
    aria-current={selected || undefined} aria-label={name + (citation ? ', revision ' + r.revision : '')}
    onClick={event => {
      event.preventDefault()
      preview.current?.showModal()
    }}><RecordText>{r.title}</RecordText></a>
  const identity = <div className="ov-identity">
    <span className="ov-type tbhbdev-label">{r.kind}{selected && ' · ✓ Selected'}</span>
    <div className="ov-line">
      <h2 className="ov-name">{detail ? <RecordText>{r.title}</RecordText> : link}</h2>
      {status}
    </div>
  </div>
  const timing = <div className="ov-line ov-meta">
    {r.nextCheck && <span>Next check <Time iso={r.nextCheck}/></span>}
    {r.result && <span>Result · <RecordText>{r.result}</RecordText></span>}
    {!session && <span>Updated <Time iso={r.updated}/></span>}
  </div>
  const context = <>
    {active && !fields.includes('time left') && facts(r, ['time left'])}
    {r.consequence && <div><RecordText>{r.consequence}</RecordText></div>}
    {timing}
  </>
  const frame = 'ov-frame ' + className
  const open = <dialog ref={preview} className="ov-dialog" aria-label={name}>
    <span className="ov-type tbhbdev-label">{r.kind}<code> · {r.id} · Revision {r.revision ?? 'unavailable'}</code></span>
    <h2><RecordText>{r.title}</RecordText></h2>{status}
    {facts(r, Object.keys(r.values))}
    <p><RecordText>{r.relation}</RecordText></p>
    <Button onClick={() => preview.current?.close()}>Back</Button>
  </dialog>
  if (citation) return <>
    <span className={className + ' ov-cite'}>
    {r.revision == null ? 'Unavailable' : <>
      <span className="ov-type tbhbdev-label">{r.kind}</span> {link} {status} <code>{r.id} · r{r.revision}</code>
      {' · '}<span className="muted">{fields[0]}</span> <span data-field={fields[0]}>{value(r.values[fields[0]])}</span>
      {active && <> · <RecordText>{priority}</RecordText> · <RecordText>{r.values['time left']}</RecordText> left</>}
    </>}
    </span>
    {r.revision != null && open}
  </>
  if (layout === 'list-row') return <div className={frame} data-selected={selected}>
    <table aria-label={r.kind}>
      <thead><tr>{[label, ...fields].map(f => <th key={f} scope="col" className="tbhbdev-label">{f}</th>)}</tr></thead>
      <tbody><tr><th scope="row">{identity}</th>
        {fields.map(f => <td key={f}><span className="ov-mobile tbhbdev-label">{f}</span><span data-field={f}>{value(r.values[f])}</span></td>)}
      </tr></tbody>
    </table>
    {context}{open}
  </div>
  if (session) {
    const entry = <aside className={frame} aria-label={name}>
      {identity}
      {facts({...r, values: {...r.values, 'last update': r.updated}}, [...fields, 'last update'])}
      {context}
    </aside>
    return <>
      {open}
      <div className="ov-desktop">{entry}</div>
      <div className="ov-mobile">
        <Button onClick={() => sheet.current?.showModal()}>Inspect {r.kind.toLowerCase()} · <code>{r.id}</code></Button>
        <dialog className="ov-dialog ov-sheet" ref={sheet} aria-label={r.kind}>
          {entry}
          <Button onClick={() => sheet.current?.close()}>Back to turn</Button>
        </dialog>
      </div>
    </>
  }
  if (!detail) return <article className={frame} aria-label={name}>
    {identity}{facts(r, fields)}{context}{open}
  </article>
  return <section className={frame} aria-label={name}>
    {identity}{facts(r, fields)}{context}
    <div className="ov-evidence">
      <div><span className="ov-type tbhbdev-label">Relationships</span><RecordText>{r.relation}</RecordText></div>
      <div><span className="ov-type tbhbdev-label">History<code> · {r.id} · {r.revision ? 'r' + r.revision : 'Revision unavailable'}</code></span><RecordText>{r.history}</RecordText> · <Time iso={r.updated}/></div>
    </div>
    {r.parts?.map(part => <div key={part}><RecordText>{part}</RecordText></div>)}
    {action === 'Acknowledge' && <div role="status">{ack
      ? <>Acknowledged <Time iso={ack}/></>
      : 'Acknowledge to stop repeat notifications. The condition clears on recovery.'}</div>}
    <Review record={{...r, state}} action={action!} role={role!} authorized={authorized}
      onAcknowledge={() => setAck(new Date().toISOString())}/>
  </section>
}
