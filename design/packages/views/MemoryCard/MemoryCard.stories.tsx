import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MemoryCard } from './MemoryCard'
import { MemoryDetail } from '../MemoryDetail/MemoryDetail'

export default {
  title: 'Platforms/Web/Views/Memory/Card',
  component: MemoryCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="card" View={MemoryCard} Detail={MemoryDetail} />
)
