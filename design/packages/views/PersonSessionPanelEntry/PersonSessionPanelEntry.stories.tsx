import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PersonSessionPanelEntry } from './PersonSessionPanelEntry'
import { PersonDetail } from '../PersonDetail/PersonDetail'

export default {
  title: 'Platforms/Web/Views/Person/Session panel entry',
  component: PersonSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="session-panel-entry" View={PersonSessionPanelEntry} Detail={PersonDetail} />
)
