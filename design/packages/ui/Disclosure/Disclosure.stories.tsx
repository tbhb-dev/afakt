import { RecordText } from '../RecordText/RecordText'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import React from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { Disclosure } from './Disclosure'

export default { tags: ['experimental'], title: 'Components/Disclosure', component: Disclosure }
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
export const Open = {
  render: Closed,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const summary = within(canvasElement).getByText(/Registry response/)
    await userEvent.click(summary)
    await expect(summary.closest('details')?.open).toBe(true)
  },
}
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
