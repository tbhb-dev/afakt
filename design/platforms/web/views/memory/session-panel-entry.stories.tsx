import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MemorySessionPanelEntry } from './session-panel-entry'
import { MemoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Memory/Session panel entry',
  component: MemorySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="session-panel-entry" View={MemorySessionPanelEntry} Detail={MemoryDetail} />
)
