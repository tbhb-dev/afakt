import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PolicyListRow } from './PolicyListRow'
import { PolicyDetail } from '../PolicyDetail/PolicyDetail'

export default {
  title: 'Platforms/Web/Views/Policy/List row',
  component: PolicyListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="list-row" View={PolicyListRow} Detail={PolicyDetail} />
)
