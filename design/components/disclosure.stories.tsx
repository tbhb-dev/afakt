import { RecordText } from '../_lib/record-text'
import { interaction } from '../_lib/interaction'
import { release } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import { Disclosure } from './disclosure'

export default { title: 'Components/Disclosure', component: Disclosure }
export const Default = () => (
  <div className="designed">
    <Disclosure
      reason="SG-179 is blocked because the release feed timed out."
      summary={<>SG-179 · <span className="muted">Previous attempts</span> <span className="figure">2</span></>}
    >
      <ol>
        <li><Time iso={sample.timeout} /> <RecordText>· Timeout after 30 seconds</RecordText></li>
        <li><Time iso={sample.retry} /> · Retry exhausted</li>
      </ol>
    </Disclosure>
  </div>
)

export const Closed = () => (
  <Example>
    <Disclosure reason={release} summary="SG-179 · Registry response">
      <code>GET /releases/stable/manifest.json · HTTP 503</code>
    </Disclosure>
  </Example>
)
export const Open = { render: () => <Closed />, play: activate('.designed summary') }
const NoAttempts = () => (
  <Example>
    <Disclosure reason="SG-184 is waiting for review." summary="SG-184 · Previous attempts">
      No previous attempts.
    </Disclosure>
  </Example>
)
export const Empty = { render: NoAttempts, play: activate('.designed summary') }
export const LongText = {
  render: () => (
    <Example>
      <Disclosure reason="SG-179 is on hold." summary={release}>
        The registry failed over before the manifest was signed. Retry after replication finishes.
      </Disclosure>
    </Example>
  ),
  play: activate('.designed summary'),
}

export const Hover = {
  render: () => <Closed />,
  play: interaction('.designed summary', 'hover'),
}

export const Focus = {
  render: () => <Closed />,
  play: interaction('.designed summary', 'focus'),
}
