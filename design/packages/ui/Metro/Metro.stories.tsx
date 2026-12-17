import { SbC01VizLibsSnapshots as workflowSnapshots } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsCompleted as completed, SbC24ComponentGapsInReview as inReview, SbC24ComponentGapsRetry as retry, SbC24ComponentGapsWaiting as waiting } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import React from 'react'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC01VizLibsBusy as busy } from '@afakt/fixtures'
import { Metro } from './Metro'
export default { title: 'Components/Metro', component: Metro }
export const IssueWorkflow = () => <Metro workflow="issue" snapshot={workflowSnapshots.issue} />
export const PRWorkflow = () => <Metro workflow="pr" snapshot={workflowSnapshots.pr} />
export const BuildWorkflow = () => <Metro workflow="build" snapshot={workflowSnapshots.build} />
export const Busy = () => <Metro workflow="issue" snapshot={busy} updated={sample.retry} />
export const Phone = () => (
  <div style={{ maxWidth: 'var(--tbhbdev-width-lane)' }}>
    <PRWorkflow />
  </div>
)

export const Default = () => <IssueWorkflow />
export const Plan = () => <Metro workflow="plan" snapshot={workflowSnapshots.plan} />
export const Incident = () => <Metro workflow="incident" snapshot={workflowSnapshots.incident} />
export const Change = () => <Metro workflow="change" snapshot={workflowSnapshots.change} />
export const Stale = () => (
  <Example page="Pull requests">
    <Metro workflow="pr" stale updated={sample.lastGood} snapshot={workflowSnapshots.pr} />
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
