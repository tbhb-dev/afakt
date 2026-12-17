import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MemoryDetail } from './MemoryDetail'

export default {
  title: 'Platforms/Web/Views/Memory/Detail',
  component: MemoryDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="detail" View={MemoryDetail} Detail={MemoryDetail} />
)
