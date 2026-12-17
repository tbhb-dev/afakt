import React from 'react'
import { Examples } from '../capability-examples'
import { GlossaryTermSessionPanelEntry } from './session-panel-entry'
import { GlossaryTermDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Session panel entry',
  component: GlossaryTermSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="session-panel-entry" states={['Proposed', 'Deprecated']}
    View={GlossaryTermSessionPanelEntry} Detail={GlossaryTermDetail} />
)
