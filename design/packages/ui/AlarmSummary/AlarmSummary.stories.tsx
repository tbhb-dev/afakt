import React from 'react'
import { RecordText } from '../RecordText/RecordText'
import '../Instruments/LinkedRecords.css'

export default { title: 'Patterns/Alarm summary' }

export const AlarmList = () => (
  <section className="ground">
    <h2>Alarms by priority</h2>
    <ol role="list">
      <li className="linked-record" data-status="P1 High">
        <i aria-hidden="true" /><span><RecordText>P1</RecordText> High · Receiver offline · Switch to standby · <code>4 min</code></span><strong>Unacknowledged</strong>
      </li>
      <li className="linked-record" data-status="P2 Medium">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Queue rising · Check capacity · <code>8 min</code></span><strong>Acknowledged</strong>
      </li>
      <li className="linked-record" data-status="P2 Medium">
        <i aria-hidden="true" /><span><RecordText>P2</RecordText> Medium · Slow replay · Check receiver · <code>2 min</code></span><strong>Unacknowledged</strong>
      </li>
    </ol>
  </section>
)
