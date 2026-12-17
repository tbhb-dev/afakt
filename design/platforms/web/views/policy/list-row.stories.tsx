import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PolicyListRow } from './list-row'
import { PolicyDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Policy/List row',
  component: PolicyListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="list-row" View={PolicyListRow} Detail={PolicyDetail} />
)
