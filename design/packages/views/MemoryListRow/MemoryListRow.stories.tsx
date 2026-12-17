import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MemoryListRow } from './MemoryListRow'
import { MemoryDetail } from '../MemoryDetail/MemoryDetail'

export default {
  title: 'Platforms/Web/Views/Memory/List row',
  component: MemoryListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="list-row" View={MemoryListRow} Detail={MemoryDetail} />
)
