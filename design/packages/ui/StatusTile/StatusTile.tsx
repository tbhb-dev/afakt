import React from 'react'
import '../Instruments/LinkedRecords.css'

export function StatusTile({ check, status, value }: {
  /** The name of the check. */
  check: string
  /** The result of the check. */
  status: 'Go' | 'Watch' | 'Unknown'
  /** The value behind the result. */
  value: string
}) {
  return (
    <section className="ground">
      <h2 className="afakt-text-label-small">{check}</h2>
      <div className="linked-record" data-status={status}>
        <i aria-hidden="true" /><strong>{status}</strong>
        <span className={status === 'Unknown' ? 'muted' : 'afakt-text-data-large'}>{value}</span>
      </div>
    </section>
  )
}
