import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MemoryCitation } from './citation'
import { MemoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Memory/Citation',
  component: MemoryCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="citation" View={MemoryCitation} Detail={MemoryDetail} />
)
