import React from 'react'
import '../Instruments/LinkedRecords.css'

export default { tags: ['draft'], title: 'Patterns/Go or no-go poll' }

export const GoNoGoPoll = () => (
  <section className="ground">
    <h2>Release poll</h2>
    <strong>Hold · Resolve the no-go and collect all responses.</strong>
    <ul role="list">
      <li className="linked-record" data-status="Go">
        <i aria-hidden="true" /><span>Telemetry</span><strong>Go</strong>
      </li>
      <li className="linked-record" data-status="No-go">
        <i aria-hidden="true" /><span>Navigation · Replay incomplete</span><strong>No-go</strong>
      </li>
      <li className="linked-record" data-status="Unknown">
        <i aria-hidden="true" /><span>Tracking</span><strong>No response</strong>
      </li>
    </ul>
  </section>
)
