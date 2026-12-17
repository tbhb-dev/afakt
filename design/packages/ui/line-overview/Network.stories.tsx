import { SbC01VizLibsSnapshots as workflowSnapshots } from '@afakt/fixtures'
import React from 'react'
import { LineOverview } from './line-overview'
import { SbC01VizLibsBusy as busy } from '@afakt/fixtures'
import { Branch, Merge, Retry, ConnectorSegment, type ConnectorState } from './primitives'
import { Chart } from '../Charts/Charts'

export default { title: 'Data visualization/Line overview' }

export const DesignLanguage = () => (
  <Chart title="Read a workflow route" finding="Follow the heavy connector to the current stop. Select a stop to inspect its queue.">
    <ol>
      <li>Read left to right, or down the list on a phone. A return arrow leads back to an earlier step without changing the reading order.</li>
      <li>Read failures at upper left, waiting at upper right and the oldest wait at lower right. The lower left stays empty.</li>
      <li>A heavy solid connector confirms a move. A thin connector shows a possible move. A dotted connector needs confirmation.</li>
      <li>Read “If” for the branch condition and ↩ for the next attempt. Paths that meet share a destination.</li>
    </ol>
    <LineOverview workflow="issue" snapshot={busy} />
  </Chart>
)

function ConnectorExamples() {
  const id = React.useId()
  const states: ConnectorState[] = ['Traversed', 'Possible', 'Unconfirmed', 'Selected', 'Faulted']
  return (
    <svg viewBox="0 0 340 215" style={{ maxWidth: 'var(--tbhbdev-width-pane)', width: '100%' }}
      role="img" aria-label="Heavy confirmed path, possible branch, dotted unknown path, selected branch and faulted retry">
      <defs>
        <marker id={id} markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" refX="9" refY="4.5" orient="auto">
          <path d="M0 0L9 4.5L0 9Z" fill="var(--tbhbdev-edge)" />
        </marker>
      </defs>
      <Merge>
        {states.map((state, i) => {
          const Segment = i === 4 ? Retry : i === 1 || i === 3 ? Branch : ConnectorSegment
          const y = 32 + i * 42
          return <Segment key={state} marker={id} state={state}
            label={['Traversed', 'eligible · Possible', 'Unconfirmed', 'approved · Selected', 'Attempt 2 · Faulted'][i]}
            geometry={{ points: '8,' + y + ' 332,' + y, x: 170, y: y - 14 }} />
        })}
      </Merge>
    </svg>
  )
}

export const Primitives = () => (
  <Chart title="Line overview primitives" finding="Read the symbol and state together. Select a stop to highlight its outgoing choices.">
    <h3>Stop, terminal and count badge</h3>
    <p>✓ Traversed · ● Current · ◇ Possible · ? Unconfirmed · ◆ Selected · ▲ Faulted · ■ Terminal</p>
    <p>A framed zero means the queue is empty. A dash means there is no wait to measure.</p>
    <h3>Connector segment, branch, merge and retry</h3>
    <p>Review branches to Fix or Merge. Fix returns to Ready on a new push. Merge and Hold both lead to Done.</p>
    <ConnectorExamples />
    <h3>Annotation</h3>
    <p>The label names the transition. The dotted merge awaits a confirming read.</p>
    <LineOverview workflow="pr" snapshot={workflowSnapshots.pr} />
  </Chart>
)

import { Surface } from '@afakt/fixtures'
import { SbC24ComponentGapsCompleted as completed, SbC24ComponentGapsRetry as retry, SbC24ComponentGapsWaiting as waiting } from '@afakt/fixtures'
import { TimesSample as sample } from '@afakt/fixtures'
import { activate } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export const EmptyQueues = () => (
  <Surface>
    <LineOverview workflow="pr" snapshot={waiting} />
  </Surface>
)
export const MovingRetry = () => (
  <Surface>
    <LineOverview workflow="pr" snapshot={retry} />
  </Surface>
)
export const Exit = () => (
  <Surface>
    <LineOverview workflow="pr" snapshot={completed} />
  </Surface>
)
export const StaleHandoff = () => (
  <Surface>
    <LineOverview workflow="pr" stale updated={sample.lastGood} snapshot={workflowSnapshots.pr} />
  </Surface>
)
export const SelectedBranch = {
  render: () => (
    <Surface>
      <LineOverview workflow="pr" snapshot={workflowSnapshots.pr} />
    </Surface>
  ),
  play: activate('.route-stop[aria-current]'),
}
export const KeyboardFocus = {
  render: () => (
    <Surface>
      <LineOverview workflow="build" snapshot={workflowSnapshots.build} />
    </Surface>
  ),
  play: interaction('.line-overview a', 'focus'),
}
export const CompactFaults = () => (
  <Surface>
    <div className="narrow">
      <LineOverview workflow="issue" snapshot={busy} />
    </div>
  </Surface>
)
export const PlanRoute = () => (
  <Surface>
    <LineOverview workflow="plan" snapshot={workflowSnapshots.plan} />
  </Surface>
)
export const IncidentRoute = () => (
  <Surface>
    <LineOverview workflow="incident" snapshot={workflowSnapshots.incident} />
  </Surface>
)
export const ChangeRoute = () => (
  <Surface>
    <LineOverview workflow="change" snapshot={workflowSnapshots.change} />
  </Surface>
)

export const Cockpit = {
  globals: { theme: 'cockpit' },
  render: () => <LineOverview workflow="issue" snapshot={busy} />,
}
