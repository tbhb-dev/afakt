import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MemorySessionPanelEntry } from './MemorySessionPanelEntry'
import { MemoryDetail } from '../MemoryDetail/MemoryDetail'

export default {
  title: 'Platforms/Web/Views/Memory/Session panel entry',
  component: MemorySessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="session-panel-entry" View={MemorySessionPanelEntry} Detail={MemoryDetail} />
)
