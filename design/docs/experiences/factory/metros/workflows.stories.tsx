import { SbC01VizLibsSnapshots as workflowSnapshots } from '@afakt/fixtures'
import React from 'react'
import { Metro } from '@afakt/ui'
import { AppShell } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'

export default {
  title: 'Experiences/Factory/Metros',
  parameters: { layout: 'fullscreen' },
}

export const PullRequest = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="pr" updated={sample.reported} snapshot={workflowSnapshots.pr} />
  </AppShell>
)

export const Build = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="build" updated={sample.reported} snapshot={workflowSnapshots.build} />
  </AppShell>
)

export const Incident = () => (
  <AppShell defaultCurrent="Active alarms" showHeading={false} defaultCollapsed>
    <Metro workflow="incident" updated={sample.reported} snapshot={workflowSnapshots.incident} />
  </AppShell>
)

export const Change = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="change" updated={sample.reported} snapshot={workflowSnapshots.change} />
  </AppShell>
)
