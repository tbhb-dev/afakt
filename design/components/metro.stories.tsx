import { interaction } from '../_lib/interaction'
import { completed, inReview, retry, waiting } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import React from 'react'
import { sample } from '../_lib/fixtures/times'
import { busy } from '../_lib/fixtures/sb-c01-viz-libs'
import { Metro } from './metro'
export default { title: 'Components/Metro', component: Metro }
export const IssueWorkflow = () => <Metro workflow="issue" />
export const PRWorkflow = () => <Metro workflow="pr" />
export const BuildWorkflow = () => <Metro workflow="build" />
export const Busy = () => <Metro workflow="issue" snapshot={busy} updated={sample.retry} />
export const Phone = () => (
  <div style={{ maxWidth: 'var(--tbhbdev-width-lane)' }}>
    <PRWorkflow />
  </div>
)

export const Default = () => <IssueWorkflow />
export const Plan = () => <Metro workflow="plan" />
export const Incident = () => <Metro workflow="incident" />
export const Change = () => <Metro workflow="change" />
export const Stale = () => (
  <Example page="Pull requests">
    <Metro workflow="pr" stale updated={sample.lastGood} />
  </Example>
)
export const Selected = { render: () => <PRWorkflow />, play: activate('.route-stop[aria-current]') }
export const Terminal = () => <Metro workflow="pr" snapshot={completed} />
export const Disabled = {
  render: () => <BuildWorkflow />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    canvasElement.querySelector('button:disabled')!.scrollIntoView({ block: 'center' })
  },
}
export const Current = () => <Metro workflow="pr" snapshot={inReview} />
export const Possible = () => <Metro workflow="pr" snapshot={waiting} />
export const Traversed = {
  render: () => <Metro workflow="pr" snapshot={retry} />,
  play: activate('.route-stop[data-state="Traversed"]'),
}
export const Unconfirmed = {
  render: () => <PRWorkflow />,
  play: activate('.route-stop[data-state="Unconfirmed"]'),
}
export const Moving = () => <Metro workflow="pr" snapshot={retry} />
export const Compact = () => (
  <div style={{ maxWidth: 'var(--tbhbdev-width-pane)' }}>
    <Metro workflow="issue" snapshot={busy} />
  </div>
)

export const Hover = {
  render: () => <PRWorkflow />,
  play: interaction('.metro a', 'hover'),
}

export const Focus = {
  render: () => <PRWorkflow />,
  play: interaction('.metro a', 'focus'),
}
