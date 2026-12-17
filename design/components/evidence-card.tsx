import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import './designed.css'
export function EvidenceCard({
  state,
  observed,
  revision,
  source,
}: {
  state: string
  observed: string
  revision: string
  source: string
}) {
  return (
    <article>
      <h3>Release feed · {state}</h3>
      <p><RecordText>{revision} · Attempt 2 ·</RecordText> <Time iso={sample.attempt} /></p>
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
