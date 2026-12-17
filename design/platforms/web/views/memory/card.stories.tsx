import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MemoryCard } from './card'
import { MemoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Memory/Card',
  component: MemoryCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="card" View={MemoryCard} Detail={MemoryDetail} />
)
