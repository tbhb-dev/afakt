import React from 'react'
import { Metro } from '../../../components/metro'
import { AppShell } from '../../../platforms/web/app-shell'
import { sample } from '../../../_lib/fixtures/times'

export default {
  title: 'Experiences/Factory/Metros',
  parameters: { layout: 'fullscreen' },
}

export const PullRequest = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="pr" updated={sample.reported} />
  </AppShell>
)

export const Build = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="build" updated={sample.reported} />
  </AppShell>
)

export const Incident = () => (
  <AppShell defaultCurrent="Active alarms" showHeading={false} defaultCollapsed>
    <Metro workflow="incident" updated={sample.reported} />
  </AppShell>
)

export const Change = () => (
  <AppShell defaultCurrent="Pull requests" showHeading={false} defaultCollapsed>
    <Metro workflow="change" updated={sample.reported} />
  </AppShell>
)
