import React from 'react'
import { VisuallyHidden } from '../Utilities/Utilities'
import { Button } from '../Button/Button'
import type { Evidence } from '../RecordView/RecordView'
import '../Instruments/LinkedRecords.css'

const slots = ['Issue', 'Pull request', 'Run', 'Artifact', 'Release', 'Incident', 'Change', 'Plan']

export function LinkedRecords({ items, alarm, stale, inspect }: {
  /** The linked records. Each of the eight standard kinds has a place, even without a link, and other kinds follow. */
  items: Evidence[]
  /** Marks the linked incidents as a high-priority alarm. */
  alarm: boolean
  /** Shows the state marks as unknown, except on alarms. */
  stale: boolean
  /** Runs with a record's index in `items` when a reader selects the record. */
  inspect: (index: number) => void
}) {
  const extra = [...new Set(items.map(item => item.kind).filter(kind => !slots.includes(kind)))].sort()
  const overflow = slots.filter(kind => items.filter(item => item.kind === kind).length > 1)
  return <div className="linked-records">
    {[...slots, ...overflow, ...extra].map((kind, position) => {
      const links = items.filter(item => item.kind === kind)
      const more = position >= slots.length && slots.includes(kind)
      const rows = more ? links.slice(1) : slots.includes(kind) ? links.slice(0, 1) : links
      return <section key={more ? 'more-' + kind : kind}>
        <div className="muted afakt-text-label-small">{more && 'More · '}{kind}</div>
        {!rows.length && <span>No link</span>}
        {rows.map(item => {
          const index = items.indexOf(item)
          const high = alarm && kind === 'Incident'
          const status = high || item.mark === 'Alarm' ? 'P1 High' : stale ? 'Unknown' : item.mark
          return <Button key={item.id} id={'linked-' + index} onClick={() => inspect(index)}>
            <VisuallyHidden>{kind},</VisuallyHidden>{' '}
            <span className="linked-record" data-status={status}>
              <i aria-hidden="true" />
              <code>{item.id},</code>{' '}
              <span>{item.title}, {item.state},</span>{' '}
              <strong>{status}</strong>
            </span>
          </Button>
        })}
      </section>
    })}
  </div>
}
