import React from 'react'
import { AccountSessionPanelEntry } from './AccountSessionPanelEntry'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Account/Session panel entry',
  component: AccountSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="session-panel-entry" View={AccountSessionPanelEntry} />
)
