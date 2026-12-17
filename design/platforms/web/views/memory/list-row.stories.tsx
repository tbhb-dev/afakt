import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MemoryListRow } from './list-row'
import { MemoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Memory/List row',
  component: MemoryListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="memory" view="list-row" View={MemoryListRow} Detail={MemoryDetail} />
)
