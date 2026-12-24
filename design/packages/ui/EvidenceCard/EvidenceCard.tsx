import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Time } from '../Time/Time'
import '../Designed/Designed.css'
export function EvidenceCard({
  attempt,
  state,
  observed,
  revision,
  source,
}: {
  /** When the attempt ran, in ISO 8601 format. */
  attempt: string
  /** The result, for the heading. */
  state: string
  /** What the check found. */
  observed: string
  /** The revision that the check ran on. */
  revision: string
  /** The address of the full record. */
  source: string
}) {
  return (
    <article>
      <h3>Release feed · {state}</h3>
      <p><RecordText>{revision} · Attempt 2 ·</RecordText> <Time iso={attempt} /></p>
      <dl>
        <div>
          <dt>Expected</dt>
          <dd><RecordText>HTTP 200 within 2 seconds</RecordText></dd>
        </div>
        <div>
          <dt>Observed</dt>
          <dd><RecordText>{observed}</RecordText></dd>
        </div>
      </dl>
      <a href={source}><RecordText>Release feed check · {revision}</RecordText></a>
    </article>
  )
}
