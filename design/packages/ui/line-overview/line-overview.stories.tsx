import { SbC01VizLibsSnapshots as workflowSnapshots } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsCompleted as completed, SbC24ComponentGapsInReview as inReview, SbC24ComponentGapsRetry as retry, SbC24ComponentGapsWaiting as waiting } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import React from 'react'
import { expect, within } from 'storybook/test'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC01VizLibsBusy as busy } from '@afakt/fixtures'
import { LineOverview } from './line-overview'
export default { tags: ['experimental'], title: 'Components/Line overview', component: LineOverview }
export const IssueWorkflow = () => <LineOverview workflow="issue" snapshot={workflowSnapshots.issue} />
export const PRWorkflow = () => <LineOverview workflow="pr" snapshot={workflowSnapshots.pr} />
export const BuildWorkflow = () => <LineOverview workflow="build" snapshot={workflowSnapshots.build} />
export const Busy = () => <LineOverview workflow="issue" snapshot={busy} updated={sample.retry} />
export const Phone = () => (
  <div style={{ maxWidth: 'var(--afakt-layout-width-lane)' }}>
    <PRWorkflow />
  </div>
)

export const Default = {
  render: IssueWorkflow,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(within(canvasElement).getByRole('heading', { name: workflowSnapshots.issue.title })).toBeInTheDocument()
  },
}
export const Plan = () => <LineOverview workflow="plan" snapshot={workflowSnapshots.plan} />
export const Incident = () => <LineOverview workflow="incident" snapshot={workflowSnapshots.incident} />
export const Change = () => <LineOverview workflow="change" snapshot={workflowSnapshots.change} />
export const Stale = () => (
  <Example page="Pull requests">
    <LineOverview workflow="pr" stale updated={sample.lastGood} snapshot={workflowSnapshots.pr} />
  </Example>
)
export const Selected = { render: () => <PRWorkflow />, play: activate('.route-stop[aria-current]') }
export const Terminal = () => <LineOverview workflow="pr" snapshot={completed} />
export const Disabled = {
  render: () => <BuildWorkflow />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    canvasElement.querySelector('button:disabled')!.scrollIntoView({ block: 'center' })
  },
}
export const Current = () => <LineOverview workflow="pr" snapshot={inReview} />
export const Possible = () => <LineOverview workflow="pr" snapshot={waiting} />
export const Traversed = {
  render: () => <LineOverview workflow="pr" snapshot={retry} />,
  play: activate('.route-stop[data-state="Traversed"]'),
}
export const Unconfirmed = {
  render: () => <PRWorkflow />,
  play: activate('.route-stop[data-state="Unconfirmed"]'),
}
export const Moving = () => <LineOverview workflow="pr" snapshot={retry} />
export const Compact = () => (
  <div style={{ maxWidth: 'var(--afakt-layout-width-pane)' }}>
    <LineOverview workflow="issue" snapshot={busy} />
  </div>
)

export const Hover = {
  render: () => <PRWorkflow />,
  play: interaction('.line-overview a', 'hover'),
}

export const Focus = {
  render: () => <PRWorkflow />,
  play: interaction('.line-overview a', 'focus'),
}
