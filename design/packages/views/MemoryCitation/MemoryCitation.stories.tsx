import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MemoryCitation } from './MemoryCitation'
import { MemoryDetail } from '../MemoryDetail/MemoryDetail'

export default {
  title: 'Platforms/Web/Views/Memory/Citation',
  component: MemoryCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="citation" View={MemoryCitation} Detail={MemoryDetail} />
)
