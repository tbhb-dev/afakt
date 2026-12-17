import React from 'react'
import { Button } from '../components/button'
import type { Evidence } from '../platforms/web/views/object-view'
import './instruments.css'

const slots = ['Issue', 'Pull request', 'Run', 'Artifact', 'Release', 'Incident', 'Change', 'Plan']

export function InstrumentStack({ items, alarm, stale, inspect }: {
  items: Evidence[]
  alarm: boolean
  stale: boolean
  inspect: (index: number) => void
}) {
  const extra = [...new Set(items.map(item => item.kind).filter(kind => !slots.includes(kind)))].sort()
  const overflow = slots.filter(kind => items.filter(item => item.kind === kind).length > 1)
  return <div className="instruments">
    {[...slots, ...overflow, ...extra].map((kind, position) => {
      const links = items.filter(item => item.kind === kind)
      const more = position >= slots.length && slots.includes(kind)
      const rows = more ? links.slice(1) : slots.includes(kind) ? links.slice(0, 1) : links
      return <section key={more ? 'more-' + kind : kind}>
        <div className="muted tbhbdev-text-label-small">{more && 'More · '}{kind}</div>
        {!rows.length && <span>No link</span>}
        {rows.map(item => {
          const index = items.indexOf(item)
          const high = alarm && kind === 'Incident'
          const status = high || item.mark === 'Alarm' ? 'Warning'
            : stale ? 'Unknown'
            : item.mark === 'Watch' || item.mark === 'Decision' ? 'Caution'
            : item.mark
          return <Button key={item.id} id={'linked-' + index} onClick={() => inspect(index)}
            aria-label={[kind, item.id, item.title, item.state, status, high && 'P1 High'].filter(Boolean).join(', ')}>
            <span className="instrument" data-status={status}>
              <i aria-hidden="true" />
              <code>{item.id}</code>
              <span>{item.state}</span>
              <strong>{status}</strong>
            </span>
          </Button>
        })}
      </section>
    })}
  </div>
}
