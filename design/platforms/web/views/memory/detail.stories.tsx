import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MemoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Memory/Detail',
  component: MemoryDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="detail" View={MemoryDetail} Detail={MemoryDetail} />
)
