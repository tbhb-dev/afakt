import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { GlossaryTermSessionPanelEntry } from './GlossaryTermSessionPanelEntry'
import { GlossaryTermDetail } from '../GlossaryTermDetail/GlossaryTermDetail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Session panel entry',
  component: GlossaryTermSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="session-panel-entry" states={['Proposed', 'Deprecated']}
    View={GlossaryTermSessionPanelEntry} Detail={GlossaryTermDetail} />
)
