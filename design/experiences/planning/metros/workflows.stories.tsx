import React from 'react'
import { Metro } from '../../../components/metro'
import { AppShell } from '../../../platforms/web/app-shell'
import { sample } from '../../../_lib/fixtures/times'

export default {
  title: 'Experiences/Planning/Metros',
  parameters: { layout: 'fullscreen' },
}

export const Issue = () => (
  <AppShell defaultCurrent="Issues" showHeading={false} defaultCollapsed>
    <Metro workflow="issue" updated={sample.reported} />
  </AppShell>
)

export const Plan = () => (
  <AppShell defaultCurrent="Issues" showHeading={false} defaultCollapsed>
    <Metro workflow="plan" updated={sample.reported} />
  </AppShell>
)
