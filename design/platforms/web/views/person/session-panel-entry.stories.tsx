import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PersonSessionPanelEntry } from './session-panel-entry'
import { PersonDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Person/Session panel entry',
  component: PersonSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="session-panel-entry" View={PersonSessionPanelEntry} Detail={PersonDetail} />
)
