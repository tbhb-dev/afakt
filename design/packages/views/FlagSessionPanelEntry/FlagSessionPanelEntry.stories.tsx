import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FlagSessionPanelEntry } from './FlagSessionPanelEntry'
import { FlagDetail } from '../FlagDetail/FlagDetail'

export default {
  title: 'Platforms/Web/Views/Flag/Session panel entry',
  component: FlagSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="session-panel-entry" states={['Off', 'Retired']}
    View={FlagSessionPanelEntry} Detail={FlagDetail} />
)
