import { SbC01VizLibsSnapshots as workflowSnapshots } from '@afakt/fixtures'
import React from 'react'
import { Metro } from '@afakt/ui'
import { AppShell } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'

export default {
  title: 'Experiences/Planning/Metros',
  parameters: { layout: 'fullscreen' },
}

export const Issue = () => (
  <AppShell defaultCurrent="Issues" showHeading={false} defaultCollapsed>
    <Metro workflow="issue" updated={sample.reported} snapshot={workflowSnapshots.issue} />
  </AppShell>
)

export const Plan = () => (
  <AppShell defaultCurrent="Issues" showHeading={false} defaultCollapsed>
    <Metro workflow="plan" updated={sample.reported} snapshot={workflowSnapshots.plan} />
  </AppShell>
)
